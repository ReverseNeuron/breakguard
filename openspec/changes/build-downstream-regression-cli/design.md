# Design

## Context

The repository contains OpenSpec scaffolding and an earlier unimplemented static-analysis planning change, but no product code or archived specs. This change defines the downstream-execution product described in [proposal.md](proposal.md). The six delta specs are the behavior contract. The initial Docker runner uses Linux containers; the Go/Rust CLI is released for five host targets. A comparison is an observation under a declared test plan, not a proof of universal compatibility.

## Goals / Non-Goals

**Goals:**

- Make the first milestone a real local wheel → paired downstream test → Rust classification → report pipeline.
- Keep only the target distribution different between a project's baseline and candidate environments; preserve source, test command, Python runtime, and pinned non-target artifacts.
- Treat every project, package, and build hook as untrusted while retaining clear failure and cancellation semantics.
- Keep a small monorepo with explicit contracts and no server, database, or framework dependency.

**Non-Goals:**

- Automatically discover a project's tests or infer semantic compatibility beyond executed tests.
- Support arbitrary shell scripts as configuration syntax, run tests directly on the host, or build sdists for the compared target in v1.
- Guarantee that Docker alone is a hostile-code security boundary against kernel or daemon compromise.
- Require a hosted BreakGuard service.

## Decisions

### 1. Monorepo and process boundaries

Use `cmd/breakguard` and focused Go packages for plan validation, sources, scheduler, Docker runner, protocol client, and rendering; `crates/breakguard-engine` for the Rust comparator and its unit fixtures; `schemas/` for protocol/report JSON schemas; `runner/` for pinned Docker build contexts; `fixtures/` for reproducible Python projects/wheels; `docs/`, `examples/`, and `.github/` for public materials. The Go binary finds a matching `breakguard-engine` beside itself in release archives. No cgo or Rust FFI is required.

Go owns I/O, network acquisition, Docker operations, cancellation, concurrency, and report assembly. Rust owns normalization of recorded outcomes, JUnit case matching, deterministic regression rules, fingerprints, and structured diagnostics. Go sends one versioned JSON request on Rust stdin and receives one versioned JSON response on stdout; stderr is diagnostic only. Both sides validate schema/version and bound message sizes. Rust never calls Docker or executes Python. Alternatives: an all-Go comparator would weaken the requested meaningful Rust boundary; FFI would complicate five-platform distribution and crash isolation; separate services would add deployment complexity without value.

```text
breakguard.yaml + local/remote inputs
               |
         Go plan + acquisition
               |
    immutable project/artifact cache
               |
       bounded Go scheduler
          /             \
   baseline Docker   candidate Docker   (same plan, target wheel differs)
          \             /
        versioned outcome JSON
               |
      Rust comparison engine
               |
      Go JSON/text report + exit
```

### 2. Concrete plan and dependency invariants

`breakguard compare --config breakguard.yaml` is the canonical interface. Config schema v1 names the target normalized distribution, exact baseline and candidate wheel or version, one or more projects (`local_path` or `github_repo` plus full commit SHA), one CPython target, an argv test command per project, a hash-pinned non-target requirements lock, and optional JUnit XML output path. A remote version must also name the expected SHA-256 of the selected wheel; trusting only a version string is insufficient for offline replay. Config paths resolve relative to the config file, unknown keys and unsupported schema versions are errors, and no implicit environment-variable interpolation occurs. CLI flags can override only documented policy values such as concurrency, timeout, output, and network acquisition. Config rejects ambiguous combinations and shell-string commands. `breakguard validate --config ...` reports the normalized plan, missing inputs, and Docker capabilities without running project code or making network requests. M1 supports local project, local baseline/candidate wheels, local wheelhouse, and CPython 3.12. Later phases add PyPI versions, GitHub commits, and CPython 3.13; supported versions are explicit in the release manifest.

For each side, install identical pinned test/build/non-target wheels offline, install the side's target wheel without dependency resolution, install the downstream project without dependency resolution or build isolation, then run `pip check` before its tests. A candidate dependency incompatibility is an installation-stage observation; the test command does not run in that case. This frozen-context model prevents incidental upgrades of unrelated dependencies. It also means a candidate that needs new dependencies can fail even if a user could update the downstream lock; the report must show that context. Both sides use the same immutable project snapshot digest, runner image digest, command, limits, and Python version. A user-supplied lock must cover required build/test dependencies and contain hashes; the tool does not silently resolve a new environment. Alternatives: resolving independently for each side would confound candidate effects with unrelated version drift; requiring the target to be published would block pre-release testing.

Local project snapshots reject symlinks escaping the root, unsafe file types, and oversized trees. Their content digest excludes explicitly documented ephemeral paths and is recorded. Stage project and wheel bytes in a private content-addressed directory, verify them again immediately before mounting, and never mount the mutable original project into a worker; this closes the validation-to-use race. GitHub acquisition is opt-in and accepts `owner/repo` plus a full commit SHA, retrieves a bounded archive over HTTPS, validates members, and records the commit and archive digest. PyPI acquisition is opt-in, downloads compatible wheels into a content-addressed cache, verifies the user-declared SHA-256, and never executes obtained code on the host. Do not pass tokens into runner containers. Alternatives: mutable branch refs give non-repeatable comparisons; shelling out to arbitrary Git commands adds command-injection and credential risks.

### 3. Actual tests and Rust classification

The runner records phase (`install`, `pip_check`, `test`), start/finish state, exit code, signal/limit reason, bounded stdout/stderr, duration, and optional JUnit XML. A nonzero test exit is a test failure only if the test phase actually ran. JUnit input is parsed with entity expansion disabled and size limits. Test identity is project + suite/class/name, with duplicate IDs marked ambiguous. Rust compares corresponding stages and test cases; it emits candidate-only installation/test failures, pre-existing failures, improvements, clean observations, and inconclusive/unstable results. When both sides fail at command level without matching case evidence, the outcome is unresolved; equal nonzero exit codes do not establish the same underlying failure. Missing candidate test IDs and zero collected tests create coverage gaps and prevent a clean result. If JUnit was not configured, Rust uses command-level classification and records unknown test count and lost per-test attribution. If JUnit was configured but missing, malformed, or inconsistent with process status, Rust retains command evidence but marks coverage incomplete. A candidate timeout, cancellation, missing evidence, or inconsistent confirmation runs is inconclusive. Fingerprints derive from stable plan/project/test/rule identities, not timestamps, temp paths, or raw log order.

Default confirmation count is one; `--confirm-runs` can repeat both sides to reveal inconsistent outcomes. One observed candidate-only failure is described as such, not as proof of causation. Reports say “no regression detected by configured tests” when complete and clean. Alternatives: diffing raw stdout is brittle; treating every nonzero exit as a candidate regression misclassifies pre-existing failures and infrastructure faults.

### 4. Docker execution and security model

Go creates per-side Linux containers from pinned runner image digests. The runner uses a non-root UID, read-only image filesystem, dropped capabilities, `no-new-privileges`, a restrictive seccomp profile, no host PID/IPC sharing, `--network none`, read-only staged project and artifact mounts, bounded tmpfs scratch, CPU/memory/PID limits, wall-clock deadlines, and capped output. Limits have finite defaults and cannot be disabled by config. The project is copied inside scratch so tests can write there. The Docker socket, host home, SSH agent, cloud credentials, and index/GitHub tokens are never mounted or forwarded. Build dependencies must already be in the verified wheelhouse; `pip` is configured offline. Go labels containers by run ID, tracks IDs, and stops/removes them on success, error, timeout, SIGINT/SIGTERM, and startup recovery where possible. Cleanup failure is an infrastructure error, never a clean run. Mandatory isolation preflight failure blocks execution.

Acquisition occurs in a separate Go-controlled phase with explicit network consent; it downloads bytes, verifies digests, and has no project execution. On macOS/Windows, the CLI requires a Docker daemon capable of Linux containers. Docker daemon and host kernel are in the trusted computing base; a container escape remains possible. Recommend a disposable VM/rootless Docker for high-risk third-party repositories. Alternatives: host virtualenvs provide insufficient containment; Docker defaults leave unnecessary privileges and network access.

### 5. Reliability, protocol, and exit policy

The scheduler queues project/side jobs with a global worker cap, bounded per-stage deadlines, an overall deadline, and a shared cancellation context. It reserves paired inputs before dispatch; one project's failure does not erase completed projects. Every outcome has a terminal state and cleanup result. Go writes an atomic JSON report even for partial runs when possible. The report records sanitized plan identity, project/wheel/lock/runner digests, Python target, redacted argv, test counts where known, coverage gaps, and enough policy detail to reproduce the observation without exposing secrets. Protocol/report schemas have a major/minor version; incompatible changes require a major bump and release compatibility tests. Engine protocol failure is fatal, never a clean result.

Exit codes: `0` complete with no observed candidate-only regression; `1` at least one observed candidate-only regression and no fatal orchestration error; `2` invalid input/configuration; `3` fatal acquisition, Docker, or protocol error; `4` incomplete/inconclusive with no observed regression; `130` user cancellation. Fatal errors take precedence over `1`; otherwise `1` takes precedence over nonfatal incomplete results, while JSON still records incompleteness. JSON stdout contains only JSON, with progress/diagnostics on stderr. Secrets and absolute host paths are redacted. Alternatives: one generic nonzero exit leaves CI unable to distinguish package regressions from broken infrastructure.

### 6. Builds, releases, and open-source maintenance

Pin Go, Rust, and runner base image versions; commit dependency locks; build five Go/Rust executable pairs in GitHub Actions; package each pair with licenses, checksums, and a release manifest linking compatible runner image digests. Use stable archive ordering and timestamps so clean rebuilds can be compared. Build the Rust target directly or with a documented cross toolchain, then launch both packaged executables on each target or a documented equivalent test environment. Never publish a target solely because compilation succeeded. Release workflow runs verification gates, creates immutable semantic version tags, publishes SHA-256 checksums and signed provenance/SBOM where supported, and documents verification. Apache-2.0 headers/NOTICE handling is checked. README states current maturity and support honestly. Alternatives: separate binary downloads invite protocol mismatch; unpinned image tags make test results drift.

## Phased Delivery and Acceptance

### Milestone 1 — real offline end-to-end pipeline

Deliver a local CPython 3.12 project, hash-pinned wheelhouse, local baseline/candidate wheels, secure Docker paired execution, Go→Rust JSON comparison, plan validation, text/JSON reports, and core exit codes. Acceptance: reproducible fixture project passes under baseline and fails under candidate; Rust emits a candidate-only regression from actual container outcomes; CLI exits `1` and writes a schema-valid report with input digests. A second fixture passes both sides and exits `0` with command-level coverage stated. Invalid input and Docker failure have distinct codes. Security preflight, staged-input integrity, and timeout/cleanup tests pass. This milestone must not be described as a finished release.

### Milestone 2 — reliability and diagnostic depth

Add multiple projects, bounded concurrent scheduling, cancellation and overall/per-stage deadlines, confirmation runs, JUnit test-level comparison, partial reports, and comprehensive isolation attack fixtures. Acceptance: deterministic case-level regression fixtures, missing/zero/contradictory JUnit cases, both-fail command ambiguity, and flaky/inconclusive classification pass; no worker leaks after timeout or SIGINT; the worker cap is never exceeded; exact exit/report assertions pass in CI.

### Milestone 3 — local-first distribution and CI integration

Add verified PyPI wheel acquisition with expected digests, pinned GitHub commit acquisition, explicit network consent, CPython 3.13 runner, GitHub Actions example, and documentation/config examples. Acceptance: a pinned public GitHub downstream project can be acquired and tested against a local unpublished candidate wheel; rerunning from the populated cache works offline with identical input identities; a sample Actions workflow uploads JSON even on nonzero exit and fails on an observed regression.

### Milestone 4 — release readiness

Ship five paired CLI archives, Linux runner images, checksums, version manifest, release workflow, Apache-2.0 project files, and contributor materials. Acceptance: clean-checkout builds and full test suite pass; supported host binaries launch and validate a plan; available Linux-container hosts pass the end-to-end fixture; checksums verify; protocol/runner versions match; release artifacts are generated by CI from an immutable tag. Security review and dependency/license scans have no unresolved release blockers.

## Verification Strategy

- **Go unit tests:** strict config/schema and relative-path validation, wheel/lock selection, digesting and revalidation before mount, GitHub/PyPI URL handling, non-executing plan validation, scheduler limits, cancellation, redaction, exit precedence, atomic report writes.
- **Rust unit/property tests:** stage and JUnit normalization, matching, duplicate IDs, missing/zero/contradictory test inventories, both-fail command ambiguity, regression rules, unstable outcomes, deterministic ordering/fingerprints, bounded diagnostics, malformed protocol input.
- **Protocol compatibility:** shared JSON schema fixtures, major-version rejection, size limits, unknown minor fields, malformed/truncated stdin/stdout, engine crash and timeout behavior.
- **Docker integration:** real synthetic wheels and downstream projects for clean, candidate-only install/test failure, pre-existing failure, improvement, missing/zero JUnit cases, both-fail command ambiguity, timeout, cancellation, and cleanup. Fixture wheels are built from checked-in source with pinned tooling and their hashes verified; expected outcomes are asserted from actual executions.
- **Security tests:** attempt network access, host-secret/socket reads, forbidden writes, privilege escalation, path traversal, post-validation input replacement, output flooding, and resource exhaustion; verify fail-closed preflight, finite limits, and bounded reports.
- **CLI end to end:** invoke packaged Go+Rust pair with a real wheelhouse and Docker runner; assert JSON schema, terminal text, exit codes, and repeated-run identity.
- **Cross-platform builds:** build and launch binaries on Linux AMD64/ARM64, macOS AMD64/ARM64, and Windows AMD64 CI runners where available; validate Docker capability diagnostics when Linux containers are unavailable.
- **Release gates:** format/lint, Go race tests, Rust tests and fuzz smoke, dependency/license/secret scans, Docker integration, schema compatibility, archive manifest/checksums, and release candidate verification. Tests for earlier milestones land with those milestones.

## Risks / Trade-offs

- **Frozen non-target dependencies can reject a candidate needing new dependencies** → report the exact `pip check`/install failure and context; allow users to update the lock in a new comparison, never silently alter it mid-run.
- **Flaky downstream tests can look like regressions** → label one-run observations, offer confirmation runs, mark disagreement unstable, retain attempts.
- **Test coverage is incomplete by definition** → state exact projects and commands, never claim general compatibility.
- **Untrusted projects can attack the container boundary** → mandatory Docker restrictions, resource limits, disposable-VM guidance, explicit residual kernel/daemon risk.
- **Docker differs across hosts** → capability preflight and cross-platform CLI smoke tests; Linux-container availability is a documented runtime requirement.
- **External PyPI/GitHub content can change or disappear** → immutable project commits, verified artifact hashes, content-addressed cache, offline replay.
- **Test collection can silently shrink or disappear** → compare structured test inventories, mark missing/zero cases incomplete, and state unknown coverage for command-only runners.
- **Multi-language release pairing can drift** → versioned protocol, paired archives, manifest, compatibility tests, and immutable tags.

## Migration Plan

There is no installed product or schema to migrate. Release milestones as pre-release versions; publish a stable v1 only after milestone 4 gates pass. If a release must be withdrawn, issue a new fixed version and point documentation to the last verified version; never mutate a published tag or checksum. Preserve report/protocol major versions or publish a documented migration path when breaking them.
