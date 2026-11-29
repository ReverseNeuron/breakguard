"""Public, pinned GitHub project smoke test; requires built binaries and Docker."""

import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import tempfile
import urllib.request


ROOT = pathlib.Path(__file__).resolve().parents[1]
COMMIT = "621e4974ca25ce531773def586ba3ed8e736b3fc"
PEPPERCORN_SHA256 = "46125cad688a9cf3b08e463bcb797891ee73ece93602a8ea6f14e40d1042d454"
PEPPERCORN_URL = (
    "https://files.pythonhosted.org/packages/14/84/"
    "d8d9c3f17bda2b6f49406982546d6f6bc0fa188a43d4e3ba9169a457ee04/"
    "peppercorn-0.6-py3-none-any.whl"
)


def run_compare(config: pathlib.Path, report: pathlib.Path) -> dict:
    result = subprocess.run(
        [os.environ.get("BREAKGUARD_BIN", str(ROOT / "bin/breakguard")), "compare", "--config", str(config),
         "--engine", str(ROOT / "bin/breakguard-engine"), "--json", str(report)],
        text=True, capture_output=True, check=False,
    )
    assert result.returncode == 0, (result.returncode, result.stdout, result.stderr)
    document = json.loads(report.read_text())
    assert document["analysis"]["classification"] == "no_regression_detected"
    assert document["identity"]["project_commit"] == COMMIT
    assert all(
        phase["name"] == "test" and phase["status"] == "passed"
        for side in ("baseline", "candidate")
        for phase in document[side]["phases"] if phase["name"] == "test"
    )
    return document


def main() -> None:
    with tempfile.TemporaryDirectory(prefix="breakguard-public-") as temporary:
        tmp = pathlib.Path(temporary)
        wheelhouse = tmp / "wheelhouse"
        wheelhouse.mkdir()
        shutil.copy2(ROOT / "fixtures/wheelhouse/helper_pkg-1.0.0-py3-none-any.whl", wheelhouse)
        peppercorn = wheelhouse / "peppercorn-0.6-py3-none-any.whl"
        with urllib.request.urlopen(PEPPERCORN_URL, timeout=30) as response:
            data = response.read(128 << 20)
        assert hashlib.sha256(data).hexdigest() == PEPPERCORN_SHA256
        peppercorn.write_bytes(data)
        lock = tmp / "requirements.lock"
        lock.write_text(
            "helper-pkg==1.0.0 --hash=sha256:5d54cbc323ef64fa1fa99522c1e918c5f1e337cca0aaff6071e92ae3670b8beb\n"
            f"peppercorn==0.6 --hash=sha256:{PEPPERCORN_SHA256}\n"
        )
        config = tmp / "breakguard.yaml"
        config_template = """schema_version: 1
package: demo-lib
python: "3.12"
baseline_wheel: {base}
candidate_wheel: {candidate}
wheelhouse: {wheelhouse}
lock: {lock}
runner_image: breakguard-runner:dev
allow_network: {network}
projects:
  - name: pypa-sampleproject
    github_repo: pypa/sampleproject
    github_commit: {commit}
    command: [python, -m, unittest, discover, -s, tests]
limits:
  timeout_seconds: 60
"""
        options = dict(
            base=ROOT / "fixtures/wheelhouse/demo_lib-1.0.0-py3-none-any.whl",
            candidate=ROOT / "fixtures/wheelhouse/demo_lib-2.0.1-py3-none-any.whl",
            wheelhouse=wheelhouse, lock=lock, commit=COMMIT,
        )
        config.write_text(config_template.format(network="true", **options))
        online = run_compare(config, tmp / "online.json")
        config.write_text(config_template.format(network="false", **options))
        offline = run_compare(config, tmp / "offline.json")
        assert online["identity"] == offline["identity"]
        print("Pinned public project passed online and offline with identical input identities")


if __name__ == "__main__":
    main()
