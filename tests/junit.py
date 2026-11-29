"""Bounded JUnit parser tests without Docker or project execution."""
import importlib.util
import os
import pathlib
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
os.environ["BG_OUTPUT_BYTES"] = "65536"
os.environ["BG_TIMEOUT_SECONDS"] = "60"
os.environ["BG_JUNIT_PATH"] = "results.xml"
spec = importlib.util.spec_from_file_location("breakguard_runner", ROOT / "runner/run.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


def check(content, expected, phase_status="passed"):
    with tempfile.TemporaryDirectory() as temp:
        project = pathlib.Path(temp)
        if content is not None:
            (project / "results.xml").write_bytes(content)
        result = runner.junit_evidence(project, {"status": phase_status})
        assert result["status"] == expected, result
        return result


def main():
    good = b'<testsuite name="s"><testcase classname="c" name="a"/><testcase classname="c" name="b"><skipped/></testcase></testsuite>'
    result = check(good, "valid")
    assert (result["collected"], result["passed"], result["failed"], result["skipped"]) == (2, 1, 0, 1)
    check(None, "missing")
    check(b"<testsuite>", "invalid")
    check(b'<!DOCTYPE testsuite [<!ENTITY x "boom">]><testsuite>&x;</testsuite>', "invalid")
    check(b"x" * (runner.MAX_JUNIT_BYTES + 1), "oversized")
    check(b'<testsuite name="s"><testcase name="x"/><testcase name="x"/></testsuite>', "duplicate")
    check(b'<testsuite name="s"/>', "zero_tests")
    check(good, "contradictory", "failed")
    with tempfile.TemporaryDirectory() as temp:
        project = pathlib.Path(temp)
        (project / "results.xml").symlink_to("/etc/passwd")
        assert runner.junit_evidence(project, {"status": "passed"})["status"] == "invalid"
    print("bounded JUnit parser fixtures passed")


if __name__ == "__main__":
    main()
