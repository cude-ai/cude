"""Exercise an isolated Compose project and two disposable native runners."""
from pathlib import Path
import hashlib
import json
import os
import platform
import secrets
import signal
import shutil
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]
env = dict(os.environ, COMPOSE_PROJECT_NAME="cudetest" + secrets.token_hex(6),
           CUDE_PORT=str(port))
base = "http://127.0.0.1:" + str(port)
runners = []
release = os.getenv("CUDE_TEST_RELEASE")
baseline = "4501001cf85523ac0eb651ed25040a431bc30f3d"
version = json.loads((ROOT / "package.json").read_text())["version"]


def compose(*args):
    return subprocess.check_output(["docker", "compose", *args], cwd=ROOT, env=env, text=True)


def verify_distribution(expected):
    target = path / ("licenses-" + expected)
    compose("cp", "hub:/licenses", str(target))
    for name in ("LICENSE", "PERMISSIONS.md"):
        assert (target / "cude" / name).read_bytes() == (ROOT / name).read_bytes()
    for notice in (ROOT / "legal").iterdir():
        if notice.is_file() and not notice.name.startswith("."):
            assert (target / "third-party" / notice.name).read_bytes() == notice.read_bytes()
    assert compose("exec", "-T", "hub", "/cude", "version").strip() == "cude " + expected
    print("PASS version, personal-use license, permissions and third-party notices in the Hub image")


def rehearse_restore(image, previous, catalog, query, records, metrics, checkpoint):
    started = time.monotonic()
    # Run only after the synthetic deployment and both disposable Runners stop.
    project = env["COMPOSE_PROJECT_NAME"]
    assert project.startswith("cudetest") and len(project) == 20
    clone = project + "restore"
    override = path / "restore.json"
    override.write_text(json.dumps({"services": {"hub": {"image": image, "pull_policy": "never"}}}))

    def restored(*args):
        return compose("-p", clone, "-f", str(ROOT / "compose.yaml"), "-f", str(override), *args)

    def transfer(volume, mode, stream):
        assert volume.startswith(project + "_") or volume.startswith(clone + "_")
        subprocess.run(["docker", "volume", "inspect", volume], check=True, stdout=subprocess.DEVNULL)
        exporting = mode == "export"
        mount = "type=volume,source=" + volume + ",target=/data,volume-nocopy"
        if exporting:
            mount += ",readonly"
        cmd = ["docker", "run", "--rm", "-i", "--network", "none", "--mount", mount,
               "--entrypoint", "tar", "postgres:17-alpine", "-C", "/data",
               "-cpf" if exporting else "-xpf", "-"]
        if exporting:
            subprocess.run(cmd + ["."], check=True, stdin=subprocess.DEVNULL, stdout=stream)
        else:
            subprocess.run(cmd, check=True, stdin=stream)

    try:
        restored("create", "--no-build")
        for volume in ("hub-data", "project-data"):
            with tempfile.TemporaryFile(dir=path) as stream:
                transfer(project + "_" + volume, "export", stream)
                assert stream.tell() > 0
                stream.seek(0)
                transfer(clone + "_" + volume, "restore", stream)
        restored("up", "--no-build", "--detach", "--wait")
        key = restored("exec", "-T", "hub", "/cude", "dashboard").split(base + "/#")[-1].strip()
        assert len(key) == 64 and key != previous
        reject("workspace", previous)
        snapshot = api("workspace", key)
        assert snapshot["Catalog"] == catalog
        assert len(snapshot["Machines"]) == 2 and not any(m["Online"] for m in snapshot["Machines"])
        assert api("records", key, **query) == records
        assert api("metrics", key, **query) == metrics
        assert get("/readyz") == b"ok\n"
        assert api("audit", key, Checkpoint=checkpoint)["Comparison"] == "current"
        elapsed = time.monotonic() - started
        assert elapsed <= 180, "Cold restore exceeded the disposable fixture target"
        print(f"PASS cold restore in {elapsed:.2f}s with identical catalog, history, metrics and audit checkpoint")
    finally:
        restored("down", "--volumes")


def start(operation="install"):
    flags = []
    if operation == "install":
        flags = ["--source", str(initial)]
    elif operation == "update" and not release:
        flags = ["--source", str(ROOT)]
    output = subprocess.check_output([str(path / "bin" / "cude"), "hub", operation, *flags], env=env, cwd=ROOT, text=True)
    key = output.split(base + "/#")[-1].strip()
    assert len(key) == 64 and key not in compose("logs", "hub")
    return key


def prepare_baseline():
    if not release:
        return ROOT
    old = path / "baseline"
    old.mkdir()
    snapshot = path / "baseline.tar"
    subprocess.run(["git", "archive", "--output=" + str(snapshot), baseline], cwd=ROOT, check=True)
    subprocess.run(["tar", "-xf", str(snapshot), "-C", str(old)], check=True)
    assert json.loads((old / "package.json").read_text())["version"] == "0.27.0-preview.8"
    return old


def exercise_upgrade():
    # Keep the older service fully offline while switching the CLI. This test
    # supplies local workflow artifacts. Only the release job uses real attestations.
    cli = path / "bin" / "cude"
    subprocess.run(["bash", "install.sh", "--source", str(ROOT)], cwd=ROOT, env=env, check=True)
    gh = cli.with_name("gh")
    gh.write_text("""#!/bin/sh
set -eu
case "$1" in
  api) echo 1234567890123456789012345678901234567890 ;;
  release) test "$7" = cude-bundle.tar.gz && cp "$CUDE_TEST_RELEASE/$7" "$9/$7" ;;
  attestation) test "$2" = verify && cmp "$3" "$CUDE_TEST_RELEASE/cude-bundle.tar.gz" ;;
  *) exit 2 ;;
esac
""")
    gh.chmod(0o700)
    env["PATH"] = str(cli.parent) + os.pathsep + env["PATH"]
    local = dict(env, HOME=str(path), CUDE_HOME=str(path / "second-installation"))

    def runner(*args):
        return subprocess.check_output([cli, "runner", *args], env=local, cwd=ROOT, text=True).strip()

    assert runner("version") == "cude 0.27.0-preview.8"
    original = (path / "second-installation/runner/args").read_bytes()
    prior = old_admin
    for op, expected in (("update", version), ("rollback", "0.27.0-preview.8"), ("update", version)):
        started = time.monotonic()
        current = start(op)
        assert current != prior
        reject("workspace", prior)
        prior = current
        assert get("/readyz") == b"ok\n"
        assert api("workspace", current)["Catalog"] == catalog
        assert api("jobs", current, org_base=other_base)["Paused"] and not api("jobs", current)["Paused"]
        assert api("audit", current, Checkpoint=checkpoint)["Comparison"] == "current"
        assert api("records", current, **query) == records and api("metrics", current, **query) == metrics
        if expected == version:
            # The installer extracts with umask 077. All public downloads must
            # remain readable by the unprivileged user in the release image.
            assert get("/downloads/VERSION").decode().strip() == expected
            hashes = get("/downloads/SHA256SUMS").decode().splitlines()
            assert len(hashes) == 4
            for line in hashes:
                digest, name = line.split()
                body = get("/downloads/" + name)
                assert hashlib.sha256(body).hexdigest() == digest
                assert body == (Path(release) / name).read_bytes()
        runner(op)
        assert runner("version") == "cude " + expected
        assert (path / "second-installation/runner/args").read_bytes() == original
        assert json.loads(runner("diagnostics"))["Bound"]
        assert compose("exec", "-T", "hub", "/cude", "version").strip() == "cude " + expected
        print(f"PASS Hub and Runner {op} to {expected} in {time.monotonic() - started:.2f}s with unchanged history and audit head")
    verify_distribution(version)
    exe.write_bytes(get("/downloads/" + exe.name))
    return current


def api(op, key=None, *, org_base=None, **data):
    req = urllib.request.Request((org_base or base) + "/api/" + op, json.dumps(data).encode(), {
        "Content-Type": "application/json", "Authorization": "Bearer " + (key or admin)})
    with urllib.request.urlopen(req, timeout=5) as res:
        return json.load(res)


def reject(op, key, **data):
    try:
        api(op, key, **data)
    except urllib.error.HTTPError as err:
        assert err.code == 403
        return
    raise AssertionError("Unexpected authorization")


def wait_for(predicate):
    for _ in range(100):
        machines = api("workspace")["Machines"]
        if predicate(machines):
            return machines
        time.sleep(0.15)
    raise RuntimeError("Runner state transition timed out")


def action(host, op, **args):
    workspace = api("workspace")
    state = next(m["State"] for m in workspace["Machines"] if m["State"]["ID"] == host)
    args.setdefault("PlanID", (state.get("Plan") or {}).get("ID", ""))
    assert api("action", Machine=host, Version=state["Version"], Op=op,
               CatalogVersion=workspace["Catalog"]["Version"], **args)

    def complete(machines):
        return any(m["State"]["ID"] == host and not m["Pending"] and not m["State"]["Busy"]
                   and m["State"]["Version"] > state["Version"] for m in machines)

    result = next(m["State"] for m in wait_for(complete) if m["State"]["ID"] == host)
    assert not result["Error"], (op, result["Error"])
    return result


def check_directory(first_id, second_id):
    for host in (first_id, second_id):
        action(host, "ready", Choice="api")
        installed = action(host, "install", Text="Storefront", WorkflowID="solo", WorkflowRevision=1)
        assert installed["Plan"]["Workflow"]["ID"] == "solo"
    switched = action(first_id, "setWorkflow", WorkflowID="standard", WorkflowRevision=1)
    assert switched["Plan"]["Workflow"]["ID"] == "standard"
    print("PASS project workflow pinning and explicit revision switch")
    current = action(first_id, "add", Text="Add stock filter", Priority="P2")
    saved_id = current["Current"]["ID"]
    assert current["SupportsConversation"]
    key=current["Plan"]["Roles"][0]
    task=current["Tasks"][0]["ID"]
    current=action(first_id,"askTask",TaskID=task,Recipient=key, Text="What should I test?",MessageID=secrets.token_hex(16))
    assert current["Tasks"][0]["Conversation"][0]["Answer"]=="Check the stock boundary." and current["Tasks"][0]["Status"]=="backlog"
    print("PASS native hub to Cude Runner and simulated Codex reply")
    action(first_id, "new")
    action(first_id, "ready", Choice="api")
    next_state = action(first_id, "install", Text="Inventory")
    assert next_state["Current"]["ID"] != saved_id
    machines = api("workspace")["Machines"]
    rows = {(m["State"]["ID"], p["ID"]): p for m in machines for p in m["State"]["Projects"]}
    assert len(rows) == 3 and sum(p["Name"] == "Storefront" for p in rows.values()) == 2
    assert rows[first_id, saved_id]["Stats"]["Total"] == 1
    assert all(p["Stats"]["Total"] == 0 for (host, _), p in rows.items() if host == second_id)
    for op, archived, canceled in [
        ("cancelProject", False, True),
        ("archiveProject", True, True),
        ("restoreProject", False, True),
        ("reopenProject", False, False),
    ]:
        result = action(first_id, op, PlanID=saved_id)
        assert result["Current"]["ID"] == next_state["Current"]["ID"]
        item = next(p for p in result["Projects"] if p["ID"] == saved_id)
        assert bool(item.get("Archived")) == archived and bool(item.get("Canceled")) == canceled
        assert result["Events"][0]["ProjectID"] == saved_id
    print("PASS inactive project cancellation, archive, restore and reopen")
    reopened = action(first_id, "open", PlanID=saved_id)
    assert reopened["Current"]["ID"] == saved_id and len(reopened["Tasks"]) == 1
    assert len(reopened["Tasks"][0]["Conversation"]) == 1 and reopened["Tasks"][0]["Status"] == "backlog"
    assert reopened["Events"][0]["ProjectID"] == saved_id
    print("PASS organization directory, duplicate names, inactive totals, exact board and event identity")
    host = next(m for m in api("workspace")["Machines"] if m["State"]["ID"] == first_id)
    ref = host["Records"][saved_id]
    query = dict(Machine=first_id, Project=saved_id, ID=ref["ID"])
    records = api("records", **query)
    assert [r["Change"]["Operation"] for r in records["Entries"]] == [
        "reopenProject", "restoreProject", "archiveProject", "cancelProject",
        "askTask", "add", "setWorkflow", "install"]
    assert ref["Revision"] == 8
    detail = api("records", Revision=4, **query)
    assert detail["Tasks"][0]["ID"] == task and "Conversation" not in detail["Tasks"][0]
    assert "Check the stock boundary." not in json.dumps(detail)
    reject("records", secrets.token_hex(32), **query)
    print("PASS isolated Hub revision history and redacted task details")
    return query, records


def mcp_document(host):
    grant = api("mcp-access", Op="create", Name="Compose smoke", Scope="work", Days=1)

    def call(name, **args):
        data = dict(jsonrpc="2.0", id=1, method="tools/call",
                    params=dict(name="cude_" + name, arguments=args))
        headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
                   "Authorization": "Bearer " + grant["Secret"], "MCP-Protocol-Version": "2025-11-25"}
        req = urllib.request.Request(base + "/mcp", json.dumps(data).encode(), headers)
        with urllib.request.urlopen(req, timeout=5) as res:
            result = json.load(res)["result"]
        assert not result.get("isError"), name
        return result["structuredContent"]

    try:
        machine = next(m for m in call("machines")["machines"] if m["id"] == host)
        board = dict(machine=host, project=machine["current"])
        policy = call("plan", machine=host)["plan"]["git"]
        assert policy == {"branching": "hybrid", "mergeAuthority": "manual", "writesEnabled": False}
        version = machine["version"]
        assert call("add_task", **board, version=version, title="Independent document",
                    criteria="Review", output="document", priority="P2")["accepted"]
        machines = wait_for(lambda ms: any(m["State"]["ID"] == host and not m["Pending"]
                                           and m["State"]["Version"] > version for m in ms))
        state = next(m["State"] for m in machines if m["State"]["ID"] == host)
        assert not state["Error"]
        assert call("tasks", **board)["tasks"][-1]["id"] == state["Tasks"][-1]["ID"]
        print("PASS MCP task round trip with subscription Runner and database")
        if not release:
            previous = state["Version"]
            assert call("report_bug", **board, version=previous, title="Last row missing",
                        expected="Include every row", severity="critical")["accepted"]
            machines = wait_for(lambda ms: any(m["State"]["ID"] == host and not m["Pending"]
                                               and m["State"]["Version"] > previous for m in ms))
            state = next(m["State"] for m in machines if m["State"]["ID"] == host)
            assert not state["Error"], state["Error"]
            bug = call("work_items", **board)["items"][-1]
            assert bug["kind"] == "bug" and bug["blockedBy"]
            assert bug["item"]["Work"]["Bug"]["Severity"] == "critical"
            assert bug["item"]["Criteria"] == "Include every row" and not bug["item"]["TaskIDs"]
            print("PASS typed bug intake over MCP, Runner and Hub without execution")
        return state
    finally:
        api("mcp-access", Op="revoke", ID=grant["Keys"][-1]["ID"])


def check_parallel(first_id, second_id):
    catalog = api("workspace")["Catalog"]
    states = {m["State"]["ID"]: m["State"] for m in api("workspace")["Machines"]}
    profile = next(p for p in states[second_id]["Models"] if p["ID"] == "codex")
    for op in ("assign", "configure"):
        catalog = api("agents", Op=op, Version=catalog["Version"], Machine=second_id,
                      AgentID="developer", Profiles=[] if op == "assign" else [profile])
    configured = action(second_id, "branching", Choice="task")
    assert configured["Plan"]["Branching"] == "task"
    configured = action(second_id, "mergeAuthority", Choice="authorized-bot")
    assert configured["Plan"]["MergeAuthority"] == "authorized-bot"
    assert configured["Plan"]["Branching"] == "task"
    print("PASS project Git settings persisted without a provider write")
    action(first_id, "setWorkflow", WorkflowID="solo", WorkflowRevision=1)
    jobs = []
    for host in (first_id, second_id):
        state = mcp_document(host) if host == first_id else action(host, "add", Text="Independent document", Output="document", Priority="P2")
        task = state["Tasks"][-1]
        if host == first_id:
            state = action(host, "knowledge", Note=dict(Title="Page size", Kind="Contract",
                           Body="Use twenty results.", TaskIDs=[task["ID"]]))
            assert state["Plan"]["Knowledge"][0]["Revision"] == 1
        jobs.append(dict(Machine=host, Version=state["Version"], Op="task", TaskID=task["ID"],
                         PlanID=state["Current"]["ID"], CatalogVersion=catalog["Version"]))
    for job in jobs:
        assert api("action", **job)
    wait_for(lambda ms: sum(job["Status"] == "running" and job["Kind"] == "task"
                            for job in api("jobs")["Jobs"]) == 2)
    try:
        api("action", **jobs[0])
    except urllib.error.HTTPError as err:
        assert err.code == 409
    else:
        raise AssertionError("Duplicate job admitted while the same task was running")
    machines = wait_for(lambda ms: all(not m["Pending"] and not m["State"]["Busy"]
                                      and m["State"]["Tasks"][-1]["Status"] == "review" for m in ms))
    for job in jobs:
        m = next(m for m in machines if m["State"]["ID"] == job["Machine"])
        assert not m.get("RecordProblem") and not m["State"]["Error"]
        result = m["State"]["Tasks"][-1]
        assert result["ID"] == job["TaskID"] and result["Status"] == "review"
        assert result["Check"]["Status"] == "pass"
        ref = m["Records"][job["PlanID"]]
        change = api("records", Machine=job["Machine"], ID=ref["ID"], Project=job["PlanID"])["Entries"][0]["Change"]
        assert change["Generation"] == 1 and change["StartedAt"] and change["FinishedAt"]
    for machine in machines:
        current = machine["State"]
        refs = current["Tasks"][-1].get("Inputs", [])
        if current["ID"] == first_id:
            assert len(refs) == 1 and refs[0]["Revision"] == 1 and len(refs[0]["Checksum"]) == 64
            assert refs[0]["ID"] == current["Plan"]["Knowledge"][0]["ID"]
        else:
            assert not refs
    print("PASS project reference pinned only on the selected task")
    print("PASS Hub dispatch, duplicate rejection, simultaneous isolated tasks and durable completion times")
    return catalog


def join(directory, name, pair=True):
    code = api("code") if pair else None
    proc = subprocess.Popen([str(exe), "runner", "join", "--hub", base, "--name", name,
                             "--data", str(directory / name), "--share-executions"],
                            stdin=subprocess.PIPE, stdout=subprocess.DEVNULL,
                            env={"HOME": str(directory), "PATH": str(directory)})
    runners.append(proc)
    if code:
        proc.stdin.write((code + "\n").encode())
    proc.stdin.close()
    wait_for(lambda ms: any(m["Online"] and m["State"]["Name"] == name for m in ms))
    if code:
        reject("pair", code, Key=secrets.token_hex(32))
    return proc


def check_organizations(directory):
    target = api("organizations", Op="create", Name="Second workspace")
    assert target["Path"] == "/o/" + target["ID"] + "/"
    url = base + target["Path"].rstrip("/")
    scope = ["--organization", target["ID"]]
    assert json.loads(subprocess.check_output([*bot, *scope, "list"], env=env, cwd=ROOT, text=True)) == []
    local_env = dict(env, HOME=str(directory), CUDE_HOME=str(directory / "second-installation"))
    subprocess.check_call([str(directory / "bin" / "cude"), "runner", "install", "--hub", url,
                           "--data", str(directory / "separate"), "--name", "Separate"], cwd=ROOT, env=local_env)
    workspace = api("workspace", org_base=url)
    assert workspace["Machines"] == [] and len(workspace["Catalog"]["Agents"]) == 5
    assert workspace["Organizations"]["Current"] == target["ID"]
    assert workspace["Organizations"]["Owner"]
    assert not api("jobs", org_base=url)["Jobs"]
    assert api("jobs", org_base=url, Op="pause", Version=0)["Paused"]
    assert not api("jobs")["Paused"]
    diag = [str(directory / "bin" / "cude"), "hub", "diagnostics", *scope]
    assert json.loads(subprocess.check_output(diag, env=env, cwd=ROOT, text=True))["Paused"]
    assert not api("operations")["Paused"]
    code = api("code", org_base=url)
    reject("pair", code, Key=secrets.token_hex(32))
    proc = subprocess.Popen([str(directory / "bin" / "cude"), "runner", "start"], stdin=subprocess.PIPE,
                            stdout=subprocess.DEVNULL, cwd=ROOT, env=local_env)
    runners.append(proc)
    proc.stdin.write((code + "\n").encode())
    proc.stdin.close()
    wait_for(lambda ms: len(ms) == 2 and len(api("workspace", org_base=url)["Machines"]) == 1)
    proc.send_signal(signal.SIGINT)
    assert proc.wait(timeout=8) == 0
    assert len(api("workspace")["Machines"]) == 2
    print("PASS independent organization, agent catalog, queue, pairing and native Runner")
    return url


def check_sql_recovery():
    # Keep destructive fixtures out of the installation used for restore checks.
    if not shutil.which("go"):
        print("SKIP SQL recovery fixtures require Go")
        return
    child = dict(os.environ, POSTGRES_PASSWORD=secrets.token_hex(24))
    container = subprocess.check_output([
        "docker", "run", "--rm", "-d", "--tmpfs", "/var/lib/postgresql/data",
        "-e", "POSTGRES_PASSWORD", "-p", "127.0.0.1::5432", "postgres:17-alpine"
    ], env=child, text=True, timeout=60).strip()
    try:
        addr = subprocess.check_output(["docker", "port", container, "5432/tcp"], text=True).strip()
        assert addr.startswith("127.0.0.1:") and addr.split(":")[-1].isdigit()
        for _ in range(60):
            if subprocess.run(["docker", "exec", container, "pg_isready", "-h", "127.0.0.1",
                               "-U", "postgres"], stdout=subprocess.DEVNULL).returncode == 0:
                break
            time.sleep(0.5)
        else:
            raise TimeoutError("Isolated SQL fixture unavailable")
        dsn = "host=127.0.0.1 port=" + addr.split(":")[-1] + " user=postgres dbname=postgres sslmode=disable"
        tests = dict(os.environ, CUDE_TEST_POSTGRES=dsn + " password=" + child["POSTGRES_PASSWORD"])
        subprocess.run(["go", "test", "-v", "-count=1", "-race", "./internal/relay", "-run",
                        "^Test(Operational|Readiness|Diagnostics|ScheduledLeaseAndStaleResults|ScheduledCapacitySimulation)"],
                       cwd=ROOT, env=tests, check=True, timeout=180)
    finally:
        subprocess.run(["docker", "stop", "-t", "3", container], check=True, stdout=subprocess.DEVNULL)


def check_database_outage(other_base):
    # Both disposable Runners have stopped. Interrupt only this test database.
    assert env["COMPOSE_PROJECT_NAME"].startswith("cudetest")
    assert all(p.poll() is not None for p in runners)
    before = api("audit")["Head"]
    assert api("operations")["Ready"] and api("operations", org_base=other_base)["Paused"]
    compose("stop", "database")
    try:
        assert get("/livez") == b"ok\n"
        for endpoint in ["/healthz", "/readyz"]:
            try:
                get(endpoint)
                raise AssertionError("Probe missed the outage")
            except urllib.error.HTTPError as err:
                assert err.code == 503 and not err.read()
        snapshot = api("operations")
        assert not snapshot["Ready"] and snapshot["Database"] == "unavailable"
        assert "database" in snapshot["Findings"] and snapshot["Available"] == 0
    finally:
        started = time.monotonic()
        compose("start", "database")
    while time.monotonic() - started < 60:
        if api("operations")["Ready"]:
            break
        time.sleep(0.5)
    else:
        raise TimeoutError("Readiness did not recover within 60 seconds")
    assert get("/readyz") == b"ok\n" and get("/healthz") == b"ok\n"
    assert api("audit", Checkpoint=before)["Comparison"] == "current"
    assert api("operations", org_base=other_base)["Paused"]
    elapsed = time.monotonic() - started
    assert elapsed <= 60
    print(f"PASS database outage, liveness, isolated queue and audit continuity, recovered in {elapsed:.2f}s")


def get(path):
    with urllib.request.urlopen(base + path, timeout=8) as response:
        return response.read()


try:
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp)
        env.update(CUDE_HOME=str(path / "state"), CUDE_BIN_DIR=str(path / "bin"))
        initial = prepare_baseline()
        subprocess.check_call(["bash", "install.sh", "--source", str(initial)], env=env, cwd=initial)
        admin = start()
        bot = [str(path / "bin" / "cude"), "hub", "bot"]
        assert json.loads(subprocess.check_output([*bot, "list"], env=env, cwd=ROOT, text=True)) == []
        scope = json.dumps(dict(machine="runner", project="first", repository="github:1"))
        removed = subprocess.check_output([*bot, "remove"], input=scope, env=env, cwd=ROOT, text=True)
        assert json.loads(removed) == {"removed": True}
        status = json.dumps(dict(machine="runner", project="first", task="one", version=1,
                                 approvedRevision="a"*64, fingerprint="b"*64, expectedHead="c"*40))
        probe = subprocess.run([*bot, "status"], input=status, capture_output=True, env=env, cwd=ROOT, text=True, timeout=30)
        assert probe.returncode and not probe.stdout.strip() and "Read the current plan again" in probe.stderr
        print("PASS private bot control socket starts empty and rejects status without a current plan")
        assert get("/healthz") == b"ok\n" and b"app.js" in get("/")
        assert get("/readyz") == get("/livez") == b"ok\n"
        report = json.loads(subprocess.check_output([str(path / "bin" / "cude"), "hub", "diagnostics"],
                                                    cwd=ROOT, env=env, text=True))
        assert report["Ready"] and report["Database"] == "ready" and report["Registered"] == 0
        assert admin not in json.dumps(report)
        if not release:
            check_sql_recovery()
        assert api("workspace")["Downloads"]
        assert b'name="application-name" content="cude"' in get("/")
        for name in ("cude-ai.svg", "cude-ai-dark.svg", "cude-icon.svg", "cude-icon.png"):
            assert get("/brands/" + name) == (ROOT / "assets" / "brand" / name).read_bytes()
        assert b"https://cude.ai" in get("/app.js")
        verify_distribution("0.27.0-preview.8" if release else version)
        settings = api("integrations", Op="list")
        assert len(settings["Providers"]) == 6 and all(not x["Connected"] for x in settings["Providers"])
        gitlab = next(item for item in settings["Providers"] if item["Provider"] == "gitlab")
        assert gitlab["Callback"] == base + "/oauth/gitlab/callback"
        reject("integrations", secrets.token_hex(32), Op="list")
        print("PASS integration inventory, private access and custom callback port")
        os_name = platform.system().lower()
        arch = {"aarch64": "arm64", "arm64": "arm64", "x86_64": "amd64"}[platform.machine()]
        exe = path / ("cude-" + os_name + "-" + arch)
        manifest = get("/downloads/SHA256SUMS").decode().splitlines()
        assert len(manifest) == 4
        for line in manifest:
            expected, name = line.split()
            binary = get("/downloads/" + name)
            assert hashlib.sha256(binary).hexdigest() == expected
            if name == exe.name:
                exe.write_bytes(binary)
                exe.chmod(0o700)
        assert subprocess.check_output([str(exe), "version"], text=True).startswith("cude ")
        assert "https://cude.ai" in subprocess.check_output([str(exe)], text=True)
        print("PASS cude product identity, homepage, CLI and isolated hub callbacks")
        print("PASS one-command boot, private admin link, dashboard and four runner checksums")
        fake = path / "codex"
        fake.write_text("""#!/bin/sh
[ "$1" = login ] && { echo Logged in using ChatGPT; exit 0; }
input=$(/bin/cat)
case "$input" in
 *'Independent document'*) /bin/sleep 4; echo '{"text":"Reviewed","code":"Decision and rationale.","ok":true}' ;;
 *'Simulate unavailable connection'*) exit 7 ;;
 *'Add stock filter'*) echo '{"answer":"Check the stock boundary."}' ;;
 *) exit 1 ;;
esac
""")
        fake.chmod(0o700)
        node = shutil.which("node")
        if node:
            (path / "node").symlink_to(node)
        first = join(path, "first")
        second = join(path, "second")
        machines = wait_for(lambda ms: len(ms) == 2 and all(m["Online"] for m in ms))
        first_state = next(m["State"] for m in machines if m["State"]["Name"] == "first")
        machine_id = first_state["ID"]
        assert first_state["Auth"]["codex"]["Value"] == "ok"
        assert first_state["SupportsIntegrations"]
        catalog = api("workspace")["Catalog"]
        assert len(catalog["Agents"]) == 5 and len(catalog["Workflows"]) == 3
        assert all("Role" not in a for a in catalog["Agents"])
        catalog = api("agents", Op="create", Version=catalog["Version"], Spec={
            "Name": "UX Engineer", "Purpose": "Improve accessibility", "Instructions": "Check contrast", "Output": "Report"})
        custom = catalog["Agents"][-1]
        catalog = api("agents", Op="workflow", Version=catalog["Version"], Workflow={"Name": "Accessibility",
            "Steps": [{"ID": "edit", "Kind": "draft", "Name": "Update UI", "AgentID": custom["ID"], "When": "always"}]})
        assert catalog["Workflows"][-1]["Steps"][0]["AgentID"] == custom["ID"]
        print("PASS custom agent and workflow through the hub API")
        for op in ["assign", "configure"]:
            profiles = [] if op == "assign" else [next(p for p in first_state["Models"] if p["ID"] == "codex")]
            catalog = api("agents", Op=op, Version=catalog["Version"], Machine=machine_id,
                          AgentID="developer", Profiles=profiles)
        print("PASS two CLI registrations, one-time codes, machine-specific model configuration")
        if node:
            second_id = next(m["State"]["ID"] for m in machines if m["State"]["Name"] == "second")
            query, records = check_directory(machine_id, second_id)
            catalog = check_parallel(machine_id, second_id)
            for name, runner_id in (("first", machine_id), ("second", second_id)):
                raw = subprocess.check_output([str(exe), "runner", "executions", "--data", str(path/name),
                                               "--runner", runner_id, "--limit", "1"], text=True)
                latest = json.loads(raw)["runs"][0]
                assert latest["runner"] == runner_id and latest["outcome"] == "review"
                assert latest["cleanup"] == "removed" and latest["workspaceBytes"] == 0
                assert latest["attempts"][0]["cpuMicros"] is not None
                assert "Independent document" not in raw and "Decision and rationale" not in raw
                project = latest["project"]
                web = api("executions", Machine=runner_id, Project=project)
                assert web["runs"][0] == latest and not web["partial"]
                assert latest["id"] not in json.dumps(api("workspace"))
                reject("executions", secrets.token_hex(32), Machine=runner_id, Project=project)
            print("PASS local and web execution history, resource measurements and workspace cleanup on both Runners")
            records = api("records", **query)
            metrics = api("metrics", **query)
            assert metrics["Last"] == records["Entries"][0]["Revision"] and metrics["Runs"] == 1
            assert 0 <= metrics["Utilization"] <= 100 and metrics["MergeSeconds"] is None
            assert "Actor" not in metrics and "Tasks" not in metrics
            reject("metrics", secrets.token_hex(32), **query)
            print("PASS project metrics, measured occupancy and missing durations")
        else:
            print("SKIP organization directory test requires Node.js 22+ on the host")
        other_base = check_organizations(path)
        for p in [first, second]:
            p.send_signal(signal.SIGINT)
            assert p.wait(timeout=8) == 0
        check_database_outage(other_base)
        checkpoint = api("audit")["Head"]
        old_admin = admin
        hub_image = subprocess.check_output(["docker", "inspect", "--format", "{{.Config.Image}}",
                                            compose("ps", "-q", "hub").strip()], text=True).strip()
        compose("down")
        if node:
            rehearse_restore(hub_image, old_admin, catalog, query, records, metrics, checkpoint)
        if release:
            assert node, "The upgrade drill requires project history fixtures"
            admin = exercise_upgrade()
        else:
            admin = start("update")
        reject("workspace", old_admin)
        restored = api("workspace")
        assert restored["Catalog"] == catalog
        assert api("jobs", org_base=other_base)["Paused"] and not api("jobs")["Paused"]
        other = api("workspace", org_base=other_base)
        assert len(other["Machines"]) == 1 and other["Machines"][0]["State"]["Name"] == "Separate"
        print("PASS two organization registries and scheduling policies after restart")
        assert len(restored["Machines"]) == 2 and not any(m["Online"] for m in restored["Machines"])
        if node:
            assert api("records", **query) == records
            assert api("metrics", **query) == metrics
        reconnected = join(path, "first", pair=False)
        if node:
            assert api("records", **query) == records
            assert api("metrics", **query) == metrics
            print("PASS offline history and duplicate-free reconnection after upgrade")
        assert api("revoke", Machine=machine_id)
        assert reconnected.wait(timeout=10) != 0
        remaining = api("workspace")["Machines"]
        assert len(remaining) == 1 and remaining[0]["State"]["Name"] == "second"
        print("PASS CLI upgrade, volume persistence, rotated admin link, reconnect and selective revocation")
finally:
    for proc in runners:
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=10)
    compose("down", "--volumes", "--rmi", "local")
