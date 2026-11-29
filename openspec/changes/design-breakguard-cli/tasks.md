# Tasks

## 1. Project and contract foundation

- [ ] 1.1 Create Go module, Cargo workspace, Python probe package, Docker build context, pinned toolchain files, and repository license/contribution files; verify a clean checkout builds both binaries and the worker image.
- [ ] 1.2 Define versioned Go↔Rust protocol and JSON report schema with fixture examples; verify both language bindings round-trip fixtures and reject unsupported protocol/schema majors.
- [ ] 1.3 Implement CLI flags and documented exit-code constants for `compare`, target, inputs, acquisition, output, dynamic mode, and severity threshold; verify help text and argument-validation tests.

## 2. Snapshot inputs and acquisition

- [ ] 2.1 Parse and normalize hash-pinned requirements, target markers, and duplicate constraints; verify unit/property tests for valid, invalid, and target-specific manifests.
- [ ] 2.2 Implement supported CPython/Linux target and wheel-tag selection; verify a matrix of CPython 3.9–3.13 and x86_64/aarch64 fixtures, including unsupported-target errors.
- [ ] 2.3 Build local wheelhouse acquisition with SHA-256, package identity, and artifact compatibility checks; verify hash mismatch, missing wheel, and sdist-only integration cases.
- [ ] 2.4 Add explicit network acquisition with isolated credential handling, no implicit index directives, and immutable content-addressed cache; verify network is absent by default and credentials are redacted in errors.
- [ ] 2.5 Validate the installed dependency closure and compute canonical snapshot digests; verify missing transitive pins fail and repeated runs produce identical digests.
- [ ] 2.6 Document manifest format, acquisition modes, supported targets, and offline examples; verify every example against fixture wheelhouses.

## 3. Rust static analysis and rules

- [ ] 3.1 Implement bounded wheel ZIP inspection and safe extraction metadata checks; verify traversal, symlink, duplicate entry, encoding, size, and expansion-ratio tests plus a fuzz smoke run.
- [ ] 3.2 Parse distribution metadata, dependency constraints, Python requirements, and entry points; verify synthetic wheel pairs produce expected graph and packaging deltas.
- [ ] 3.3 Extract statically discoverable public modules, exports, and signatures from `.py` and `.pyi`; verify fixtures for `__all__`, underscore names, decorators, extension modules, syntax gaps, and dynamic exports.
- [ ] 3.4 Implement stable rules, severity/confidence, evidence, coverage states, and fingerprints for package, graph, entry-point, symbol, and signature changes; verify golden findings and location-independent ordering.
- [ ] 3.5 Expose the bounded Rust protocol service and integrate it with Go orchestration; verify protocol failure, crash, timeout, malformed response, and version mismatch handling.
- [ ] 3.6 Document rule semantics and known static-analysis limits; verify docs examples against golden report fixtures.

## 4. Docker isolation and optional probes

- [ ] 4.1 Build pinned CPython worker images and a probe harness that imports modules and inspects signatures without calling application functions; verify baseline/candidate import and signature fixtures across supported Python versions.
- [ ] 4.2 Implement Docker capability preflight and worker launch with no network, non-root user, read-only root, dropped capabilities, seccomp, no-new-privileges, bounded tmpfs, and CPU/memory/pid/time limits; verify the configured controls and fail-closed paths.
- [ ] 4.3 Install each snapshot only inside its own no-network worker from read-only verified wheels and collect bounded probe output; verify cross-snapshot isolation and absence of host credentials/socket mounts.
- [ ] 4.4 Classify import regressions, symmetric failures, timeouts, resource kills, and truncated output without claiming false compatibility; verify exact dynamic finding and coverage fixtures.
- [ ] 4.5 Add isolation attack tests for network, forbidden filesystem writes, privilege escalation, socket/secret access, and output flooding; verify each attempt is blocked or yields a bounded inconclusive result.
- [ ] 4.6 Document Docker trust assumptions, residual container risk, resource defaults, and high-assurance deployment guidance; verify documented invocations in an integration environment.

## 5. Reports and CI behavior

- [ ] 5.1 Assemble versioned JSON and readable text reports with provenance, sorted findings, check coverage, and sanitized bounded evidence; verify schema validation and golden outputs across different host paths.
- [ ] 5.2 Implement atomic file output, JSON-only stdout, severity threshold, and exit precedence `0/1/2/3/4`; verify end-to-end cases for clean, breaking, invalid, fatal, and incomplete runs.
- [ ] 5.3 Document JSON fields, schema evolution, CLI examples, exit codes, and CI recipes; verify a sample CI job consumes the JSON and exit status correctly.

## 6. Release validation

- [ ] 6.1 Add CI gates for formatting, lint, Go/Rust tests, race/sanitizer checks where supported, fuzz smoke, protocol/schema checks, and wheel/Docker integration; verify the full pipeline passes on a clean checkout.
- [ ] 6.2 Add dependency, license, container vulnerability, and secret scans with reviewable policy; verify a known-vulnerable fixture triggers the expected gate.
- [ ] 6.3 Produce reproducible Linux release archives and multi-architecture worker images with checksums, SBOMs, signatures, and provenance; verify signature/SBOM checks and compare clean rebuild outputs.
- [ ] 6.4 Run a release-candidate matrix across supported Python versions and architectures, including offline and dynamic modes; verify reports, exit codes, and isolation controls before tagging v1.

## Workflow follow-up

- Review the completed implementation against these specs, then archive this OpenSpec change through the archive workflow.
