"""Real Docker and CLI fail-closed isolation checks."""
import json
import os
import pathlib
import shutil
import subprocess
import tempfile

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[1]
BATCH_SCHEMA = json.loads((ROOT / "schemas/report-batch-v1.json").read_text())


def run(args, expected=0, env=None):
    result = subprocess.run(args, cwd=ROOT, env=env, text=True, capture_output=True, timeout=120)
    if result.returncode != expected:
        raise AssertionError(f"expected {expected}, got {result.returncode}: {result.stdout} {result.stderr}")
    return result


def source_config(name):
    fixture = ROOT / "fixtures"
    return (fixture / name).read_text().replace("wheelhouse/", str(fixture / "wheelhouse") + "/").replace(
        "wheelhouse: wheelhouse", "wheelhouse: " + str(fixture / "wheelhouse")
    ).replace("lock: requirements.lock", "lock: " + str(fixture / "requirements.lock")
    ).replace("local_path: project", "local_path: " + str(fixture / "project"))


def no_workers():
    assert not run(["docker", "ps", "-a", "--filter", "label=org.breakguard.run", "--format", "{{.ID}}"], 0).stdout.strip()


def main():
    run(["cargo", "build", "--workspace"])
    run(["docker", "build", "-t", "breakguard-runner:dev", "runner"])
    with tempfile.TemporaryDirectory() as temp:
        directory = pathlib.Path(temp)
        binary = directory / "breakguard"
        engine = ROOT / "target/debug/breakguard-engine"
        run(["go", "build", "-o", str(binary), "./cmd/breakguard"])

        privilege = directory / "privilege.yaml"
        privilege.write_text(source_config("clean.yaml").replace(
            "command: [python, -m, unittest, discover, -s, tests]", "command: [python, tests/privilege.py]"
        ))
        output = directory / "privilege.json"
        run([str(binary), "compare", "--config", str(privilege), "--engine", str(engine), "--json", str(output)], 4)
        privilege_report = json.loads(output.read_text())
        assert privilege_report["baseline"]["phases"][2]["status"] == "failed"
        assert "privilege escalation blocked" in output.read_text()
        assert output.stat().st_size < 30000
        no_workers()

        traversal_project = directory / "traversal-project"
        shutil.copytree(ROOT / "fixtures/project", traversal_project)
        (traversal_project / "escape").symlink_to("/etc/passwd")
        traversal = directory / "traversal.yaml"
        traversal.write_text(source_config("clean.yaml").replace(
            "local_path: " + str(ROOT / "fixtures/project"), "local_path: " + str(traversal_project)
        ))
        traversal_result = run([str(binary), "compare", "--config", str(traversal), "--engine", str(engine)], 2)
        assert "symlink" in traversal_result.stderr.lower()
        assert len(traversal_result.stderr) < 5000
        no_workers()

        flood = directory / "flood.yaml"
        flood.write_text(source_config("clean.yaml").replace(
            "command: [python, -m, unittest, discover, -s, tests]",
            'command: [python, -c, "print(\'x\' * 100000)"]'
        ).replace("output_bytes: 65536", "output_bytes: 4096"))
        flood_output = directory / "flood.json"
        run([str(binary), "compare", "--config", str(flood), "--engine", str(engine), "--json", str(flood_output)], 4)
        flood_report = json.loads(flood_output.read_text())
        assert flood_report["analysis"]["classification"] != "no_regression_detected"
        assert flood_report["baseline"]["phases"][2]["status"] == "limit"
        assert flood_report["candidate"]["phases"][2]["status"] == "limit"
        assert flood_output.stat().st_size < 30000
        no_workers()

        wrapper = directory / "docker"
        docker = shutil.which("docker")
        assert docker is not None
        wrapper.write_text('#!/bin/sh\nif [ "$1" = "run" ] && [ "$BG_DOCKER_FAULT" = "startup" ]; then echo "simulated worker startup failure" >&2; exit 125; fi\nif [ "$1" = "rm" ] && [ "$BG_DOCKER_FAULT" = "cleanup" ]; then echo "simulated worker cleanup failure" >&2; exit 1; fi\nexec "' + docker + '" "$@"\n')
        wrapper.chmod(0o700)
        multi = directory / "multi.yaml"
        multi.write_text(source_config("multi.yaml"))
        env = dict(os.environ, PATH=str(directory) + os.pathsep + os.environ["PATH"])
        for fault in ("startup", "cleanup"):
            report_path = directory / (fault + ".json")
            result = run([str(binary), "compare", "--config", str(multi), "--engine", str(engine), "--json", str(report_path)], 3,
                         env=dict(env, BG_DOCKER_FAULT=fault))
            report = json.loads(report_path.read_text())
            jsonschema.Draft202012Validator(BATCH_SCHEMA).validate(report)
            assert report["status"] == "failed" and report["exit_code"] == 3
            assert all(project["status"] == "failed" for project in report["projects"])
            assert all(fault in project["error"] and len(project["error"]) < 5000 for project in report["projects"])
            assert len(result.stderr) < 20000
            no_workers()
    print("privilege, traversal, flood, startup, and cleanup checks passed")


if __name__ == "__main__":
    main()
