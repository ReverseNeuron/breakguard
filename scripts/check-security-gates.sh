#!/usr/bin/env bash
set -euo pipefail

fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT
mkdir "$fixture/dependency" "$fixture/secret"
# Scan the manifests as data. No fixture dependency is installed.
printf '%s\n' 'requests==2.19.1' > "$fixture/dependency/requirements.txt"
# Generate a synthetic token from pieces so it is absent from the checkout.
printf 'token=%s%s\n' 'ghp_' '8urM4a2Lp91XcN5qSz0Y3kvB7DjT6wEjH2Mf' > "$fixture/secret/config.txt"

check_gate() {
  local scanner=$1 directory=$2 report="$fixture/$1.json" status=0
  trivy fs --scanners "$scanner" --severity HIGH,CRITICAL --exit-code 42 \
    --format json --output "$report" "$fixture/$directory" || status=$?
  if [[ "$status" != 42 ]]; then
    printf 'Expected the %s gate to detect its fixture (exit 42), got exit %s\n' "$scanner" "$status" >&2
    return 1
  fi
  python3 - "$scanner" "$report" <<'PY'
import json
import pathlib
import sys

scanner, path = sys.argv[1:]
results = json.loads(pathlib.Path(path).read_text())["Results"]
if scanner == "vuln":
    assert any(v["PkgName"] == "requests" for r in results for v in r.get("Vulnerabilities", []))
else:
    assert any(r.get("Secrets") for r in results)
PY
}

check_gate vuln dependency
check_gate secret secret
