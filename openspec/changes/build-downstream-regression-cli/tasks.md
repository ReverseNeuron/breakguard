# Tasks

## 1. Milestone 1 — offline end-to-end regression pipeline

- [x] 1.1 Create the Go module, Rust Cargo workspace, `runner/`, `schemas/`, `fixtures/`, and versioned toolchain files; verify a clean checkout builds both executables and the CPython 3.12 runner image.
- [x] 1.2 Define `breakguard.yaml` v1, versioned stdin/stdout protocol, outcome records, and report JSON schema; verify shared valid/invalid fixtures against Go and Rust schema tests.
- [x] 1.3 Implement `breakguard compare` and non-executing `breakguard validate` for strict config version/keys, config-relative paths, local project, wheels, argv command, Python 3.12, lock, wheelhouse, and finite limits; verify Go table tests reject invalid plans before Docker starts and validation runs no project code.
- [x] 1.4 Implement safe local project snapshotting and content-addressed staging, including escaping symlink, unsafe type, size, and path checks; verify adversarial fixtures, stable digest across source locations, and rejection of input changed before mount.
- [x] 1.5 Validate hash-pinned non-target requirements and local wheelhouse artifact names, hashes, tags, and dependency closure; verify tampered/missing wheel and conflicting-lock tests.
- [x] 1.6 Build the CPython 3.12 Docker runner with offline installation, frozen non-target artifacts, side-specific target wheel, project install, `pip check`, and argv test execution; verify a real fixture wheel and project execute entirely in a container.
- [x] 1.7 Enforce mandatory Docker preflight, non-root/read-only/capability/seccomp/network controls, finite default scratch/CPU/memory/PID/time/output limits that config cannot disable, and cleanup; verify Docker configuration and attack fixtures for blocked network, socket/secret access, writes, and resource exhaustion.
- [x] 1.8 Implement Go paired orchestration and bounded outcome capture with separate baseline/candidate containers; verify the same project snapshot, command, lock, runtime, and limits appear in both recorded runs.
- [x] 1.9 Implement Rust protocol validation and command/install-stage candidate-only, clean, improvement, and inconclusive classification, including both-fail command ambiguity, with stable fingerprints; verify Rust golden fixtures and byte-identical repeated outputs.
- [x] 1.10 Integrate Go with the Rust executable and render schema-valid JSON with plan, project, wheel, lock, and runner identities plus concise diagnostics and exit codes `0/1/2/3/4`; verify engine crash/version mismatch, redaction, and atomic report-write tests.
- [x] 1.11 Check in reproducible source for real baseline/candidate wheels and a downstream project whose test passes only under baseline; verify the fixture build hashes and Docker end-to-end command exits `1` with a candidate-only regression in JSON.
- [x] 1.12 Add a both-pass fixture and invalid-input/Docker-failure cases; verify end-to-end exits `0`, `2`, and `3` with exact report assertions.
- [x] 1.13 Write milestone-one README quickstart, offline configuration reference, architecture and security notes, and fixture reproduction instructions; verify every published command against a clean checkout.

**Acceptance:** Real container executions produce baseline-pass/candidate-fail and both-pass reports; Rust performs the comparison; JSON validates with reproducibility digests; staged inputs, finite limits, and mandatory isolation hold. This is an independently usable offline slice, not a stable release.

## 2. Milestone 2 — reliable multi-project analysis

- [x] 2.1 Add a bounded Go scheduler for multiple project/side jobs and preserve completed results after one project fails; verify an integration test never exceeds the configured worker cap and retains other outcomes.
- [x] 2.2 Add per-stage and overall deadlines plus SIGINT/SIGTERM cancellation and cleanup; verify real hanging-test fixtures terminate promptly, return partial reports, and leave no labeled containers.
- [x] 2.3 Add bounded, safe JUnit XML ingestion, project-scoped test IDs, and collected/passed/failed/skipped counts; verify malformed, oversized, duplicate-ID, zero-test, missing-JUnit, and exit-status-contradiction fixtures produce incomplete coverage as specified.
- [x] 2.4 Extend Rust comparison to case-level candidate-only, pre-existing, improvement, missing-test coverage, and command-level fallback rules; verify deterministic fixtures for both-fail ambiguity and a real multi-test Docker fixture.
- [x] 2.5 Implement optional paired confirmation runs and unstable classification; verify a controlled flaky fixture produces an inconclusive result with all attempts retained.
- [x] 2.6 Harden report coverage, unknown/zero/missing-test diagnostics, stderr redaction, partial-run status, exit precedence, and JSON-only stdout; verify CLI end-to-end tests for regression-plus-incomplete, timeout, cancellation `130`, and secret-bearing output.
- [x] 2.7 Extend isolation tests for privilege escalation, path traversal, output flooding, worker startup failure, and cleanup failure; verify each leaves a bounded diagnostic and no silent clean result.
- [x] 2.8 Document concurrency, timeouts, confirmation policy, JUnit support, and interpretation limits; verify example configurations run against checked-in projects.

**Acceptance:** Multi-project runs obey limits, report test-level changes where JUnit exists, mark zero/missing/contradictory test evidence and unstable/both-fail outcomes honestly, and clean up after interruption.

## 3. Milestone 3 — verified acquisition and GitHub Actions

- [x] 3.1 Add opt-in PyPI wheel acquisition requiring a user-declared expected SHA-256, with HTTPS, tag checks, size limits, and content-addressed cache; verify missing/incorrect hashes are rejected and a fetched wheel replays offline with the same digest.
- [x] 3.2 Add opt-in GitHub `owner/repo` plus full-commit archive acquisition with bounded safe extraction and exact commit provenance; verify a pinned public project executes and mutable/unsafe references are rejected.
- [x] 3.3 Add acquisition credential scoping and diagnostic redaction without forwarding secrets into workers; verify secret canary tests across logs, JSON, and Docker inspection.
- [x] 3.4 Add a pinned CPython 3.13 runner and runtime selection; verify identical end-to-end fixtures on 3.12 and 3.13 with explicit unsupported-version errors.
- [x] 3.5 Add a GitHub Actions example that pins BreakGuard and runner versions, uploads JSON even after nonzero exits, and maps exit codes to job status; verify it fails on a real candidate-only fixture and retains the report.
- [x] 3.6 Document PyPI/GitHub acquisition, offline replay, cache behavior, version/commit pinning, and CI use; verify the published commands and a public-project integration test.

**Acceptance:** A pinned GitHub downstream project tests an unpublished local candidate wheel; rerun from cached inputs works offline; the Actions example preserves evidence and fails on regression.

## 4. Milestone 4 — production release readiness

- [x] 4.1 Add repository-wide format/lint, Go unit/race, Rust unit/property/fuzz smoke, protocol/schema, Docker integration, and end-to-end CI jobs; verify the full matrix passes from a clean checkout.
- [ ] 4.2 Add dependency, license, secret, and runner-image vulnerability scanning with reviewable thresholds; verify seeded bad-dependency/secret fixtures trip the intended gates.
- [ ] 4.3 Build paired Go/Rust archives for Linux AMD64/ARM64, macOS AMD64/ARM64, and Windows AMD64; verify each archive contains compatible binaries and both packaged executables launch on a matching CI runner or documented equivalent environment before publication.
- [ ] 4.4 Publish pinned Linux runner image digests and a release manifest relating CLI, engine protocol, and runner versions; verify mismatch rejection and full Docker fixture execution on Linux-container-capable hosts.
- [ ] 4.5 Create automated semantic-version release workflow with immutable tags, SHA-256 checksums, SBOM/provenance, and downloadable archives; verify a dry-run release reproduces archives and all checksums pass.
- [x] 4.6 Add Apache-2.0 LICENSE and applicable NOTICE/header handling; verify repository license scanning and release archive contents.
- [x] 4.7 Publish truthful README, architecture guide, configuration reference, contributing guide, security policy, code of conduct, changelog, examples, issue templates, and pull request template; verify links, clean-checkout setup, and all documented commands.
- [ ] 4.8 Run a release-candidate review over supported platforms, real fixtures, threat model, limits, protocol compatibility, and rollback instructions; verify signed review checklist and no unresolved release-blocking findings.

**Acceptance:** All five paired CLI archives launch, compatible Linux-container hosts pass the real regression fixture, artifacts verify by checksum, and CI can produce an immutable versioned release without manual binary assembly.

## Workflow follow-up

- Review the completed implementation against this change, then use the OpenSpec archive workflow after release-readiness requirements are satisfied.
