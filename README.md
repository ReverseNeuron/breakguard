# BreakGuard

BreakGuard is an early-stage, local-first CLI for comparing a Python dependency's baseline and candidate by running the **same downstream test command** in separate containers. It supports multiple downstream projects, bounded concurrent workers, JUnit case evidence, paired confirmation runs, digest-pinned PyPI and GitHub acquisition, and CPython 3.12 or 3.13 runners. A passing comparison is limited to the configured checks; it does not prove general compatibility.

This repository is under active development. It is not a stable release.

## Why maintainers use it

A package maintainer can test an unpublished candidate wheel against selected downstream projects before shipping it. BreakGuard keeps the Python version, project snapshot, non-target dependencies, and test command the same for the baseline and candidate. It reports candidate-only failures separately from pre-existing failures, missing test evidence, and unstable confirmation runs. The JSON report records input and runner identities so another maintainer can inspect or replay the result. This is a focused regression check for a declared test plan, not a package compatibility guarantee.

## Quickstart

Requirements: Go 1.26.8, Rust 1.98.1 (versions recorded in `.tool-versions`), Python 3, and a Linux-container-capable Docker daemon accessible to your user.

```sh
python3 fixtures/build.py
cargo build --workspace
mkdir -p bin
go build -o bin/breakguard ./cmd/breakguard
cp target/debug/breakguard-engine bin/breakguard-engine
docker build -t breakguard-runner:dev runner
bin/breakguard validate --config fixtures/regression.yaml
bin/breakguard compare --config fixtures/regression.yaml --json result.json
```

The final command exits `1` for the checked-in regression fixture. `fixtures/clean.yaml` exits `0`. Use `fixtures/multi.yaml` for two projects, `fixtures/junit.yaml` for test-case findings, and `fixtures/flaky.yaml` for two paired confirmation runs that finish inconclusive (`4`). This quickstart uses local inputs without network acquisition. Optional PyPI wheel and GitHub project acquisition require pinned hashes or commits and explicit network access. Generated fixture wheels come from checked-in `fixtures/build.py` and are deterministic.

After the quickstart build, these examples exercise the same local wheels and runner image:

```sh
bin/breakguard compare --config fixtures/clean.yaml --json clean.json       # exit 0
bin/breakguard compare --config fixtures/multi.yaml --json multi.json       # exit 1
bin/breakguard compare --config fixtures/junit.yaml --json junit.json       # exit 1
bin/breakguard compare --config fixtures/flaky.yaml --json flaky.json       # exit 4
```

## Result codes

| Code | Meaning |
| --- | --- |
| 0 | Complete comparison; no candidate-only failure detected |
| 1 | Candidate-only installation or test failure observed |
| 2 | Invalid configuration or input |
| 3 | Docker, engine, or report infrastructure failure |
| 4 | Inconclusive comparison, including timeout |
| 130 | User interruption |

See [configuration](docs/configuration.md), [acquisition and offline replay](docs/acquisition.md), [architecture](docs/architecture.md), [security](docs/security.md), and [release candidate packaging](docs/releasing.md). The [OpenSpec change](openspec/changes/build-downstream-regression-cli/proposal.md) tracks the remaining work. Contributions follow [CONTRIBUTING.md](CONTRIBUTING.md), [SECURITY.md](SECURITY.md), and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md); development history is in [CHANGELOG.md](CHANGELOG.md).

## Verify

```sh
go test ./...
go test -race ./...
go vet ./...
cargo test --workspace
cargo fmt --all --check
cargo clippy --workspace --all-targets -- -D warnings
python3 tests/integration.py
python3 tests/multi_integration.py
python3 tests/multi_cancel.py
python3 tests/junit_integration.py
python3 tests/confirmation.py
python3 tests/report_hardening.py
python3 tests/isolation_extended.py
python3 tests/public_github_integration.py
```

The integration test builds and runs real wheels through the Go CLI, Docker, and Rust engine. It requires Docker access and the Python `jsonschema` test package; it does not substitute fabricated results.

## License and contributions

Apache-2.0. See [LICENSE](LICENSE) and [CONTRIBUTING.md](CONTRIBUTING.md).
