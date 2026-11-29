# Offline configuration

`breakguard compare --config FILE` reads one strict YAML document. Unknown fields and unsupported versions are errors. Relative paths resolve beside the config file. No environment interpolation or shell command parsing occurs.

See [`fixtures/multi.yaml`](../fixtures/multi.yaml). Required fields are `schema_version: 1`, `package`, `python: "3.12"` or `"3.13"`, one source for each target side, `wheelhouse`, `lock`, `runner_image`, and one or more `projects` items with `name`, one source, and an argv `command` list. Each target side uses either `baseline_wheel`/`candidate_wheel` or `baseline_pypi`/`candidate_pypi` with `version` and `sha256`. Each project uses either `local_path` or `github_repo` plus `github_commit`. Projects execute independently and appear in config order in the batch JSON report. `concurrency` defaults to 2 and is capped at 8 workers. `limits` can set `timeout_seconds` (per install, dependency-check, and test process), `memory_mb`, `pids`, `scratch_mb`, and `output_bytes`; finite defaults apply when omitted. `overall_timeout_seconds` bounds the full execution. Unsupported or disabled limits are rejected.

The lock uses one non-target package per line in the form `name==version --hash=sha256:<64 hex digits>`. All active non-target wheels must be in the local wheelhouse. The fixture locks a small `helper-pkg` wheel so the offline hash path is exercised. Target wheels are staged separately and installed without dependency resolution. `pip check` runs before tests; a candidate-only dependency conflict is reported as an installation regression under the fixed lock. The runner image contains build tooling shared by both sides.

Use `breakguard validate --config FILE` to check the plan and Docker image without executing project code. JSON output is available with `--json PATH`; use `--json -` for JSON-only stdout and human diagnostics on stderr. If the Rust engine is not beside the Go executable, pass `--engine PATH`.

Set `junit_path` on a project when its command writes JUnit XML inside that project's working directory. See [`fixtures/junit.yaml`](../fixtures/junit.yaml). BreakGuard rejects escaping paths, reads at most 512 KiB and 5,000 cases, rejects DTD/entity declarations, and reports missing, malformed, duplicated, empty, or contradictory inventories as incomplete coverage. Without `junit_path`, the command result is compared but the test count is unknown. A successful command exit alone cannot establish how many tests ran.

`confirm_runs` defaults to 1 and accepts 1–5; `--confirm-runs N` overrides it. Each attempt repeats both sides from the same staged inputs. Inconsistent attempts are classified inconclusive, and the batch report retains all attempt outcomes. See [`fixtures/flaky.yaml`](../fixtures/flaky.yaml). The CLI writes a partial report on timeout or interruption when a JSON destination was requested. SIGINT/SIGTERM returns `130`. A complete single-project default run retains the original `1.0` report shape; multi-project or confirmed runs use the `1.1` batch shape.

PyPI and GitHub acquisition require `allow_network: true` on a cache miss; [acquisition and offline replay](acquisition.md) documents exact pins, cache behavior, credentials, and the public-project test. Python 3.13 requires a runner image labeled `org.breakguard.python=3.13`. Build the pinned image with:

```sh
docker build --build-arg PYTHON_BASE=docker.io/library/python:3.13-slim@sha256:7249d5587b78209a006dc4a3b5340678f84ea729239193aa559962cd8c1fce50 --build-arg PYTHON_MINOR=3.13 -t breakguard-runner:py313 runner
```

Set `python: "3.13"` and `runner_image: breakguard-runner:py313` together. Python versions other than 3.12 and 3.13 are rejected. A candidate-only observation under this fixed lock and test plan is evidence of a regression in that context, not proof of causation or general compatibility.
