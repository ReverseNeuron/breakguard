"""Real Docker deadline and SIGINT preservation checks for multi-project runs."""
import json
import pathlib
import signal
import subprocess
import sys
import tempfile
import time

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[1]
SCHEMA = json.loads((ROOT / "schemas/report-batch-v1.json").read_text())


def docker_workers(all_containers=False):
    args = ["docker", "ps"]
    if all_containers:
        args.append("-a")
    result = subprocess.run(args + ["--filter", "label=org.breakguard.run", "--format", "{{.ID}}"],
                            text=True, capture_output=True, check=True)
    return set(result.stdout.splitlines())


def case(binary, engine, directory, name, overall, interruption):
    config = directory / (name + ".yaml")
    fixture = ROOT / "fixtures"
    source = (fixture / "multi.yaml").read_text()
    source = source.replace("wheelhouse/", str(fixture / "wheelhouse") + "/")
    source = source.replace("wheelhouse: wheelhouse", "wheelhouse: " + str(fixture / "wheelhouse"))
    source = source.replace("lock: requirements.lock", "lock: " + str(fixture / "requirements.lock"))
    source = source.replace("local_path: project", "local_path: " + str(fixture / "project"))
    source = source.replace("command: [python, -m, unittest, discover, -s, tests]", "command: [python, -c, \"print('first passed')\"]")
    source = source.replace("print('passed')", "import time; time.sleep(120)")
    source = source.replace("timeout_seconds: 60", "timeout_seconds: 120")
    source += f"\noverall_timeout_seconds: {overall}\n"
    config.write_text(source)
    output = directory / (name + ".json")
    process = subprocess.Popen([str(binary), "compare", "--config", str(config), "--engine", str(engine), "--json", str(output)],
                               cwd=ROOT, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if interruption is not None:
        first_workers = set()
        deadline = time.monotonic() + 240
        while time.monotonic() < deadline:
            active = docker_workers()
            if not first_workers and len(active) == 2:
                first_workers = active
            if first_workers and len(active) == 2 and active.isdisjoint(first_workers):
                process.send_signal(interruption)
                break
            if process.poll() is not None:
                raise AssertionError("process finished before interrupt")
            time.sleep(0.1)
        else:
            process.kill()
            raise AssertionError("second project workers did not start")
    stdout, stderr = process.communicate(timeout=overall + 60)
    expected = 130 if interruption is not None else 4
    if process.returncode != expected:
        raise AssertionError(f"{name}: expected {expected}, got {process.returncode}\n{stdout}\n{stderr}")
    report = json.loads(output.read_text())
    jsonschema.Draft202012Validator(SCHEMA).validate(report)
    assert report["exit_code"] == expected
    assert report["status"] == ("cancelled" if interruption is not None else "partial")
    assert report["projects"][0]["status"] == "completed", [p["status"] for p in report["projects"]]
    assert report["projects"][1]["status"] in ("timed_out", "cancelled"), [p["status"] for p in report["projects"]]
    assert report["projects"][0]["analysis"]["classification"] == "no_regression_detected"
    assert not docker_workers(all_containers=True), "worker containers leaked"


def single_deadline(binary, engine, directory):
    fixture = ROOT / "fixtures"
    config = directory / "single-deadline.yaml"
    source = (fixture / "regression.yaml").read_text()
    source = source.replace("wheelhouse/", str(fixture / "wheelhouse") + "/")
    source = source.replace("wheelhouse: wheelhouse", "wheelhouse: " + str(fixture / "wheelhouse"))
    source = source.replace("lock: requirements.lock", "lock: " + str(fixture / "requirements.lock"))
    source = source.replace("local_path: project", "local_path: " + str(fixture / "project"))
    source = source.replace("command: [python, -m, unittest, discover, -s, tests]", "command: [python, -c, \"import time; time.sleep(120)\"]")
    config.write_text(source + "\noverall_timeout_seconds: 15\n")
    output = directory / "single-deadline.json"
    process = subprocess.run([str(binary), "compare", "--config", str(config), "--engine", str(engine), "--json", str(output)],
                             cwd=ROOT, text=True, capture_output=True, timeout=90)
    assert process.returncode == 4, (process.stdout, process.stderr)
    report = json.loads(output.read_text())
    jsonschema.Draft202012Validator(SCHEMA).validate(report)
    assert report["status"] == "partial" and report["exit_code"] == 4
    assert report["projects"][0]["status"] == "timed_out", report
    assert not docker_workers(all_containers=True), "single-project worker leaked"


def main():
    subprocess.run([sys.executable, "fixtures/build.py"], cwd=ROOT, check=True, stdout=subprocess.DEVNULL)
    subprocess.run(["cargo", "build", "--workspace"], cwd=ROOT, check=True, stdout=subprocess.DEVNULL)
    subprocess.run(["docker", "build", "-t", "breakguard-runner:dev", "runner"], cwd=ROOT, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    with tempfile.TemporaryDirectory() as temporary:
        directory = pathlib.Path(temporary)
        binary = directory / "breakguard"
        subprocess.run(["go", "build", "-o", str(binary), "./cmd/breakguard"], cwd=ROOT, check=True)
        engine = ROOT / "target/debug/breakguard-engine"
        case(binary, engine, directory, "deadline", 90, None)
        case(binary, engine, directory, "interrupt", 120, signal.SIGINT)
        case(binary, engine, directory, "terminate", 120, signal.SIGTERM)
        single_deadline(binary, engine, directory)
        print("multi-project deadline, SIGINT, and SIGTERM preservation passed")


if __name__ == "__main__":
    main()
