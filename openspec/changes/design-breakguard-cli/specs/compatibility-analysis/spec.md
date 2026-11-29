# Spec Delta

## Purpose

Defines the compatibility signals BreakGuard compares between verified dependency snapshots and how it represents evidence and uncertainty.

## ADDED Requirements

### Requirement: Package and dependency changes
BreakGuard SHALL compare normalized distributions, versions, declared dependencies, Python compatibility, and installed entry points across the two snapshots.

#### Scenario: Removed dependency or entry point
- **WHEN** a distribution or entry point present in the baseline is absent from the candidate
- **THEN** the report contains a finding identifying the removed item and both source artifacts

#### Scenario: Changed dependency constraint
- **WHEN** a candidate distribution changes an active dependency constraint
- **THEN** the report records the old and new constraints and whether the candidate graph satisfies them

### Requirement: Public Python API comparison
BreakGuard SHALL compare statically discoverable public modules, symbols, and callable signatures from installed wheels and identify removals or incompatible signature changes.

#### Scenario: Removed symbol
- **WHEN** a public symbol in a baseline module cannot be found in the candidate module
- **THEN** BreakGuard emits a breaking API finding with the symbol path and evidence

#### Scenario: Callable loses accepted argument
- **WHEN** a baseline callable accepts an argument that its candidate counterpart rejects
- **THEN** BreakGuard emits a breaking signature finding

#### Scenario: Dynamic API
- **WHEN** a public API is generated dynamically and cannot be determined by static inspection
- **THEN** BreakGuard marks that check inconclusive and does not claim compatibility for it

### Requirement: Sandboxed import and smoke checks
BreakGuard SHALL provide an opt-in dynamic mode that imports discoverable top-level modules and probes selected callable signatures in isolated baseline and candidate environments. It SHALL report probe failures and timeouts separately from proven incompatibilities.

#### Scenario: Candidate import regression
- **WHEN** a baseline module imports successfully but the candidate module fails under the same target and limits
- **THEN** BreakGuard emits a breaking runtime finding with sanitized exception evidence

#### Scenario: Probe timeout
- **WHEN** a probe exceeds its time or resource limit
- **THEN** BreakGuard marks that probe inconclusive and records the limit reached

### Requirement: Finding classification and stability
Each finding SHALL have a stable rule identifier, subject, severity, confidence, baseline and candidate evidence, and a deterministic fingerprint; findings SHALL be sorted deterministically.

#### Scenario: Identical inputs
- **WHEN** the same snapshots and check configuration are compared repeatedly
- **THEN** static findings and fingerprints are identical regardless of run location

#### Scenario: Ambiguous evidence
- **WHEN** available evidence does not establish a breaking change
- **THEN** BreakGuard uses an inconclusive classification instead of a breaking classification

### Requirement: Analysis completeness
BreakGuard SHALL record which checks ran, were skipped, failed, or were inconclusive, and SHALL never turn a failed check into a clean result.

#### Scenario: Analyzer failure
- **WHEN** an analyzer cannot inspect an artifact
- **THEN** the report names the affected check and artifact and marks analysis incomplete
