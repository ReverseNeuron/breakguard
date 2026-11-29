"""Real Docker to Rust structured evidence and incomplete-coverage checks."""
import json
import pathlib
import subprocess
import tempfile

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[1]
SCHEMA = json.loads((ROOT / "schemas/report-v1.json").read_text())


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
        fixture = ROOT / "fixtures"
        source = (fixture / "junit.yaml").read_text()
        source = source.replace("wheelhouse/", str(fixture / "wheelhouse") + "/")
        source = source.replace("wheelhouse: wheelhouse", "wheelhouse: " + str(fixture / "wheelhouse"))
        source = source.replace("lock: requirements.lock", "lock: " + str(fixture / "requirements.lock"))
        source = source.replace("local_path: project", "local_path: " + str(fixture / "project"))
        for name, config_text, expected_complete in [
            ("cases", source, True),
            ("missing", source.replace("junit_path: results.xml", "junit_path: absent.xml"), False),
        ]:
            config = pathlib.Path(temp) / (name + ".yaml")
            output = pathlib.Path(temp) / (name + ".json")
            config.write_text(config_text)
            run([str(binary), "compare", "--config", str(config), "--engine", str(ROOT / "target/debug/breakguard-engine"), "--json", str(output)], 1)
            report = json.loads(output.read_text())
            jsonschema.Draft202012Validator(SCHEMA).validate(report)
            assert report["analysis"]["complete"] is expected_complete, report["analysis"]
            if expected_complete:
                assert report["analysis"]["findings"][0]["rule_id"] == "BG-CASE-REGRESSION"
                assert report["analysis"]["coverage"]["test_count"] == 2
                assert report["candidate"]["junit"]["failed"] == 1
            else:
                assert report["candidate"]["junit"]["status"] == "missing"
        assert not run(["docker", "ps", "-a", "--filter", "label=org.breakguard.run", "--format", "{{.ID}}"], 0).stdout.strip()
    print("real JUnit case and missing-evidence Docker checks passed")


if __name__ == "__main__":
    main()
