#!/usr/bin/env bash
set -euo pipefail

version=${1:?usage: scripts/package-local.sh VERSION}
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.]+)?$ ]]; then
  echo 'version must be semantic (for example 0.1.0-rc.1)' >&2
  exit 2
fi
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
if ! git diff --quiet || ! git diff --cached --quiet || [[ -n $(git ls-files --others --exclude-standard) ]]; then
  echo 'package from a clean commit so manifest.git_commit identifies the exact source' >&2
  exit 2
fi
os=$(go env GOOS)
arch=$(go env GOARCH)
if [[ $os != linux || $arch != amd64 ]]; then
  echo 'local packaging currently verifies Linux AMD64 only; other targets need matching CI runners' >&2
  exit 2
fi
revision=$(git rev-parse HEAD)
epoch=$(git show -s --format=%ct HEAD)
package="breakguard-${version}-${os}-${arch}"
mkdir -p dist
stage=$(mktemp -d)
trap 'rm -r "$stage"' EXIT
mkdir "$stage/$package"
go build -trimpath -ldflags "-s -w -X main.toolVersion=$version" -o "$stage/$package/breakguard" ./cmd/breakguard
cargo build --release --locked --workspace
cp target/release/breakguard-engine "$stage/$package/breakguard-engine"
cp LICENSE README.md "$stage/$package/"
python3 scripts/license-audit.py --output "$stage/$package/THIRD_PARTY_NOTICES.txt"
python3 - "$stage/$package/manifest.json" "$version" "$revision" <<'PY'
import json, sys
from pathlib import Path
Path(sys.argv[1]).write_text(json.dumps({
    "version": sys.argv[2], "git_commit": sys.argv[3], "protocol": "1.1",
    "platform": "linux-amd64", "engine_version": "0.1.0",
}, sort_keys=True, indent=2) + "\n")
PY
"$stage/$package/breakguard" version
"$stage/$package/breakguard-engine" --version
archive="$root/dist/$package.tar.gz"
tar -C "$stage" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$epoch" -cf - "$package" | gzip -n > "$archive"
sha256sum "$archive" > "$archive.sha256"
sha256sum -c "$archive.sha256"
echo "$archive"
