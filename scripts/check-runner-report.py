"""Block HIGH and CRITICAL findings in the final runner image."""

import argparse
import json
import subprocess

# pip 26.3 lists an upstream build dependency in its bundled CycloneDX file.
REPORTED_COMPONENT = ("CVE-2025-47273", "setuptools", "70.3.0")
RUNTIME_CHECK = """
import importlib.metadata
import json
import pathlib
import pip

assert pip.__version__ == "26.3"
vendor = pathlib.Path(pip.__file__).parent / "_vendor"
assert not (vendor / "setuptools").exists()
assert not (vendor / "setuptools.py").exists()
packages = {d.version for d in importlib.metadata.distributions()
            if d.metadata["Name"].lower() == "setuptools"}
assert packages == {"84.2.1"}, packages
bom = json.loads((vendor / "bom.cdx.json").read_text())
assert any(c.get("name") == "setuptools" and c.get("version") == "70.3.0" for c in bom["components"])
"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("report", type=argparse.FileType())
    parser.add_argument("--image", required=True)
    args = parser.parse_args()
    report = json.load(args.report)
    actual_id = subprocess.check_output(
        ["docker", "image", "inspect", "--format", "{{.Id}}", args.image], text=True
    ).strip()
    if report["Metadata"]["ImageID"] != actual_id:
        raise SystemExit("The report does not match the image under review")
    checked_inventory = False
    findings = []
    classes = {result.get("Class") for result in report["Results"]}
    if not {"os-pkgs", "lang-pkgs"} <= classes:
        raise SystemExit("Trivy did not scan both OS and language packages")
    for result in report["Results"]:
        sbom_components = {
            pkg.get("ID")
            for pkg in result.get("Packages", [])
            if pkg.get("AnalyzedBy") == "sbom" and not pkg.get("FilePath")
        }
        for item in result.get("Vulnerabilities", []):
            if item["Severity"] not in {"HIGH", "CRITICAL"}:
                continue
            identity = (item["VulnerabilityID"], item["PkgName"], item["InstalledVersion"])
            if (
                result.get("Class") == "lang-pkgs"
                and identity == REPORTED_COMPONENT
                and item.get("PkgID") in sbom_components
                and not item.get("PkgPath")
            ):
                if not checked_inventory:
                    subprocess.run(
                        ["docker", "run", "--rm", "--network", "none", "--read-only",
                         "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
                         "--entrypoint", "python", actual_id, "-I", "-c", RUNTIME_CHECK],
                        check=True,
                    )
                    checked_inventory = True
                print("Verified pip SBOM build dependency setuptools 70.3.0 is absent from the runtime.")
                continue
            findings.append(" ".join(identity))
    if findings:
        raise SystemExit("Release-blocking image findings:\n" + "\n".join(findings))
    print("Runner image passed the vulnerability gate.")


if __name__ == "__main__":
    main()
