# Spec Delta

## Purpose

Defines how BreakGuard accepts and identifies two reproducible Python dependency environments for a meaningful compatibility comparison.

## ADDED Requirements

### Requirement: Pinned snapshot contract
The CLI SHALL accept separate baseline and candidate requirements manifests whose active packages are exact-version pins with cryptographic hashes, including all transitive dependencies.

#### Scenario: Valid snapshots
- **WHEN** both manifests contain a complete set of active pinned packages with hashes for the selected target
- **THEN** BreakGuard accepts them and records their normalized package names, versions, and artifact digests

#### Scenario: Unpinned or incomplete snapshot
- **WHEN** an active requirement is unpinned, unhashed, duplicated with conflicting values, or has an unresolved transitive dependency
- **THEN** BreakGuard stops before analysis and identifies the offending requirement

### Requirement: Explicit target environment
The CLI SHALL require a supported CPython version and Linux architecture and SHALL evaluate environment markers for that target consistently on both sides.

#### Scenario: Target-specific marker
- **WHEN** a requirement marker applies only to the chosen target environment
- **THEN** BreakGuard includes it on both sides according to that environment

#### Scenario: Unsupported target
- **WHEN** a user selects an unsupported Python version or architecture
- **THEN** BreakGuard rejects the request with a usage error before acquiring artifacts

### Requirement: Verified artifact acquisition
BreakGuard SHALL verify every artifact against a manifest hash and SHALL support a local wheelhouse without network access. Network acquisition SHALL require an explicit option and SHALL never run during analysis.

#### Scenario: Offline wheelhouse
- **WHEN** all required matching wheels exist in the supplied wheelhouse with valid hashes
- **THEN** BreakGuard completes acquisition without network access

#### Scenario: Hash mismatch
- **WHEN** an acquired artifact differs from every declared hash
- **THEN** BreakGuard rejects the artifact and aborts the comparison

#### Scenario: Source distribution only
- **WHEN** a required package has no compatible wheel for the target
- **THEN** BreakGuard reports that the snapshot is unsupported instead of building a source distribution

### Requirement: Snapshot provenance
BreakGuard SHALL assign each resolved snapshot a stable digest over the target, normalized manifest, and verified artifact digests and include this identity in reports.

#### Scenario: Repeated comparison
- **WHEN** the same manifests and artifacts are analyzed for the same target
- **THEN** the resulting snapshot digests are identical
