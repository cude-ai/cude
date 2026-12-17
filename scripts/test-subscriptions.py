"""Exercise subscription prompts on two independent runner terminals with synthetic CLIs."""
import json
import os
from pathlib import Path
import pty
import signal
import subprocess
import sys
import tempfile
import time
import urllib.request

binary = Path(sys.argv[1]).resolve()
processes = []
terminals = []


def api(endpoint, **body):
    request = urllib.request.Request(
        base + "/api/" + endpoint,
        json.dumps(body).encode(),
        {"Content-Type": "application/json", "Authorization": "Bearer " + admin},
    )
    with urllib.request.urlopen(request, timeout=5) as response:
        return json.load(response)


def wait_for(predicate):
    for _ in range(120):
        workspace = api("workspace")
        assert "local-only-marker" not in json.dumps(workspace)
        states = {m["State"]["Name"]: m["State"] for m in workspace["Machines"]}
        if len(states) == 2 and predicate(states):
            return states
        time.sleep(0.1)
    raise RuntimeError("Runner status timed out")


def launch(home, args, terminal=None):
    process = subprocess.Popen(
        [str(binary)] + args,
        env={"HOME": str(home), "PATH": str(root)},
        stdin=terminal,
        stdout=terminal if terminal is not None else subprocess.PIPE,
        stderr=terminal,
        text=True,
    )
    processes.append(process)
    return process


with tempfile.TemporaryDirectory() as name:
    root = Path(name)
    try:
        stub = root / "opencode"
        stub.write_text("""#!/bin/sh
set -eu
case "$*" in
 'auth list --pure')
   if [ -f "$HOME/signed-in" ]; then echo 'OpenAI oauth'; fi;;
 'auth login --provider openai --pure')
   echo local-only-marker
   read -r approval
   [ "$approval" = approve ]
   echo local-only-marker > "$HOME/signed-in";;
 *) exit 1;;
esac
""")
        stub.chmod(0o700)
        hub = launch(root, ["hub", "--data", str(root / "hub"), "--port", "0"])
        hub.stdout.readline()
        base, admin = hub.stdout.readline().strip().split("/#")
        assert api("subscriptions", Version=1, Tools=["opencode"])["Version"] == 2
        for label in ("first", "second"):
            home = root / label
            home.mkdir(mode=0o700)
            code = api("code")
            master, slave = pty.openpty()
            terminals.append(master)
            launch(home, ["join", "--hub", base, "--tools", "organization",
                          "--interactive-login", "--name", label], slave)
            os.close(slave)
            os.write(master, (code + "\n").encode())
            deadline = time.monotonic() + 10
            while not any(m["State"]["Name"] == label for m in api("workspace")["Machines"]):
                if time.monotonic() > deadline:
                    raise RuntimeError("Pairing timed out")
                time.sleep(0.1)
        states = wait_for(lambda data: all(x["InteractiveLogin"] for x in data.values()))
        for s in states.values():
            assert s["Auth"]["opencode"]["Value"] == "login"
            assert api("action", Op="connectCLI", Choice="opencode", Machine=s["ID"], Version=s["Version"])
        wait_for(lambda data: all("sign-in" in s["Busy"] for s in data.values()))
        os.write(terminals[0], b"approve\n")
        states = wait_for(lambda data: data["first"]["Auth"]["opencode"]["Value"] == "ok")
        assert states["second"]["Auth"]["opencode"]["Value"] == "login"
        assert not (root / "second" / "signed-in").exists()
        os.write(terminals[1], b"approve\n")
        wait_for(lambda data: all(x["Auth"]["opencode"]["Value"] == "ok" for x in data.values()))
        for f in (root / "hub").rglob("*"):
            if f.is_file():
                assert b"local-only-marker" not in f.read_bytes()
        print("PASS native hub / organization defaults, two terminals, separate approvals, no provider output in workspace or hub files")
    finally:
        for process in reversed(processes):
            if process.poll() is None:
                process.send_signal(signal.SIGINT)
                try:
                    process.wait(timeout=6)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait()
        for fd in terminals:
            os.close(fd)
