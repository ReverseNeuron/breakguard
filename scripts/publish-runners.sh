#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?}" "${ARCH:?}"
mode=${1:-publish}
case "$mode" in
  --dry-run) repository=breakguard-runner-release-check ;;
  publish)
    : "${GITHUB_REPOSITORY:?}" "${GITHUB_ACTOR:?}" "${GHCR_TOKEN:?}"
    repository="ghcr.io/${GITHUB_REPOSITORY,,}-runner"
    registry_token=$GHCR_TOKEN
    unset GHCR_TOKEN
    ;;
  *) exit 2 ;;
esac
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]
case "$ARCH:$(uname -m)" in
  amd64:x86_64|arm64:aarch64) ;;
  *) echo "Runner architecture does not match the release target" >&2; exit 1 ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if [[ "$mode" == publish ]]; then
  export DOCKER_CONFIG="$work/docker"
  mkdir -p "$DOCKER_CONFIG" runner-records
  printf '%s' "$registry_token" | docker login ghcr.io --username "$GITHUB_ACTOR" --password-stdin
  unset registry_token
fi
bundle="breakguard-$VERSION-linux-$ARCH"
(cd dist && sha256sum -c "$bundle.zip.sha256")
unzip -q "dist/$bundle.zip" -d "$work"
chmod +x "$work/$bundle/breakguard" "$work/$bundle/breakguard-engine"
python3 fixtures/build.py
revision=$(git rev-parse HEAD)
labels=(--label "org.opencontainers.image.revision=$revision")
if [[ "$mode" == publish ]]; then
  labels+=(--label "org.opencontainers.image.source=https://github.com/$GITHUB_REPOSITORY")
fi
for minor in 3.12 3.13; do
  case "$minor" in
    3.12) base='docker.io/library/python:3.12-slim@sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b' ;;
    3.13) base='docker.io/library/python:3.13-slim@sha256:7249d5587b78209a006dc4a3b5340678f84ea729239193aa559962cd8c1fce50' ;;
  esac
  tag="$repository:$VERSION-py$minor-$ARCH"
  docker build --build-arg "PYTHON_BASE=$base" --build-arg "PYTHON_MINOR=$minor" \
    "${labels[@]}" -t "$tag" runner
  # Exercise the exact built image before publishing it.
  image_id=$(docker image inspect --format '{{.Id}}' "$tag")
  config=$(mktemp fixtures/.release-XXXXXX.yaml)
  trap 'rm -rf "$work"; rm -f "$config"' EXIT
  sed -e "s/^python:.*/python: \"$minor\"/" -e "s|^runner_image:.*|runner_image: $image_id|" fixtures/regression.yaml > "$config"
  if [[ "$minor" == 3.12 ]]; then other=3.13; else other=3.12; fi
  sed -i "s/^python:.*/python: \"$other\"/" "$config"
  code=0
  "$work/$bundle/breakguard" validate --config "$config" > "$work/mismatch.log" 2>&1 || code=$?
  test "$code" -eq 3
  grep -F "runner image uses Python $minor but plan requests $other" "$work/mismatch.log"
  sed -i "s/^python:.*/python: \"$minor\"/" "$config"
  code=0
  "$work/$bundle/breakguard" compare --config "$config" --json "$work/report.json" || code=$?
  test "$code" -eq 1
  python3 - "$work/report.json" "$image_id" <<'PY'
import json
import pathlib
import sys

report = json.loads(pathlib.Path(sys.argv[1]).read_text())
assert report["identity"]["runner_image"] == sys.argv[2]
assert report["analysis"]["classification"] == "regression"
assert report["baseline"]["phases"][-1]["status"] == "passed"
assert report["candidate"]["phases"][-1]["status"] == "failed"
PY
  rm "$config"
  printf 'Python %s on %s passed the packaged regression fixture\n' "$minor" "$ARCH"
  if [[ "$mode" == --dry-run ]]; then continue; fi
  docker push "$tag" | tee "$work/push.log"
  digest=$(awk '/ digest: sha256:[a-f0-9]+ size: / {print $3}' "$work/push.log")
  [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]
  reference="$repository@$digest"
  docker pull "$reference"
  test "$(docker image inspect --format '{{.Id}}' "$reference")" = "$image_id"
  python3 - "$minor" "$ARCH" "$reference" "$image_id" "$(git rev-parse HEAD)" "runner-records/$minor-$ARCH.json" <<'PY'
import json
import pathlib
import sys

minor, architecture, reference, image_id, commit, output = sys.argv[1:]
record = dict(python=minor, arch=architecture, reference=reference, image_id=image_id, git_commit=commit)
pathlib.Path(output).write_text(json.dumps(record, sort_keys=True) + "\n")
PY
done
