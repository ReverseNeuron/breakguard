"""Real Docker confirmation run retains attempts and marks instability."""
import json
import pathlib
import subprocess
import tempfile

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[1]
SCHEMA = json.loads((ROOT / "schemas/report-batch-v1.json").read_text())


def run(args, expected=0):
    result = subprocess.run(args, cwd=ROOT, text=True, capture_output=True, timeout=120)
    if result.returncode != expected:
        raise AssertionError(f"expected {expected}, got {result.returncode}: {result.stdout} {result.stderr}")
    return result


def main():
    run(["cargo", "build", "--workspace"])
    run(["docker", "build", "-t", "breakguard-runner:dev", "runner"])
    with tempfile.TemporaryDirectory() as temp:
        binary = pathlib.Path(temp) / "breakguard"
        run(["go", "build", "-o", str(binary), "./cmd/breakguard"])
        output = pathlib.Path(temp) / "report.json"
        run([str(binary), "compare", "--config", "fixtures/flaky.yaml", "--engine", str(ROOT / "target/debug/breakguard-engine"), "--json", str(output)], 4)
        report = json.loads(output.read_text())
        jsonschema.Draft202012Validator(SCHEMA).validate(report)
        project = report["projects"][0]
        assert project["analysis"]["classification"] == "inconclusive"
        assert project["analysis"]["findings"][0]["rule_id"] == "BG-UNSTABLE"
        assert len(project["attempts"]) == 2
        assert [attempt["candidate"]["phases"][2]["status"] for attempt in project["attempts"]] == ["passed", "failed"]
        clean = pathlib.Path(temp) / "clean-confirm.json"
        run([str(binary), "compare", "--config", "fixtures/clean.yaml", "--engine", str(ROOT / "target/debug/breakguard-engine"),
             "--confirm-runs", "2", "--json", str(clean)], 0)
        clean_report = json.loads(clean.read_text())
        jsonschema.Draft202012Validator(SCHEMA).validate(clean_report)
        assert clean_report["status"] == "complete" and len(clean_report["projects"][0]["attempts"]) == 2
        assert not run(["docker", "ps", "-a", "--filter", "label=org.breakguard.run", "--format", "{{.ID}}"], 0).stdout.strip()
    print("paired confirmation instability and cleanup passed")


if __name__ == "__main__":
    main()
