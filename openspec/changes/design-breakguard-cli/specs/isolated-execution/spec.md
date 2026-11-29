# Spec Delta

## Purpose

Defines the isolation and failure behavior for processing untrusted Python distributions and running optional package code.

## ADDED Requirements

### Requirement: Untrusted execution boundary
BreakGuard SHALL execute package installation and all dynamic package probes only in isolated workers, never in the CLI host process. Analysis workers SHALL have no network access, no host credentials, and only read-only access to verified input artifacts.

#### Scenario: Dynamic probe
- **WHEN** dynamic analysis is enabled for a candidate wheel
- **THEN** its package code runs only inside a worker with network disabled and without host credentials

#### Scenario: Isolation unavailable
- **WHEN** required worker isolation cannot be established
- **THEN** BreakGuard aborts the affected analysis and reports an infrastructure error

### Requirement: Worker restrictions
Workers SHALL use a non-root identity, restricted privileges and system calls, a read-only root filesystem, bounded writable scratch space, and explicit CPU, memory, process, and time limits.

#### Scenario: Resource exhaustion
- **WHEN** package code exceeds a configured limit
- **THEN** the worker is terminated and the affected check is recorded as inconclusive

### Requirement: Artifact and output safety
BreakGuard SHALL reject unsafe archive paths and oversized decompressed inputs before use, and SHALL bound worker output while sanitizing secrets and control characters in reportable evidence.

#### Scenario: Path traversal in wheel
- **WHEN** an archive member escapes the extraction root or uses an unsafe link
- **THEN** BreakGuard rejects the artifact before installing or probing it

#### Scenario: Excessive worker output
- **WHEN** a worker emits more output than the configured cap
- **THEN** BreakGuard truncates captured output, records that truncation, and keeps the report parseable

### Requirement: No privilege escalation option
The CLI SHALL not provide an option that silently disables mandatory isolation controls for dynamic execution.

#### Scenario: Unsupported host configuration
- **WHEN** the host cannot enforce a mandatory isolation control
- **THEN** BreakGuard fails with a clear infrastructure diagnostic rather than running the probe with weaker settings
