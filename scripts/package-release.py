"""Build the versioned Cude archive and its public provenance subjects from a clean checkout."""
import argparse
import gzip
import hashlib
import json
from pathlib import Path
import os
import re
import shutil
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
TARGETS = ("linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64")


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def checksum(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def checksums(directory, files):
    return "".join(f"{checksum(directory / name)}  {name}\n" for name in sorted(files))


def metadata(tag):
    version = json.loads((ROOT / "package.json").read_text())["version"]
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-preview\.[0-9]+)?", version) or tag != "v" + version:
        raise SystemExit("Tag and package version must agree")
    lock = json.loads((ROOT / "package-lock.json").read_text())
    versions = [lock["version"], lock["packages"][""]["version"], lock["packages"]["ui"]["version"],
                json.loads((ROOT / "ui/package.json").read_text())["version"]]
    manager = ROOT / "internal/relay/manager.sh"
    baseline = "0.26.0-preview.8"
    if (f'upgrade_from={baseline}' not in manager.read_text().splitlines() or baseline == version or
            any(v != version for v in versions) or
            f'version={version}' not in manager.read_text().splitlines() or
            f'const version = "{version}"' not in (ROOT / "internal/relay/container.go").read_text().splitlines() or
            f"/cude-ai/cude/{tag}/internal/relay/manager.sh" not in (ROOT / "install.sh").read_text() or
            "expected=" + checksum(manager) not in (ROOT / "install.sh").read_text()):
        raise SystemExit("Inconsistent component versions or installer digest")
    if git("status", "--porcelain"):
        raise SystemExit("Use a clean checkout and keep output outside the source tree")
    return {"schema": 1, "version": version, "commit": git("rev-parse", "HEAD"),
            "storageFormat": 2, "upgradeFrom": [baseline], "targets": list(TARGETS)}


def normalize(entry):
    if not (entry.isfile() or entry.isdir()):
        raise ValueError(f"Unexpected source entry {entry.name}")
    entry.uid = entry.gid = entry.mtime = 0
    entry.uname = entry.gname = ""
    entry.mode = 0o755 if entry.isdir() or entry.mode & 0o111 else 0o644
    return entry


def package(tag, output):
    info = metadata(tag)
    output.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as tmp:
        stage = Path(tmp) / "cude"
        stage.mkdir()
        # Copy only the tracked tree. Build the embedded UI from that same snapshot.
        archive = Path(tmp) / "tree.tar"
        git("archive", "--format=tar", "--output=" + str(archive), info["commit"])
        with tarfile.open(archive) as source:
            for member in source:
                normalize(member)
                dest = stage / member.name
                if stage.resolve() not in dest.resolve().parents:
                    raise ValueError(f"Unexpected path {member.name}")
                if member.isdir():
                    dest.mkdir(parents=True, exist_ok=True)
                else:
                    dest.parent.mkdir(parents=True, exist_ok=True)
                    dest.write_bytes(source.extractfile(member).read())
                    dest.chmod(member.mode)
        build = Path(tmp) / "build"
        shutil.copytree(stage, build)
        subprocess.run(["npm", "ci", "--no-audit", "--no-fund"], cwd=build, check=True)
        subprocess.run(["npm", "run", "build"], cwd=build, check=True)
        subprocess.run(["go", "mod", "download"], cwd=build, check=True)
        subprocess.run(["go", "mod", "verify"], cwd=build, check=True)
        downloads = stage / "distribution"
        downloads.mkdir()
        binaries = []
        for target in TARGETS:
            system, arch = target.split("-")
            name = "cude-" + target
            subprocess.run(["go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
                            "-ldflags=-s -w", "-o", str(downloads / name), "./cmd/cude"],
                           cwd=build, check=True, env=dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0"))
            binaries.append(name)
            shutil.copyfile(downloads / name, output / name)
        (downloads / "SHA256SUMS").write_text(checksums(downloads, binaries))
        (downloads / "VERSION").write_text(info["version"] + "\n")
        info["binaries"] = {name: checksum(downloads / name) for name in binaries}
        (output / "release.json").write_text(json.dumps(info, indent=2, sort_keys=True) + "\n")
        shutil.copyfile(output / "release.json", downloads / "release.json")
        shutil.copyfile(stage / "install.sh", output / "install.sh")
        shutil.copyfile(stage / "internal/relay/manager.sh", output / "manager.sh")
        with gzip.GzipFile(str(output / "cude-bundle.tar.gz"), "wb", mtime=0, compresslevel=6) as stream:
            with tarfile.open(mode="w|", fileobj=stream) as bundle:
                bundle.add(stage, arcname="cude", filter=normalize)
        (output / "SHA256SUMS").write_text(checksums(output, [p.name for p in output.iterdir()]))
    print("PASS packaged", tag, info["commit"], *TARGETS)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag")
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    package(args.tag, args.output.resolve())
