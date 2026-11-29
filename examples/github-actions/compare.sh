#!/bin/sh
set -eu

# Keep the BreakGuard result until after Actions uploads the JSON evidence.
mkdir -p artifacts
set +e
bin/breakguard compare --config fixtures/regression.yaml --json artifacts/breakguard-report.json
result=$?
set -e
printf '%s\n' "$result" > artifacts/breakguard-exit-code.txt
echo "BreakGuard exit code: $result"
