"""Match the exact executable, installer and tests already run on Apple Silicon.

Only this preview has a recorded local run. Any change requires a fresh native
job on the hosted Mac. Source attribution remains a separate release check.
"""
from pathlib import Path
import hashlib
import json
import sys

assets = Path(sys.argv[1])
root = Path(__file__).resolve().parents[1]
# Native macOS 15.7.7 (arm64), PR 33, GitHub Actions run 50337880116.
tested = {
    assets / "cude-darwin-arm64": "e4e3b23eea4da1fd4f1819c0791176852665e88411cf777475eef80c299cf52a",
    assets / "install.sh": "3ff334297f4f0277d06545eb2c716d0dbb223b75d9287946bc207c17e0c83ab6",
    assets / "manager.sh": "c00dc14ec738ef05b28fee5531a071d501b035ca1d6eb24f48774b3227a603b2",
    root / "scripts/test-cli.py": "1769e0b8d44b5bfb02834b7dcde8e60ce0c6ebae47178e9dfe75ee8542ad08f6",
    root / "scripts/test-release.py": "b988a31981c6edf2f266c7af12f4bdff7f9b00232e29cc1891bfff2bfbdad61f",
}
if json.loads((assets / "release.json").read_text())["version"] != "0.27.0-preview.8":
    raise SystemExit("New version requires a native test")
for path, digest in tested.items():
    if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
        raise SystemExit(f"Changed {path.name} requires a native test")
print("Matched the executable, management scripts and tests exercised on macOS 15.7.7 arm64")
