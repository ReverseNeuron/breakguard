"""Create deterministic local release inventory and build evidence."""

import argparse
import datetime
import hashlib
import json
import pathlib
import re
import subprocess
import tarfile
import tomllib
import zipfile

ROOT = pathlib.Path(__file__).resolve().parents[1]


def command(*args: str) -> str:
    return subprocess.check_output(args, cwd=ROOT, text=True).strip()


def digest(path: pathlib.Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def archive_manifest(path: pathlib.Path) -> dict:
    if path.name.endswith(".zip"):
        with zipfile.ZipFile(path) as archive:
            matches = [name for name in archive.namelist() if name.endswith("/manifest.json")]
            if len(matches) != 1:
                raise SystemExit(f"missing or ambiguous manifest: {path.name}")
            return json.loads(archive.read(matches[0]))
    with tarfile.open(path, "r:gz") as archive:
        matches = [member for member in archive.getmembers() if member.name.endswith("/manifest.json")]
        if len(matches) != 1 or not matches[0].isfile():
            raise SystemExit(f"missing or ambiguous manifest: {path.name}")
        source = archive.extractfile(matches[0])
        if source is None:
            raise SystemExit(f"unreadable manifest: {path.name}")
        return json.load(source)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    parser.add_argument("--dist", type=pathlib.Path, default=ROOT / "dist")
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?", args.version):
        raise SystemExit("version must be semantic")
    revision = command("git", "rev-parse", "HEAD")
    if command("git", "status", "--porcelain", "--untracked-files=normal"):
        raise SystemExit("release evidence requires a clean source commit")
    archives = sorted(args.dist.glob(f"breakguard-{args.version}-*.zip"))
    archives += sorted(args.dist.glob(f"breakguard-{args.version}-*.tar.gz"))
    if not archives:
        raise SystemExit("no candidate archives found")
    artifacts = []
    for archive in archives:
        checksum = archive.with_name(archive.name + ".sha256")
        if not checksum.is_file():
            raise SystemExit(f"missing checksum: {archive.name}")
        fields = checksum.read_text().strip().split(maxsplit=1)
        if len(fields) != 2 or fields[0] != digest(archive) or pathlib.Path(fields[1]).name != archive.name:
            raise SystemExit(f"missing or mismatched checksum: {archive.name}")
        manifest = archive_manifest(archive)
        if (manifest.get("version"), manifest.get("git_commit"), manifest.get("protocol")) != (args.version, revision, "1.1"):
            raise SystemExit(f"archive version, source commit, or protocol mismatch: {archive.name}")
        artifacts.append({"name": archive.name, "sha256": digest(archive)})

    go_modules = []
    for line in command("go", "list", "-m", "all").splitlines()[1:]:
        name, version, *_ = line.split()
        go_modules.append((name, version))
    lock = tomllib.loads((ROOT / "Cargo.lock").read_text())
    rust_crates = sorted(
        (item["name"], item["version"])
        for item in lock["package"]
        if item["name"] != "breakguard-engine"
    )
    packages = []
    for kind, dependencies in (("go", go_modules), ("cargo", rust_crates)):
        for index, (name, version) in enumerate(dependencies):
            packages.append({
                "SPDXID": f"SPDXRef-{kind}-{index}",
                "name": name,
                "versionInfo": version,
                "downloadLocation": "NOASSERTION",
                "filesAnalyzed": False,
                "licenseConcluded": "NOASSERTION",
                "licenseDeclared": "NOASSERTION",
                "copyrightText": "NOASSERTION",
            })
    root = {
        "SPDXID": "SPDXRef-BreakGuard",
        "name": "BreakGuard",
        "versionInfo": args.version,
        "downloadLocation": "NOASSERTION",
        "filesAnalyzed": False,
        "licenseConcluded": "Apache-2.0",
        "licenseDeclared": "Apache-2.0",
        "copyrightText": "NOASSERTION",
    }
    created = datetime.datetime.fromtimestamp(
        int(command("git", "show", "-s", "--format=%ct", "HEAD")),
        tz=datetime.timezone.utc,
    ).strftime("%Y-%m-%dT%H:%M:%SZ")
    sbom = {
        "spdxVersion": "SPDX-2.3",
        "dataLicense": "CC0-1.0",
        "SPDXID": "SPDXRef-DOCUMENT",
        "name": f"BreakGuard-{args.version}-source-dependencies",
        "documentNamespace": f"https://breakguard.dev/spdx/{args.version}/{revision}",
        "creationInfo": {"created": created, "creators": ["Tool: BreakGuard-local-release-evidence"]},
        "packages": [root, *packages],
        "relationships": [
            {"spdxElementId": "SPDXRef-DOCUMENT", "relatedSpdxElement": root["SPDXID"], "relationshipType": "DESCRIBES"},
            *[
                {"spdxElementId": root["SPDXID"], "relatedSpdxElement": item["SPDXID"], "relationshipType": "DEPENDS_ON"}
                for item in packages
            ],
        ],
    }
    evidence = {
        "version": args.version,
        "git_commit": revision,
        "protocol": "1.1",
        "go_toolchain": command("go", "version"),
        "rust_toolchain": command("rustc", "--version"),
        "artifacts": artifacts,
        "sbom": "sbom.spdx.json",
        "status": "local-dry-run",
    }
    args.dist.mkdir(parents=True, exist_ok=True)
    (args.dist / "sbom.spdx.json").write_text(json.dumps(sbom, indent=2, sort_keys=True) + "\n")
    evidence["sbom_sha256"] = digest(args.dist / "sbom.spdx.json")
    (args.dist / "release-evidence.json").write_text(json.dumps(evidence, indent=2, sort_keys=True) + "\n")
    print(args.dist / "release-evidence.json")


if __name__ == "__main__":
    main()
