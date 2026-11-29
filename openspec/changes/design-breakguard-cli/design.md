# Design

## Context

This is a greenfield OpenSpec repository with no application code or existing capability contracts. See [proposal.md](proposal.md) for motivation and the four delta specs for externally observable behavior. The first release runs on Linux with Docker Engine and targets CPython 3.9–3.13 on Linux x86_64 or aarch64. It compares wheel-based, hash-pinned snapshots; Python packaging and dynamic APIs make a universal proof of compatibility impossible.

## Goals / Non-Goals

**Goals:**

- Give CI a reproducible answer with traceable evidence, stable JSON, and explicit incomplete coverage.
- Keep package code and installation effects away from the host and offline analysis workers.
- Separate orchestration, static analysis, and dynamic probing so each can be tested and versioned independently.
- Ship verifiable open-source binaries, worker images, schemas, and documentation.

**Non-Goals:**

- Prove semantic equivalence of arbitrary Python behavior or execute an application's full test suite.
- Build source distributions, resolve unpinned dependency ranges, or support Windows/macOS targets in v1.
- Automatically modify requirements, lockfiles, or application source.

## Decisions

### 1. Go control plane, Rust static engine, Python probes in Docker

The Go CLI owns argument parsing, manifest normalization, acquisition scheduling, Docker lifecycle, policy, and report assembly. A Rust subprocess performs bounded wheel/metadata/AST analysis and emits a versioned length-framed JSON protocol; it never imports package code. A small pinned Python probe harness runs in target-version Docker images for imports and `inspect.signature`. The Go/Rust boundary uses a process protocol rather than cgo/FFI to isolate crashes and keep independent builds. Alternatives considered: all-Go parsing would duplicate Python syntax support; all-Rust orchestration would make Docker and CLI integration less straightforward; embedding Python in the host violates the trust boundary.

```text
requirements + target -> Go CLI -> verified wheel cache -> Rust static engine
                            |                    |                |
                            |                    v                v
                            +--------------> Docker probes -> normalized findings
                                                           |
                                                           v
                                                   text / JSON + exit code
```

### 2. Reproducible snapshots and two-stage acquisition

V1 input is two pip-compatible requirements files with exact `==` pins and `--hash` for every active direct and transitive requirement. Direct URLs, editable installs, VCS requirements, untrusted index directives in files, and sdists are rejected. The CLI requires `--python` and `--arch`; target markers are evaluated from a fixed environment table. The default source is a local `--wheelhouse`. An explicit `--allow-network` enables a separate acquisition phase with configured package indexes and narrowly scoped credentials. Acquisition may access the network; analysis/probe containers cannot. Every selected wheel must match a declared SHA-256 digest, wheel tag, package identity, and the target. Snapshot digest uses canonical target, normalized requirements, and sorted wheel digests. Alternatives: accepting ordinary requirements would silently introduce resolver drift; building sdists would execute arbitrary build code and reduce reproducibility.

The acquisition phase must never mount the Docker socket or analysis credentials inside a worker. Downloaded files are treated as untrusted until verified. The cache is content addressed, immutable after verification, and scoped by digest rather than package name.

### 3. Layered compatibility rules with honest coverage

Rust reads `METADATA`, `WHEEL`, `RECORD`, entry points, and Python source/stubs from verified wheels; it validates archive paths and decompression bounds. It computes dependency graph and packaging deltas, then extracts public modules and symbols (`__all__` where statically known, otherwise non-underscore names) and parseable signatures. A rule catalog gives each finding a stable ID, severity, confidence, subject, evidence pair, and fingerprint. A removed symbol or newly required parameter is a high-confidence breaking signal; a changed declared dependency is evidence of risk, not automatically a runtime break. Parsing gaps, dynamic exports, extension modules, and decorators create explicit skipped/inconclusive coverage.

Optional `--dynamic` installs each snapshot in a separate no-network worker from verified wheels with dependency resolution disabled, then imports discovered top-level modules and inspects selected signatures. It never invokes arbitrary application callables. Import success in baseline and failure in candidate is a breaking signal; symmetric failures and timeouts are inconclusive. Results are normalized so timestamps, temp paths, and incidental ordering do not change static fingerprints. Alternatives: default dynamic execution creates cost and side effects for all users; AST-only analysis misses import regressions.

### 4. Explicit worker security boundary

Go creates workers with `--network none`, non-root user, read-only root filesystem, `no-new-privileges`, dropped capabilities, seccomp profile, bounded tmpfs, pids, CPU, memory, output, and wall-clock limits. It mounts verified wheels read-only and a scratch tmpfs writable. The Docker daemon remains outside workers; package code never receives the socket, host home, environment secrets, or host paths. Mandatory control failure aborts the affected run. An attacker controlling a wheel may execute code inside a dynamic worker, exhaust allocated resources, or exploit a container/kernel vulnerability; the host Docker daemon and kernel remain trusted. For high-assurance deployments, document running on a disposable VM and using a rootless daemon where available. Alternatives: a host virtualenv cannot provide this boundary; relying only on Docker defaults leaves broad privileges and network access.

Archive processing rejects traversal, links, duplicate conflicting members, invalid encodings, oversized member counts, and expansion ratios. Protocol messages and captured stderr have size caps. Logs and reports redact index credentials, configured secret values, control characters, and absolute host paths. No package output is treated as instructions.

### 5. Versioned report and exit policy

The JSON document has `schema_version`, run status, target, snapshot digests, tool/ruleset versions, checks with coverage states, and sorted findings. Schema v1 uses additive minor changes and a major bump for incompatible changes. Text output summarizes the same data. Exit codes: `0` complete with no threshold finding; `1` threshold finding; `2` invalid usage/input; `3` fatal acquisition, worker, or analysis error; `4` incomplete analysis with no threshold finding. Fatal errors take precedence over findings; a threshold finding takes precedence over nonfatal incomplete checks, while the report still says incomplete. `--fail-on` controls threshold and defaults to `high`. JSON output is written atomically to a requested path, or alone to stdout. Alternatives: a single nonzero code would force CI to parse text and blur invalid inputs with breakage.

### 6. Build, release, and compatibility discipline

Use a Go module for CLI/orchestrator and a Cargo workspace for analyzer/protocol, with a pinned Python harness and versioned worker image tags. Pin language toolchains and dependency lockfiles; publish multi-architecture OCI images by digest and Linux release archives with checksums, SBOMs, signatures, and provenance. The CLI verifies protocol and worker-image compatibility before analysis. Public JSON schema and fixture corpus are release artifacts. This introduces a larger build matrix than a single-language CLI but keeps the security boundary and target-runtime checks explicit.

## Security and Testing Strategy

- **Threat model:** untrusted manifests, indexes, wheels, archive contents, package stdout/stderr, and dynamic package code; trusted host OS, Docker daemon, BreakGuard releases, and explicitly configured acquisition credentials. Treat malformed metadata as adversarial input.
- **Unit/property/fuzz:** manifest parser and marker evaluation, wheel validation/extraction, metadata/AST parsing, rule classification, fingerprint stability, redaction, protocol framing, and report schema. Use fuzz corpora for ZIP and metadata parsers; enforce parser and allocation bounds.
- **Integration:** build synthetic baseline/candidate wheels for removals, signatures, entry points, markers, resolver failures, extension modules, dynamic exports, import regressions, timeout, resource exhaustion, and partial coverage. Assert exact findings, evidence, and exit codes.
- **Isolation:** integration tests inspect Docker configuration and attempt network access, writes outside scratch, privilege escalation, socket/secret reads, and oversized output. Tests must show fail-closed behavior when a mandatory Docker control is unavailable.
- **Reproducibility and release:** golden JSON fixtures across runs/paths, cross-language protocol compatibility, supported Python/architecture matrix, clean rebuild comparison, dependency and image vulnerability scans, SBOM/signature verification, and a release candidate end-to-end CI exercise.
- **Gates:** formatting/linting, Go/Rust unit and race/sanitizer checks where supported, fuzz smoke runs, integration/isolation suite, schema validation, license and dependency review, vulnerability scan, and signed release verification.

## Risks / Trade-offs

- **Static API inference can overstate or miss compatibility** → narrow rule semantics, confidence labels, dynamic cross-checks, fixture corpus, and visible incomplete coverage.
- **Importing packages may have side effects or attempt escape** → opt-in mode, hardened no-network workers, limits, and fail-closed checks; document residual kernel/container risk.
- **Python packaging semantics and wheel tags can drift** → pin target tables and packaging fixtures, test against supported interpreter matrix, and version the ruleset.
- **Docker availability and multi-architecture execution vary** → preflight capabilities, require matching worker image architecture, and return infrastructure errors with actionable diagnostics.
- **Protocol and schema evolution can break consumers** → explicit versions, compatibility tests, and major-version changes for incompatible report changes.

## Migration Plan

There is no installed product to migrate. Implement behind the initial v1 contract, publish pre-release builds for fixture and CI validation, then tag the first stable release with signed artifacts and pinned worker image digests. If a release must be rolled back, republish documentation pointing to the last verified version; do not reuse or mutate an existing tag or image digest. Preserve older JSON schemas for supported major releases or provide a documented schema transition.
