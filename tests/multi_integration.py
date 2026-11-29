"""Real Docker acceptance for bounded multi-project execution."""
import json
import pathlib
import subprocess
import sys
import tempfile
import time

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[1]
SCHEMA = json.loads((ROOT / "schemas/report-batch-v1.json").read_text())


def run(argv, expected=0):
    result = subprocess.run(argv, cwd=ROOT, text=True, capture_output=True)
    if result.returncode != expected:
        raise AssertionError(f"{argv!r}: expected {expected}, got {result.returncode}\n{result.stdout}\n{result.stderr}")
    return result


def compare(binary, engine, config, output, expected):
    process = subprocess.Popen([str(binary), "compare", "--config", str(config),
                                "--engine", str(engine), "--json", str(output)],
                               cwd=ROOT, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    peak = 0
    while process.poll() is None:
        active = run(["docker", "ps", "--filter", "label=org.breakguard.run", "--format", "{{.ID}}"]).stdout.splitlines()
        peak = max(peak, len(active))
        if peak > 2:
            process.terminate()
            raise AssertionError(f"worker cap exceeded: {peak}")
        time.sleep(0.05)
    stdout, stderr = process.communicate()
    if process.returncode != expected:
        raise AssertionError(f"expected exit {expected}, got {process.returncode}\n{stdout}\n{stderr}")
    doc = json.loads(output.read_text())
    jsonschema.Draft202012Validator(SCHEMA).validate(doc)
    assert [p["project"] for p in doc["projects"]] == ["regression-project", "clean-project"]
    assert doc["projects"][0]["identity"]["command_sha256"] != doc["projects"][1]["identity"]["command_sha256"]
    for project in doc["projects"]:
        assert project["status"] == "completed"
        assert project["baseline"]["context"]["command_sha256"] == project["identity"]["command_sha256"]
        assert project["candidate"]["context"]["command_sha256"] == project["identity"]["command_sha256"]
    assert peak == 2, f"expected two overlapping workers, observed {peak}"
    assert not run(["docker", "ps", "-a", "--filter", "label=org.breakguard.run", "--format", "{{.ID}}"]).stdout.strip()
    return doc


def main():
    run([sys.executable, "fixtures/build.py"])
    run(["cargo", "build", "--workspace"])
    run(["docker", "build", "-t", "breakguard-runner:dev", "runner"])
    with tempfile.TemporaryDirectory() as temporary:
        binary = pathlib.Path(temporary) / "breakguard"
        run(["go", "build", "-o", str(binary), "./cmd/breakguard"])
        engine = ROOT / "target/debug/breakguard-engine"
        normal = compare(binary, engine, ROOT / "fixtures/multi.yaml", pathlib.Path(temporary) / "multi.json", 1)
        assert [p["analysis"]["classification"] for p in normal["projects"]] == ["regression", "no_regression_detected"]
        source = (ROOT / "fixtures/multi.yaml").read_text()
        mixed_config = pathlib.Path(temporary) / "mixed.yaml"
        fixtures = ROOT / "fixtures"
        source = source.replace("wheelhouse/", str(fixtures / "wheelhouse") + "/")
        source = source.replace("wheelhouse: wheelhouse", "wheelhouse: " + str(fixtures / "wheelhouse"))
        source = source.replace("lock: requirements.lock", "lock: " + str(fixtures / "requirements.lock"))
        source = source.replace("local_path: project", "local_path: " + str(fixtures / "project"))
        mixed_config.write_text(source.replace("print('passed')", "import sys; sys.exit(7)"))
        mixed = compare(binary, engine, mixed_config, pathlib.Path(temporary) / "mixed.json", 1)
        assert [p["analysis"]["classification"] for p in mixed["projects"]] == ["regression", "inconclusive"]
        print("multi-project Docker fixtures passed")


if __name__ == "__main__":
    main()
