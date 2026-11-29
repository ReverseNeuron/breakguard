# Proposal

## Why

Python dependency upgrades can break consumers through removed or changed APIs, dependency resolution, runtime behavior, and packaging changes that version numbers alone do not reveal. BreakGuard will give maintainers a reproducible, evidence-backed comparison of a baseline and candidate dependency set before they ship an upgrade.

## What Changes

- Introduce an open-source `breakguard` CLI that accepts two pinned Python dependency snapshots and a declared target Python/platform environment, resolves and validates the artifacts, and compares them offline after acquisition.
- Report public API, distribution metadata, dependency graph, import, and representative runtime compatibility differences with explicit severity and confidence. Unsupported or inconclusive checks remain visible rather than being called compatible.
- Produce stable human-readable and JSON reports with provenance, evidence, and machine-readable exit codes for CI.
- Run untrusted Python packages in constrained Docker workers with explicit network and resource limits; keep the Go control plane and Rust analysis engine outside the package execution boundary.
- Publish a documented, versioned CLI/report contract, reproducible build and release process, and security and testing gates.

## Capabilities

### New Capabilities

- `snapshot-inputs`: Accept, validate, acquire, and identify the two dependency snapshots and target environment.
- `compatibility-analysis`: Compare artifacts and dependency graphs using static and optional sandboxed dynamic checks, with stated limits and deterministic findings.
- `isolated-execution`: Execute untrusted package operations in a constrained worker and preserve a fail-closed trust boundary.
- `reporting-and-ci`: Render findings, provenance, uncertainty, and stable process outcomes for humans and automation.

### Modified Capabilities

None; this repository has no existing capability specs.

## Impact

Greenfield Go CLI/orchestrator, Rust analysis library and worker protocol, Docker worker image, Python probe harness, schemas, documentation, CI, and release assets. The first release targets Linux hosts with Docker Engine and CPython 3.9–3.13. Inputs are hash-pinned requirements manifests plus an artifact source; arbitrary repository test suites and automatic source rewrites are outside the first release.
