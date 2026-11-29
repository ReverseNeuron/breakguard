"""Real Go -> Docker -> Rust regression fixture. Requires local Docker access."""
import json
import hashlib
import pathlib
import subprocess
import sys
import tempfile

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[1]
SCHEMA = json.loads((ROOT / "schemas/report-v1.json").read_text())


def run(argv, expected=0):
    process = subprocess.run(argv, cwd=ROOT, text=True, capture_output=True)
    if process.returncode != expected:
        raise AssertionError(f"{argv!r}: expected {expected}, got {process.returncode}\nstdout: {process.stdout}\nstderr: {process.stderr}")
    return process


def absolute_fixture_config():
    fixtures = ROOT / "fixtures"
    return (fixtures / "regression.yaml").read_text().replace(
        "wheelhouse/", str(fixtures / "wheelhouse") + "/"
    ).replace("wheelhouse: wheelhouse", "wheelhouse: " + str(fixtures / "wheelhouse")
    ).replace("lock: requirements.lock", "lock: " + str(fixtures / "requirements.lock")
    ).replace("local_path: project", "local_path: " + str(fixtures / "project"))


def main():
    wheelhouse = ROOT / "fixtures/wheelhouse"
    before = {path.name: hashlib.sha256(path.read_bytes()).hexdigest() for path in wheelhouse.glob("*.whl")}
    run([sys.executable, "fixtures/build.py"])
    after = {path.name: hashlib.sha256(path.read_bytes()).hexdigest() for path in wheelhouse.glob("*.whl")}
    assert before == after, "fixture wheel build changed committed artifact hashes"
    run(["cargo", "build", "--workspace"])
    with tempfile.TemporaryDirectory() as temporary:
        binary = pathlib.Path(temporary) / "breakguard"
        run(["go", "build", "-o", str(binary), "./cmd/breakguard"])
        run(["docker", "build", "-t", "breakguard-runner:dev", "runner"])
        engine = ROOT / "target/debug/breakguard-engine"
        for config, expected, classification in [
            ("fixtures/regression.yaml", 1, "regression"),
            ("fixtures/clean.yaml", 0, "no_regression_detected"),
        ]:
            output = pathlib.Path(temporary) / (pathlib.Path(config).stem + ".json")
            run([str(binary), "compare", "--config", config, "--engine", str(engine), "--json", str(output)], expected)
            result = json.loads(output.read_text())
            jsonschema.Draft202012Validator(SCHEMA).validate(result)
            assert result["analysis"]["classification"] == classification
            assert result["identity"]["baseline_sha256"] == after["demo_lib-1.0.0-py3-none-any.whl"]
            assert result["identity"]["candidate_sha256"] == after[
                "demo_lib-2.0.0-py3-none-any.whl" if expected else "demo_lib-2.0.1-py3-none-any.whl"
            ]
            assert result["identity"]["runner_image"].startswith("sha256:")
            baseline_context = result["baseline"]["context"]
            candidate_context = result["candidate"]["context"]
            for key, identity_key in [
                ("project_sha256", "project_sha256"), ("lock_sha256", "lock_sha256"),
                ("wheelhouse_sha256", "wheelhouse_sha256"), ("command_sha256", "command_sha256"),
                ("runner_image", "runner_image"),
            ]:
                assert baseline_context[key] == candidate_context[key] == result["identity"][identity_key]
            assert baseline_context["python"] == candidate_context["python"] == "3.12"
            assert baseline_context["limits"] == candidate_context["limits"]
            assert baseline_context["container_name"] != candidate_context["container_name"]
            assert baseline_context["target_sha256"] == result["identity"]["baseline_sha256"]
            assert candidate_context["target_sha256"] == result["identity"]["candidate_sha256"]
            assert result["analysis"]["coverage"]["test_count"] is None
            assert result["baseline"]["phases"][2]["status"] == "passed"
            assert result["candidate"]["phases"][2]["status"] == ("failed" if expected else "passed")
            assert result["baseline"]["phases"][2]["exit_code"] == 0
            assert result["candidate"]["phases"][2]["exit_code"] == (1 if expected else 0)
            assert result["command"] == ["python", "-m", "unittest", "discover", "-s", "tests"]
        invalid = pathlib.Path(temporary) / "invalid.yaml"
        invalid.write_text("schema_version: 999\n")
        invalid_report = pathlib.Path(temporary) / "invalid.json"
        invalid_run = run([str(binary), "compare", "--config", str(invalid), "--engine", str(engine), "--json", str(invalid_report)], 2)
        assert "invalid plan:" in invalid_run.stderr and not invalid_report.exists()
        missing_image = pathlib.Path(temporary) / "missing-image.yaml"
        missing_image.write_text(absolute_fixture_config().replace(
            "runner_image: breakguard-runner:dev", "runner_image: breakguard-runner:missing-for-test"
        ))
        missing_report = pathlib.Path(temporary) / "missing-image.json"
        missing_run = run([str(binary), "compare", "--config", str(missing_image), "--engine", str(engine), "--json", str(missing_report)], 3)
        assert "Docker preflight:" in missing_run.stderr and not missing_report.exists()
        host_secret = pathlib.Path(temporary) / "host-secret-canary.txt"
        host_secret.write_text("not for the worker")
        secret_config = pathlib.Path(temporary) / "host-secret.yaml"
        secret_command = f"[python, -c, 'import pathlib; assert not pathlib.Path(\"{host_secret}\").exists()']"
        secret_config.write_text(absolute_fixture_config().replace(
            "command: [python, -m, unittest, discover, -s, tests]", "command: " + secret_command
        ))
        secret_report = pathlib.Path(temporary) / "host-secret.json"
        run([str(binary), "compare", "--config", str(secret_config), "--engine", str(engine), "--json", str(secret_report)], 0)
        secret_result = json.loads(secret_report.read_text())
        jsonschema.Draft202012Validator(SCHEMA).validate(secret_result)
        assert secret_result["baseline"]["phases"][2]["status"] == "passed"
        assert secret_result["candidate"]["phases"][2]["status"] == "passed"
        assert str(host_secret) not in secret_report.read_text(), "host path leaked into report"
        for name, command, timeout, output_limit, expected_status in [
            ("timeout", "[python, -c, 'import time; time.sleep(20)']", 8, 65536, "timeout"),
            ("output-limit", "[python, -c, 'print(" + '"x"' + " * 8192)']", 60, 4096, "limit"),
        ]:
            config = pathlib.Path(temporary) / (name + ".yaml")
            source = absolute_fixture_config().replace(
                "command: [python, -m, unittest, discover, -s, tests]", "command: " + command
            ).replace("timeout_seconds: 60", f"timeout_seconds: {timeout}").replace(
                "output_bytes: 65536", f"output_bytes: {output_limit}"
            )
            config.write_text(source)
            output = pathlib.Path(temporary) / (name + ".json")
            run([str(binary), "compare", "--config", str(config), "--engine", str(engine), "--json", str(output)], 4)
            result = json.loads(output.read_text())
            jsonschema.Draft202012Validator(SCHEMA).validate(result)
            assert result["analysis"]["classification"] == "inconclusive"
            assert result["baseline"]["phases"][2]["status"] == expected_status
            assert result["candidate"]["phases"][2]["status"] == expected_status
        leftover = run(["docker", "ps", "-a", "--filter", "label=org.breakguard.run", "--format", "{{.ID}}"])
        assert not leftover.stdout.strip(), "BreakGuard containers were not removed"
        print("container pipeline: regression, clean, invalid-input, missing-image, host-secret isolation, timeout, and output-limit cases passed")


if __name__ == "__main__":
    main()
