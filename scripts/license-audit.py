"""Audit known dependency licenses and assemble distribution notices."""

import argparse
import json
import pathlib
import re
import subprocess

ROOT = pathlib.Path(__file__).resolve().parents[1]
ALLOWED = {"Apache-2.0", "MIT", "Unlicense", "Unicode-3.0", "BSD-3-Clause"}
GO_LICENSES = {
    "gopkg.in/check.v1": "BSD-3-Clause",
    "gopkg.in/yaml.v3": "MIT AND Apache-2.0",
}


def run(*args: str) -> str:
    return subprocess.check_output(args, cwd=ROOT, text=True).strip()


def license_files(directory: pathlib.Path) -> list[pathlib.Path]:
    return sorted(path for path in directory.glob("LICENSE*") if path.is_file())


def check_expression(expression: str) -> None:
    identifiers = set(re.findall(r"[A-Za-z][A-Za-z0-9.-]*", expression)) - {"AND", "OR"}
    if not identifiers or not identifiers <= ALLOWED:
        raise SystemExit(f"unreviewed dependency license: {expression}")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=pathlib.Path, required=True)
    args = parser.parse_args()
    root_license = (ROOT / "LICENSE").read_text()
    if not root_license.lstrip().startswith("Apache License\n") or "END OF TERMS AND CONDITIONS" not in root_license:
        raise SystemExit("project Apache-2.0 LICENSE is missing or incomplete")
    cargo = json.loads(run("cargo", "metadata", "--locked", "--format-version", "1"))
    entries = []
    for package in cargo["packages"]:
        if package["name"] == "breakguard-engine":
            continue
        expression = package.get("license") or ""
        check_expression(expression.replace("/", " OR "))
        paths = license_files(pathlib.Path(package["manifest_path"]).parent)
        if not paths:
            raise SystemExit(f"license text missing for Rust crate {package['name']}")
        entries.append(("Rust crate", package["name"], package["version"], expression, paths))
    go_lines = run("go", "mod", "download", "-json", "all")
    decoder = json.JSONDecoder()
    while go_lines:
        module, length = decoder.raw_decode(go_lines)
        go_lines = go_lines[length:].lstrip()
        if module.get("Error") or not module.get("Dir"):
            raise SystemExit(f"could not load Go module license: {module['Path']}")
        expression = GO_LICENSES.get(module["Path"])
        if expression is None:
            raise SystemExit(f"unreviewed Go module: {module['Path']}")
        check_expression(expression)
        paths = license_files(pathlib.Path(module["Dir"]))
        if not paths:
            raise SystemExit(f"license text missing for Go module {module['Path']}")
        entries.append(("Go module", module["Path"], module["Version"], expression, paths))
    lines = [
        "BreakGuard third-party license notices",
        "Source dependency license texts included for review and redistribution.",
        "",
    ]
    for kind, name, version, expression, paths in sorted(entries):
        lines.extend([f"{kind}: {name} {version}", f"Declared license: {expression}"])
        for path in paths:
            lines.extend([f"--- {path.name} ---", path.read_text(errors="replace").rstrip(), ""])
        lines.append("")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text("\n".join(lines))
    print(f"Audited {len(entries)} dependencies; wrote {args.output}")


if __name__ == "__main__":
    main()
