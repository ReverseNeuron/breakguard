# Spec Delta

## Purpose

Defines mandatory containment, resource limits, acquisition boundaries, and cleanup for untrusted downstream project and package execution.

## ADDED Requirements

### Requirement: Container-only project execution
BreakGuard SHALL execute dependency installation, project build hooks, and downstream test commands only in isolated containers, never directly on the host.

#### Scenario: Malicious build hook
- **WHEN** a downstream project contains an executable build hook
- **THEN** any hook execution occurs only inside a restricted worker

### Requirement: Restricted worker privileges
Workers SHALL run without root privileges, host credentials, Docker socket access, elevated capabilities, or writable host mounts, and SHALL use a read-only root filesystem with bounded scratch space.

#### Scenario: Host access attempt
- **WHEN** a test attempts to read host credentials or the Docker socket
- **THEN** those resources are unavailable inside the worker

#### Scenario: Mandatory control unavailable
- **WHEN** the host cannot enforce a mandatory worker restriction
- **THEN** BreakGuard fails closed with an infrastructure diagnostic

### Requirement: Controlled network
Test workers SHALL have network access disabled. Network acquisition SHALL be a separate, explicitly enabled stage and SHALL not pass acquisition credentials into test workers.

#### Scenario: Test attempts network access
- **WHEN** a test attempts an outbound connection under the default policy
- **THEN** the connection is blocked and the outcome records the test's observed result

### Requirement: Resource and output bounds
BreakGuard SHALL enforce finite worker CPU, memory, process, disk/scratch, time, and captured-output limits with safe defaults; configuration SHALL not disable those bounds. Limit termination SHALL remain distinct from a test assertion failure.

#### Scenario: Resource exhaustion
- **WHEN** a worker exceeds a configured resource limit
- **THEN** it is terminated and the affected comparison is marked inconclusive

### Requirement: Safe inputs and evidence
BreakGuard SHALL reject unsafe archive paths and local-project links escaping the selected root and SHALL redact credentials and host paths from bounded diagnostics by default.

#### Scenario: Escaping symlink
- **WHEN** a local project contains a symlink that escapes its selected root
- **THEN** BreakGuard rejects the project snapshot before container execution

#### Scenario: Input changed after validation
- **WHEN** a staged input differs from its verified digest at worker launch
- **THEN** BreakGuard fails before mounting it into the worker

### Requirement: Cleanup on every outcome
BreakGuard SHALL stop and remove workers and temporary project copies after success, failure, timeout, or cancellation, while preserving the requested report.

#### Scenario: Interrupted run
- **WHEN** a run is cancelled while workers are active
- **THEN** BreakGuard stops and removes its workers and reports cancelled work

#### Scenario: Cleanup failure
- **WHEN** a worker cannot be removed after execution
- **THEN** BreakGuard reports an infrastructure failure with the affected worker identity and does not report a clean run
