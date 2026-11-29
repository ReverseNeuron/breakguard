"""Validate shared protocol fixtures without network access."""
import json
import pathlib

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[1]
SCHEMA = json.loads((ROOT / "schemas/protocol-request-v1.json").read_text())
VALIDATOR = jsonschema.Draft202012Validator(SCHEMA)


def main():
    for name, expected in [("protocol-request-valid.json", True), ("protocol-request-invalid.json", False)]:
        value = json.loads((ROOT / "fixtures" / name).read_text())
        valid = VALIDATOR.is_valid(value)
        if valid != expected:
            raise AssertionError(f"{name}: expected valid={expected}, got {valid}")
    print("protocol schema fixtures passed")


if __name__ == "__main__":
    main()
