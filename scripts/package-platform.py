"""Create a deterministic paired archive on a matching release runner."""

import argparse
import hashlib
import json
import pathlib
import platform
import re
import subprocess
import sys
import tempfile
import zipfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
TARGETS = {
    "linux-amd64": ("Linux", "x86_64"),
    "linux-arm64": ("Linux", "aarch64"),
    "darwin-amd64": ("Darwin", "x86_64"),
    "darwin-arm64": ("Darwin", "arm64"),
    "windows-amd64": ("Windows", "AMD64"),
}


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    parser.add_argument("--target", choices=TARGETS, required=True)
    parser.add_argument("--bin-dir", type=pathlib.Path, required=True)
    parser.add_argument("--out-dir", type=pathlib.Path, required=True)
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?", args.version):
        raise SystemExit("version must be semantic (for example 0.1.0-rc.1)")
    expected_os, expected_arch = TARGETS[args.target]
    if platform.system() != expected_os or platform.machine().lower() != expected_arch.lower():
        raise SystemExit(f"{args.target} archive must be tested on a matching runner")
    suffix = ".exe" if expected_os == "Windows" else ""
    cli = args.bin_dir / f"breakguard{suffix}"
    engine = args.bin_dir / f"breakguard-engine{suffix}"
    cli_version = subprocess.check_output([cli, "version"], text=True).strip()
    engine_version = subprocess.check_output([engine, "--version"], text=True).strip()
    if cli_version != f"breakguard {args.version} (protocol 1.1)" or "(protocol 1.1)" not in engine_version:
        raise SystemExit("paired executable versions or protocol do not match")
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    manifest = {
        "version": args.version,
        "git_commit": revision,
        "platform": args.target,
        "protocol": "1.1",
        "engine_version": engine_version,
    }
    folder = f"breakguard-{args.version}-{args.target}"
    args.out_dir.mkdir(parents=True, exist_ok=True)
    archive = args.out_dir / f"{folder}.zip"
    with tempfile.TemporaryDirectory() as temp:
        notice_path = pathlib.Path(temp) / "THIRD_PARTY_NOTICES.txt"
        subprocess.check_call([sys.executable, ROOT / "scripts/license-audit.py", "--output", notice_path])
        notice_bytes = notice_path.read_bytes()
    entries = {
        f"{folder}/LICENSE": (ROOT / "LICENSE").read_bytes(),
        f"{folder}/README.md": (ROOT / "README.md").read_bytes(),
        f"{folder}/THIRD_PARTY_NOTICES.txt": notice_bytes,
        f"{folder}/manifest.json": (json.dumps(manifest, sort_keys=True, indent=2) + "\n").encode(),
        f"{folder}/{cli.name}": cli.read_bytes(),
        f"{folder}/{engine.name}": engine.read_bytes(),
    }
    with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as output:
        for name, data in sorted(entries.items()):
            info = zipfile.ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
            info.create_system = 3
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = (0o100755 if name.endswith(("breakguard", "breakguard-engine", ".exe")) else 0o100644) << 16
            output.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
    (args.out_dir / f"{archive.name}.sha256").write_text(f"{digest}  {archive.name}\n")
    print(f"{archive}: {digest}")


if __name__ == "__main__":
    main()
