"""BreakGuard's offline worker. Runs only inside a restricted container."""
import json
import errno
import os
import pathlib
import resource
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import venv
import xml.etree.ElementTree as ET


SCRATCH = pathlib.Path("/scratch")
OUTPUT_LIMIT = int(os.environ["BG_OUTPUT_BYTES"])
TIMEOUT = int(os.environ["BG_TIMEOUT_SECONDS"])
JUNIT_PATH = os.environ.get("BG_JUNIT_PATH", "")
MAX_JUNIT_BYTES = 512 * 1024
MAX_JUNIT_CASES = 5000


def not_run(name):
    return {"name": name, "status": "not_run", "exit_code": None,
            "stdout": "", "stderr": "", "duration_ms": 0}


def limited_child():
    resource.setrlimit(resource.RLIMIT_FSIZE, (OUTPUT_LIMIT, OUTPUT_LIMIT))


def phase(name, argv, cwd, env):
    started = time.monotonic()
    with tempfile.TemporaryFile(dir=SCRATCH) as out, tempfile.TemporaryFile(dir=SCRATCH) as err:
        try:
            proc = subprocess.run(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                                  stdout=out, stderr=err, timeout=TIMEOUT,
                                  check=False, preexec_fn=limited_child)
            code = proc.returncode
            status = "passed" if code == 0 else "failed"
            if code in (-signal.SIGKILL, -signal.SIGXCPU, -signal.SIGXFSZ):
                status = "limit"
        except subprocess.TimeoutExpired:
            code = None
            status = "timeout"
        except OSError as exc:
            code = 127
            status = "limit" if exc.errno in (errno.EAGAIN, errno.ENOSPC, errno.EFBIG, errno.ENOMEM) else "failed"
            err.write(f"failed to start command: {exc}\n".encode())
        out_size = out.seek(0, os.SEEK_END)
        err_size = err.seek(0, os.SEEK_END)
        if out_size >= OUTPUT_LIMIT or err_size >= OUTPUT_LIMIT:
            status = "limit"
        out.seek(0)
        err.seek(0)
        stdout = out.read(OUTPUT_LIMIT).decode("utf-8", "replace")
        stderr = err.read(OUTPUT_LIMIT).decode("utf-8", "replace")
    return {"name": name, "status": status, "exit_code": code,
            "stdout": stdout, "stderr": stderr,
            "duration_ms": int((time.monotonic() - started) * 1000)}


def junit_evidence(project, test_result):
    if not JUNIT_PATH:
        return None
    empty = {"status": "missing", "collected": 0, "passed": 0,
             "failed": 0, "skipped": 0, "cases": []}
    if test_result["status"] == "not_run":
        return dict(empty, status="not_run")
    try:
        root = project.resolve(strict=True)
        path = (project / JUNIT_PATH).resolve(strict=True)
        if not path.is_relative_to(root) or not path.is_file():
            return dict(empty, status="invalid")
        with path.open("rb") as handle:
            data = handle.read(MAX_JUNIT_BYTES + 1)
        if len(data) > MAX_JUNIT_BYTES:
            return dict(empty, status="oversized")
        if b"\x00" in data or b"<!DOCTYPE" in data.upper() or b"<!ENTITY" in data.upper():
            return dict(empty, status="invalid")
        xml_root = ET.fromstring(data)
        if xml_root.tag not in ("testsuite", "testsuites"):
            return dict(empty, status="invalid")
        cases = []
        seen = set()
        for suite in ([xml_root] if xml_root.tag == "testsuite" else xml_root.iter("testsuite")):
            for case in suite.findall("testcase"):
                name = case.get("name", "")
                classname = case.get("classname", "")
                suite_name = suite.get("name", "")
                if not name or any(len(x) > 256 for x in (name, classname, suite_name)):
                    return dict(empty, status="invalid")
                identity = (suite_name, classname, name)
                if identity in seen:
                    return dict(empty, status="duplicate")
                seen.add(identity)
                status = "failed" if case.find("failure") is not None or case.find("error") is not None else ("skipped" if case.find("skipped") is not None else "passed")
                cases.append({"suite": suite_name, "class": classname, "name": name, "status": status})
                if len(cases) > MAX_JUNIT_CASES:
                    return dict(empty, status="oversized")
        cases.sort(key=lambda x: (x["suite"], x["class"], x["name"]))
        counts = {key: sum(c["status"] == key for c in cases) for key in ("passed", "failed", "skipped")}
        evidence = {"status": "valid", "collected": len(cases), "cases": cases, **counts}
        if not cases:
            evidence["status"] = "zero_tests"
        elif (test_result["status"] == "passed") != (counts["failed"] == 0):
            evidence["status"] = "contradictory"
        elif test_result["status"] not in ("passed", "failed"):
            evidence["status"] = "incomplete"
        return evidence
    except FileNotFoundError:
        return empty
    except (OSError, ET.ParseError, ValueError):
        return dict(empty, status="invalid")


def main():
    command = json.loads(pathlib.Path("/input/command.json").read_text())
    if not isinstance(command, list) or not command or not all(isinstance(x, str) and x for x in command):
        raise ValueError("invalid command file")
    target = pathlib.Path("/input/target") / os.environ["BG_TARGET_WHEEL"]
    if target.name != os.environ["BG_TARGET_WHEEL"] or not target.is_file():
        raise ValueError("invalid target wheel")
    project = SCRATCH / "project"
    shutil.copytree("/input/project", project, symlinks=False)
    environment = SCRATCH / "venv"
    # Use the pinned pip installed in the image instead of the interpreter's bundled copy.
    venv.EnvBuilder(with_pip=False, clear=True, system_site_packages=True).create(environment)
    python = str(environment / "bin" / "python")
    pip = environment / "bin" / "pip"
    pip.write_text(f"#!{python}\nimport runpy\nrunpy.run_module('pip', run_name='__main__')\n")
    pip.chmod(0o755)
    (pip.parent / "pip3").symlink_to("pip")
    (pip.parent / f"pip{sys.version_info.major}.{sys.version_info.minor}").symlink_to("pip")
    env = dict(os.environ)
    env.update({"PATH": str(environment / "bin") + os.pathsep + env.get("PATH", ""),
                "HOME": str(SCRATCH), "PIP_NO_INDEX": "1", "PIP_NO_CACHE_DIR": "1",
                "PYTHONPATH": ""})
    stages = []
    install_commands = [
        [python, "-m", "pip", "install", "--no-index", "--find-links=/input/wheels",
         "--require-hashes", "-r", "/input/requirements.lock"],
        [python, "-m", "pip", "install", "--no-index", "--no-deps", str(target)],
        [python, "-m", "pip", "install", "--no-index", "--no-deps",
         "--no-build-isolation", str(project)],
    ]
    install_results = []
    for argv in install_commands:
        result = phase("install", argv, project, env)
        install_results.append(result)
        if result["status"] != "passed":
            stages.extend([result, not_run("pip_check"), not_run("test")])
            outcome = {"phases": stages}
            junit = junit_evidence(project, stages[-1])
            if junit is not None:
                outcome["junit"] = junit
            return outcome
    stages.append({"name": "install", "status": "passed", "exit_code": 0,
                   "stdout": "\n".join(r["stdout"] for r in install_results)[:OUTPUT_LIMIT],
                   "stderr": "\n".join(r["stderr"] for r in install_results)[:OUTPUT_LIMIT],
                   "duration_ms": sum(r["duration_ms"] for r in install_results)})
    check = phase("pip_check", [python, "-m", "pip", "check"], project, env)
    stages.append(check)
    if check["status"] != "passed":
        stages.append(not_run("test"))
        outcome = {"phases": stages}
        junit = junit_evidence(project, stages[-1])
        if junit is not None:
            outcome["junit"] = junit
        return outcome
    if JUNIT_PATH:
        output = project / JUNIT_PATH
        if output.parent.resolve().is_relative_to(project.resolve()) and (output.exists() or output.is_symlink()) and output.is_file():
            output.unlink()
    result = phase("test", command, project, env)
    stages.append(result)
    outcome = {"phases": stages}
    junit = junit_evidence(project, result)
    if junit is not None:
        outcome["junit"] = junit
    return outcome


if __name__ == "__main__":
    try:
        print(json.dumps(main(), sort_keys=True, separators=(",", ":")))
    except Exception as exc:
        print(f"breakguard runner: {type(exc).__name__}: {exc}", file=sys.stderr)
        sys.exit(2)
