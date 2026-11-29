#!/usr/bin/env bash
set -euo pipefail

version=${1:?usage: scripts/release-dry-run.sh VERSION}
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

build_once() {
  bash scripts/package-local.sh "$version"
  tar -xzf "dist/breakguard-$version-linux-amd64.tar.gz" -C "$stage"
  python3 scripts/package-platform.py \
    --version "$version" \
    --target linux-amd64 \
    --bin-dir "$stage/breakguard-$version-linux-amd64" \
    --out-dir dist
}

build_once
first_tar=$(sha256sum "dist/breakguard-$version-linux-amd64.tar.gz" | cut -d' ' -f1)
first_zip=$(sha256sum "dist/breakguard-$version-linux-amd64.zip" | cut -d' ' -f1)
build_once
test "$first_tar" = "$(sha256sum "dist/breakguard-$version-linux-amd64.tar.gz" | cut -d' ' -f1)"
test "$first_zip" = "$(sha256sum "dist/breakguard-$version-linux-amd64.zip" | cut -d' ' -f1)"
python3 scripts/runner-manifest.py \
  --version "$version" \
  --image-312 breakguard-runner:py312 \
  --image-313 breakguard-runner:py313 \
  --output dist/runner-manifest.json
python3 scripts/release-evidence.py --version "$version" --dist dist
echo "Local release dry run passed for $version"
