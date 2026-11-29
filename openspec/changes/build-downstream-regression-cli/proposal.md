# Proposal

## Why

Maintainers need evidence that a proposed Python package release does not break the downstream projects they care about. BreakGuard will run the same downstream tests against a baseline and a candidate, then report candidate-only failures under that fixed plan with explicit limits on what those tests cover.

## What Changes

- Introduce a local-first `breakguard compare` CLI for a target distribution, a baseline release, a candidate release or local wheel, and one or more pinned downstream projects and test commands.
- Build paired isolated environments from verified artifacts, execute real downstream test suites, and compare installation and test outcomes. Reports expose test coverage and never equate a missing or empty suite with a clean result.
- Classify candidate-only failures, pre-existing failures, improvements, and inconclusive runs using a deterministic Rust comparison engine.
- Provide bounded concurrency, cancellation, timeouts, secure Docker execution, a plan-validation command, actionable terminal diagnostics, versioned JSON reports, and stable CI exit codes.
- Add opt-in GitHub project acquisition, GitHub Actions examples, cross-platform CLI releases, Apache-2.0 licensing, and contributor documentation.

## Capabilities

### New Capabilities

- `comparison-inputs`: Validate package versions or local wheels, downstream project sources, environment locks, and test plans.
- `downstream-execution`: Build paired environments and run the same downstream tests with bounded concurrency and cancellation.
- `regression-analysis`: Compare structured baseline and candidate outcomes and classify regressions with evidence and coverage limits.
- `secure-execution`: Constrain untrusted project and package execution and handle resources, network, and cleanup safely.
- `reporting-and-ci`: Produce human and machine reports, meaningful exit codes, and stable GitHub Actions behavior.
- `distribution-and-support`: Deliver usable, versioned binaries and documented platform support for the initial release.

### Modified Capabilities

None. There are no archived main specs yet; the earlier `design-breakguard-cli` change is a separate, unimplemented planning draft with a different static-analysis focus.

## Impact

Greenfield modular Go/Rust monorepo, versioned stdin/stdout protocol, Python test fixtures, Linux Docker runner images, JSON schema, GitHub Actions CI/release workflows, and Apache-2.0 project documentation. CLI archives target Linux AMD64/ARM64, macOS AMD64/ARM64, and Windows AMD64; Docker test execution requires a Linux-container-capable Docker host. No production code is part of this proposal.
