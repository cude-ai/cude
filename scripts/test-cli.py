"""Test the public installer, isolated Compose calls and a native runner with a local test hub."""
import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import tempfile
import threading

root = Path(__file__).resolve().parents[1]
arch = {"x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine()]
asset = "cude-" + platform.system().lower() + "-" + arch
received = threading.Event()
damage = False
version = json.loads((root / "package.json").read_text())["version"]
advertised = version
duplicate = False


class Hub(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def send(self, body):
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/downloads/VERSION":
            self.send((advertised + "\n").encode())
        elif self.path == "/downloads/SHA256SUMS":
            line = (hashlib.sha256(binary).hexdigest()+"  "+asset+"\n").encode()
            self.send(line * (2 if duplicate else 1))
        elif self.path == "/downloads/"+asset:
            self.send(b"bad" if damage else binary)
        else:
            self.send_error(404)

    def do_POST(self):
        data = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.path == "/api/pair":
            assert len(data["Key"]) == 64
            self.send(b"true")
        elif self.path == "/api/poll":
            assert data["Name"] == "Test Runner" and data["SupportsFeatures"] and data["ShareExecutions"]
            received.set()
            self.send(b"{}")
        else:
            self.send_error(404)


with tempfile.TemporaryDirectory() as work:
    base = Path(work)
    bindir = base / "tools"
    home = base / "state"
    cli = bindir / "cude"
    env = dict(os.environ, CUDE_HOME=str(home), CUDE_BIN_DIR=str(bindir),
               PATH=str(bindir)+":"+os.environ["PATH"], COMPOSE_PROJECT_NAME="cudeclitest")
    subprocess.run(["bash", "install.sh", "--source", str(root)], cwd=root, env=env, check=True)

    def run(*args, fail=False, extra=None):
        proc = subprocess.run([str(cli), *args], env={**env, **(extra or {})}, cwd=work,
                              text=True, capture_output=True, timeout=30)
        assert bool(proc.returncode) == fail, (args, proc.stderr)
        return proc.stdout

    assert run("version").strip() == "cude " + json.loads((root / "package.json").read_text())["version"]
    # A local verifier double only tests argument binding and failure ordering.
    # The release workflow checks GitHub's actual attestation before publication.
    gh = bindir / "gh"
    gh.write_text("""#!/bin/sh
set -eu
echo "$*" >> "$CUDE_HOME/verification"
test "$GH_HOST" = github.com
case "$1" in
  api) echo 1234567890123456789012345678901234567890 ;;
  attestation) test "$2" = verify && test "$3" != "" && test -f "$3" && test "$ACCEPT" = yes ;;
  release) test "$2" = download && test "$6" = --pattern && test "$8" = --dir
           cp "$ASSETS/$7" "$9/$7" ;;
  *) exit 2 ;;
esac
""")
    gh.chmod(0o700)
    env.update(ACCEPT="no", ASSETS=str(root))
    sha = "a" * 40
    run("verify", str(cli), "--commit", sha, fail=True)
    run("verify", str(cli), "--commit", sha, extra={"ACCEPT": "yes"})
    verification = (home / "verification").read_text()
    assert "--source-digest " + sha in verification and "--source-ref refs/tags/v" + version in verification
    assert "--signer-workflow cude-ai/cude/.github/workflows/distribution.yml" in verification
    assert "--repo cude-ai/cude --deny-self-hosted-runners" in verification
    run("verify", str(cli), "--commit", "main", fail=True)
    run("update", "--version", "0.27.0-preview.8", fail=True)
    run("update", "--version", "../invalid", fail=True)
    run("update", "--version", version, fail=True)
    assert cli.read_bytes() == (root / "internal/relay/manager.sh").read_bytes()
    print("PASS provenance binding, failed installer verification and downgrade refusal")
    docker = bindir / "docker"
    docker.write_text("""#!/bin/sh
echo "$*" >> "$CUDE_HOME/calls"
for arg in "$@"; do
    if test "$prev" = "--project-directory"; then dir=$arg; fi
    prev=$arg
done
case "$*" in
  *"exec -T hub /cude version") sed -n 's/^version=/cude /p' "$dir/internal/relay/manager.sh" ;;
  *"exec -T hub /cude hub-diagnostics default")
    if test "$TEST_FAIL" = readiness; then echo '{"Ready":false}'; else echo '{"Ready":true}'; fi ;;
  *"up --build"*)
    if test "$TEST_FAIL" = interrupt; then kill -TERM "$PPID"; exit 143; fi
    test -z "$TEST_FAIL" || exit 1 ;;
esac
exit 0
""")
    docker.chmod(0o700)
    run("hub", "update", "--source", str(root), fail=True)
    if os.environ.get("CUDE_TEST_RELEASE"):
        env["ASSETS"] = os.environ["CUDE_TEST_RELEASE"]
        run("update", "--version", version, extra={"ACCEPT": "yes"})
        assert cli.read_bytes() == (root / "internal/relay/manager.sh").read_bytes()
        run("hub", "install", fail=True)
        assert not (home / "hub/current").exists() and "up --build" not in (home / "calls").read_text()
        other = base / "official"
        run("hub", "install", extra={"CUDE_HOME": str(other), "ACCEPT": "yes"})
        stage = Path((other / "hub/current").read_text().strip())
        assert (stage / "Dockerfile").read_bytes() == (root / "Dockerfile.release").read_bytes()
        assert (stage / "distribution/VERSION").read_text().strip() == version
        print("PASS signed bundle path and refusal before extraction or Compose startup")
    run("hub", "install", "--source", str(root))
    pointer = home / "hub/current"
    old = pointer.read_text()
    old_manager = Path(old.strip()) / "internal/relay/manager.sh"
    old_manager.write_text("version=0.25.0-preview.8\n")
    run("hub", "update", "--source", str(root), fail=True)
    assert pointer.read_text() == old
    # Exercise the legacy path without the per-build image override.
    (old_manager.parents[3] / "image.yaml").unlink()
    old_manager.write_text("version=0.27.0-preview.8\n")
    settings = home / "hub/hub.env"
    settings.write_text("CUDE_PORT=7432\n")
    run("hub", "update", "--source", str(root), extra={"TEST_FAIL": "yes"}, fail=True)
    assert pointer.read_text() == old
    run("hub", "update", "--source", str(root), extra={"TEST_FAIL": "interrupt"}, fail=True)
    assert pointer.read_text() == old and settings.read_text() == "CUDE_PORT=7432\n"
    pending = home / "hub/pending"
    assert pending.read_text() == old
    run("hub", "start", fail=True)
    run("hub", "rollback")
    assert not pending.exists() and pointer.read_text() == old
    run("hub", "update", "--source", str(root), extra={"TEST_FAIL": "readiness"}, fail=True)
    assert pending.read_text() == old
    run("hub", "rollback")
    run("hub", "start")
    run("hub", "update", "--source", str(root))
    assert (home / "hub/previous").read_text() == old
    assert old != pointer.read_text() and settings.read_text() == "CUDE_PORT=7432\n"
    run("hub", "rollback")
    assert pointer.read_text() == old and not pending.exists()
    run("hub", "rollback", fail=True)
    run("hub", "install", "--source", str(root), fail=True)
    (home / "hub/previous").write_text(str(home / "hub/source.12345678/../../app"))
    run("hub", "rollback", fail=True)
    (home / "hub/previous").unlink()
    (home / "hub/.changing").mkdir()
    run("hub", "update", "--source", str(root), fail=True)
    (home / "hub/.changing").rmdir()
    for action in ("start", "status", "restart", "dashboard", "stop"):
        run("hub", action)
    run("hub", "bot", "list")
    run("hub", "bot", "--organization", "1"*24, "list")
    run("hub", "bot", "--organization", "../wrong", "list", fail=True)
    subprocess.run([str(cli), "hub", "bot", "status"], env=env, cwd=work, input=b"{}", check=True, timeout=30)
    run("hub", "bot", "status", "unexpected", fail=True)
    run("hub", "bot", "unknown", fail=True)
    run("hub", "bot", "set", "unexpected", fail=True)
    run("hub", "diagnostics")
    run("hub", "diagnostics", "--organization", "1"*24)
    run("hub", "diagnostics", "--organization", "../other", fail=True)
    run("hub", "diagnostics", "--hub", "https://example.org", fail=True)
    calls = (home / "calls").read_text()
    assert "exec -T hub /cude hub-diagnostics default" in calls
    assert "exec -T hub /cude hub-diagnostics " + "1"*24 in calls
    assert "exec -T hub /cude bot-control list" in calls
    assert "exec -T hub /cude bot-control o/" + "1"*24 + "/list" in calls
    assert "exec -T hub /cude bot-control status" in calls
    assert "up --build --detach --wait" in calls and "--project-name cudeclitest" in calls
    assert "up --no-build --detach --wait" in calls and "--volumes" not in calls
    print("PASS Installer and simulated Compose lifecycle including a failed update")
    if os.environ.get("CUDE_TEST_RELEASE"):
        binary = (Path(os.environ["CUDE_TEST_RELEASE"]) / asset).read_bytes()
    else:
        subprocess.run(["go", "build", "-trimpath", "-o", str(base/"native"), "./cmd/cude"], cwd=root, check=True)
        binary = (base/"native").read_bytes()
    server = ThreadingHTTPServer(("127.0.0.1", 0), Hub)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = "http://127.0.0.1:"+str(server.server_port)
    run("runner", "install", "--hub", "http://external.example", fail=True)
    run("runner", "install", "--hub", url, "--worktree-repo", "github:1=relative", fail=True)
    run("runner", "install", "--hub", url, "--worktree-repo", "github:1=/first",
        "--worktree-repo", "github:1=/second", fail=True)
    run("agent", "install", "--hub", url, "--name", "Test Runner", "--data", str(base/"runner-data"),
        "--share-executions", "--worktree-repo", "github:1="+str(base/"repo with spaces"))
    assert json.loads(run("runner", "executions", "--limit", "3"))["runs"] == []
    run("runner", "executions", "--limit", "0", fail=True)
    assert run("runner", "version") == run("version")
    invalid_plan = subprocess.run(
        [str(cli), "runner", "bundle", "--repo", str(base), "--out", str(base / "draft.bundle")],
        input="{}", env=env, cwd=work, capture_output=True, text=True, timeout=10,
    )
    assert invalid_plan.returncode and "Usage: cude runner bundle" in invalid_plan.stderr
    assert not (base / "draft.bundle").exists()
    run("runner", "rollback", fail=True)
    advertised = "0.27.0-preview.8"
    run("runner", "update", fail=True)
    advertised = version
    duplicate = True
    run("runner", "update", fail=True)
    duplicate = False
    damage = True
    run("runner", "update", fail=True)
    assert (home/"runner/cude").read_bytes() == binary
    damage = False
    original = binary
    binary = b"#!/bin/sh\necho cude 0.1.0\n"
    run("runner", "update", fail=True)
    assert (home/"runner/cude").read_bytes() == original
    binary = original
    runner = home / "runner"
    flags = (runner / "args").read_bytes()
    legacy = b"#!/bin/sh\necho cude 0.27.0-preview.8\n"
    (runner / "cude").write_bytes(legacy)
    run("runner", "update")
    saved = runner / ("cude." + (runner / "previous").read_text().strip())
    assert saved.read_bytes() == legacy
    saved.write_bytes(b"damaged")
    run("runner", "rollback", fail=True)
    assert (runner / "cude").read_bytes() == original
    saved.write_bytes(legacy)
    run("runner", "rollback")
    assert run("runner", "version").strip() == "cude 0.27.0-preview.8"
    assert (runner / "args").read_bytes() == flags and not saved.exists()
    run("runner", "update")
    run("runner", "update", "--official", fail=True)
    assert not (runner / "official").exists()
    run("runner", "update", "--official", extra={"ACCEPT": "yes"})
    assert (runner / "official").is_file()
    run("runner", "update", fail=True)
    print("PASS Runner compatibility, duplicate checksums, rollback integrity and enrollment settings")
    proc = subprocess.Popen([str(cli), "runner", "start"], cwd=work, env=env, stdin=subprocess.PIPE,
                            stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, text=True)
    try:
        proc.stdin.write("synthetic-pairing-code\n")
        proc.stdin.close()
        assert received.wait(12), "Native runner failed to pair with the local hub"
    finally:
        if proc.poll() is None:
            proc.terminate()
        proc.wait(timeout=10)
        server.shutdown()
        server.server_close()
    assert "synthetic-pairing-code" not in (home/"runner/args").read_text()
    log = base/"runner-data"/"executions"
    log.mkdir(exist_ok=True, mode=0o700)
    damaged = log/("0"*19+"-"+"a"*24+".json")
    damaged.write_text("invalid")
    assert json.loads(run("runner", "executions"))["unreadableRecords"] == 1
    assert json.loads(run("runner", "executions", "--data", str(base/"other")))["unreadableRecords"] == 0
    local = run("runner", "diagnostics")
    health = json.loads(local)
    assert health["Bound"] and health["Unreadable"] == 1 and health["History"]
    assert str(base) not in local and url not in local and damaged.name not in local
    assert not json.loads(run("runner", "diagnostics", "--data", str(base/"other")))["Private"]
    assert not (base/"other").exists()
    run("runner", "diagnostics", "--unknown", fail=True)
    print("PASS Runner installation, checksum rejection, update, native enrollment and heartbeat")
