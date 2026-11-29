"""Record inspected local runner IDs alongside a candidate CLI version."""

import argparse
import json
import pathlib
import re
import subprocess

ROOT = pathlib.Path(__file__).resolve().parents[1]


def inspect(image: str, expected_python: str) -> str:
    output = subprocess.check_output(
        ["docker", "image", "inspect", "--format", '{{.Id}}|{{index .Config.Labels "org.breakguard.python"}}', image],
        text=True,
    ).strip()
    image_id, label = output.split("|", 1)
    if not re.fullmatch(r"sha256:[a-f0-9]{64}", image_id) or label != expected_python:
        raise SystemExit(f"{image} is not a labeled Python {expected_python} runner")
    return image_id


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    parser.add_argument("--image-312", required=True)
    parser.add_argument("--image-313", required=True)
    parser.add_argument("--output", type=pathlib.Path, required=True)
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?", args.version):
        raise SystemExit("version must be semantic (for example 0.1.0-rc.1)")
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    document = {
        "cli_version": args.version,
        "git_commit": revision,
        "protocol": "1.1",
        "runners": {
            "3.12": {"reference": args.image_312, "local_image_id": inspect(args.image_312, "3.12")},
            "3.13": {"reference": args.image_313, "local_image_id": inspect(args.image_313, "3.13")},
        },
    }
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(document, sort_keys=True, indent=2) + "\n")
    print(args.output)


if __name__ == "__main__":
    main()
