"""Real Docker report precedence, redaction, and JSON stdout checks."""
import json
import pathlib
import subprocess
import tempfile

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[1]


def run(args, expected=0):
    result = subprocess.run(args, cwd=ROOT, text=True, capture_output=True, timeout=120)
    if result.returncode != expected:
        raise AssertionError(f"expected {expected}, got {result.returncode}: {result.stdout} {result.stderr}")
    return result


def absolute_config(name):
    fixture = ROOT / "fixtures"
    source = (fixture / name).read_text()
    return source.replace("wheelhouse/", str(fixture / "wheelhouse") + "/").replace(
        "wheelhouse: wheelhouse", "wheelhouse: " + str(fixture / "wheelhouse")
    ).replace("lock: requirements.lock", "lock: " + str(fixture / "requirements.lock")
    ).replace("local_path: project", "local_path: " + str(fixture / "project"))


def main():
    run(["cargo", "build", "--workspace"])
    run(["docker", "build", "-t", "breakguard-runner:dev", "runner"])
    with tempfile.TemporaryDirectory() as temp:
        directory = pathlib.Path(temp)
        binary = directory / "breakguard"
        engine = ROOT / "target/debug/breakguard-engine"
        run(["go", "build", "-o", str(binary), "./cmd/breakguard"])

        mixed = directory / "mixed.yaml"
        mixed.write_text(absolute_config("multi.yaml"))
        text = mixed.read_text().replace('command: [python, -c, "print(\'passed\')"]',
                                         'command: [python, -c, "print(\'passed\')"]\n    junit_path: absent.xml')
        assert "junit_path: absent.xml" in text
        mixed.write_text(text)
        output = directory / "mixed.json"
        run([str(binary), "compare", "--config", str(mixed), "--engine", str(engine), "--json", str(output)], 1)
        report = json.loads(output.read_text())
        jsonschema.Draft202012Validator(json.loads((ROOT / "schemas/report-batch-v1.json").read_text())).validate(report)
        assert report["status"] == "partial" and report["exit_code"] == 1
        assert [p["analysis"]["classification"] for p in report["projects"]] == ["regression", "inconclusive"]
        assert "missing" in report["projects"][1]["analysis"]["coverage"]["note"]

        secret = "SECRET_CANARY_6124"
        clean = directory / "secret.yaml"
        clean.write_text(absolute_config("clean.yaml").replace(
            "command: [python, -m, unittest, discover, -s, tests]",
            f'command: [python, -c, "print(\'token={secret}\')"]'
        ))
        result = run([str(binary), "compare", "--config", str(clean), "--engine", str(engine), "--json", "-"], 0)
        single = json.loads(result.stdout)
        jsonschema.Draft202012Validator(json.loads((ROOT / "schemas/report-v1.json").read_text())).validate(single)
        assert secret not in result.stdout and secret not in result.stderr
        assert single["analysis"]["classification"] == "no_regression_detected"
        assert not run(["docker", "ps", "-a", "--filter", "label=org.breakguard.run", "--format", "{{.ID}}"], 0).stdout.strip()
    print("report precedence, redaction, and JSON stdout passed")


if __name__ == "__main__":
    main()
