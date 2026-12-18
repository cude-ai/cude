"""Check a downloaded release on its native target without starting a service."""
import hashlib
import json
from pathlib import Path
import platform
import subprocess
import sys
import tarfile
import tempfile

assets = Path(sys.argv[1]).resolve()
revision = sys.argv[2]
targets = ["linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"]
binaries = {"cude-" + target for target in targets}
expected = binaries | {"manager.sh", "install.sh", "cude-bundle.tar.gz", "release.json"}
assert {item.name for item in assets.iterdir()} == expected | {"SHA256SUMS"}
hashes = {name: hashlib.sha256((assets / name).read_bytes()).hexdigest() for name in expected}
assert (assets / "SHA256SUMS").read_text() == "".join(
    f"{hashes[name]}  {name}\n" for name in sorted(expected))
info = json.loads((assets / "release.json").read_text())
assert info["commit"] == revision and info["storageFormat"] == 2 and info["targets"] == targets
assert info["binaries"] == {name: hashes[name] for name in binaries}
with tarfile.open(assets / "cude-bundle.tar.gz") as bundle:
    seen = set()
    for entry in bundle:
        assert entry.name not in seen and entry.name.split("/")[0] == "cude"
        assert ".." not in entry.name.split("/") and (entry.isfile() or entry.isdir())
        seen.add(entry.name)

    def content(name):
        return bundle.extractfile("cude/" + name).read()

    assert content("distribution/release.json") == (assets / "release.json").read_bytes()
    assert content("distribution/VERSION").decode().strip() == info["version"]
    assert content("internal/relay/manager.sh") == (assets / "manager.sh").read_bytes()
    assert content("install.sh") == (assets / "install.sh").read_bytes()
    assert content("distribution/SHA256SUMS").decode() == "".join(
        f"{hashes[name]}  {name}\n" for name in sorted(binaries))
    for name in binaries:
        assert hashlib.sha256(content("distribution/" + name)).hexdigest() == hashes[name]
    assert content("LICENSE") and content("PERMISSIONS.md") and content("Dockerfile.release")
    assert any(p.startswith("cude/legal/") for p in seen)

arch = {"x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine()]
native = platform.system().lower() + "-" + arch
assert native == sys.argv[3]
with tempfile.TemporaryDirectory() as work:
    binary = Path(work) / "cude"
    binary.write_bytes((assets / ("cude-" + native)).read_bytes())
    binary.chmod(0o700)
    for args in (["version"], ["runner", "version"]):
        assert subprocess.check_output([binary, *args], text=True).strip() == "cude " + info["version"]
    data = Path(work) / "data"
    assert json.loads(subprocess.check_output([binary, "runner", "executions", "--data", data]))["runs"] == []
print("PASS native release", native, info["version"], revision, "and bundled executable digests")
