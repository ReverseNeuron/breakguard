"""Combine runner records from both native Linux release jobs."""

import json
import pathlib
import re
import subprocess
import sys

version, records_arg, output_arg = sys.argv[1:]
revision = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
records = pathlib.Path(records_arg)
runners = {}
for minor in ("3.12", "3.13"):
    runners[minor] = {}
    for arch in ("amd64", "arm64"):
        record = json.loads((records / f"{minor}-{arch}.json").read_text())
        if (
            (record["python"], record["arch"], record["git_commit"]) != (minor, arch, revision)
            or not re.fullmatch(r"ghcr\.io/[a-z0-9_.-]+/[a-z0-9_.-]+@sha256:[a-f0-9]{64}", record["reference"])
            or not re.fullmatch(r"sha256:[a-f0-9]{64}", record["image_id"])
        ):
            raise SystemExit(f"invalid runner record for Python {minor} on {arch}")
        runners[minor][arch] = {"reference": record["reference"], "image_id": record["image_id"]}

manifest = {"cli_version": version, "git_commit": revision, "protocol": "1.1", "runners": runners}
pathlib.Path(output_arg).write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n")
