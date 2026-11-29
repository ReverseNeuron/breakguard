# Spec Delta

## Purpose

Defines the repeatable comparison plan: the target package, two releases, downstream projects, dependency inputs, test commands, and execution target.

## ADDED Requirements

### Requirement: Baseline and candidate selection
BreakGuard SHALL accept an exact baseline package version or wheel and an exact candidate package version or local wheel for the same normalized distribution name.

#### Scenario: Unpublished candidate wheel
- **WHEN** a user supplies a valid local candidate wheel for the named distribution
- **THEN** BreakGuard uses its verified bytes without requiring publication to an index

#### Scenario: Distribution mismatch
- **WHEN** a supplied wheel names a different distribution or has no compatible tag for the target
- **THEN** BreakGuard rejects the comparison before test execution

#### Scenario: Remote release without expected digest
- **WHEN** a version is fetched from a package index without an expected SHA-256 digest for the selected wheel
- **THEN** BreakGuard rejects that input before using the downloaded artifact

### Requirement: Downstream project plan
BreakGuard SHALL accept at least one local project path or pinned GitHub repository commit and an explicit test command for each project. Commands SHALL be argument arrays, not implicit host shell scripts.

#### Scenario: Local project
- **WHEN** a user provides a local downstream project and test command
- **THEN** both sides use the same immutable snapshot of that project and the same command

#### Scenario: Mutable GitHub reference
- **WHEN** a GitHub project is given without an immutable commit identity
- **THEN** BreakGuard rejects it or resolves and records the exact commit before comparing

### Requirement: Controlled dependency context
BreakGuard SHALL hold the downstream source, Python version, test command, and non-target dependency artifacts constant between sides and record their identities. If a candidate cannot be installed into that context, the result SHALL identify the installation failure.

#### Scenario: Candidate dependency conflict
- **WHEN** baseline installation succeeds and candidate installation fails against the same pinned non-target artifacts
- **THEN** BreakGuard records a candidate-only installation failure for classification

#### Scenario: Missing pinned artifact
- **WHEN** a required non-target artifact is unavailable or fails its digest check
- **THEN** BreakGuard stops that project before test execution with an input or acquisition error

### Requirement: Stable input identity
BreakGuard SHALL compute and report cryptographic digests of local wheels, project snapshots, the pinned non-target environment, and the runner image used for each comparison.

#### Scenario: Local source changes before execution
- **WHEN** staged project or wheel bytes no longer match the validated digest before a worker starts
- **THEN** BreakGuard rejects the changed input and does not execute it

### Requirement: Network acquisition consent
BreakGuard SHALL default to local artifacts and SHALL require explicit user configuration for package-index or GitHub network acquisition.

#### Scenario: Offline default
- **WHEN** required artifacts or a GitHub checkout are not locally available and network access was not enabled
- **THEN** BreakGuard explains the missing input without making a network request

### Requirement: Plan validation
BreakGuard SHALL validate names, paths, hashes, Python target, commands, and limits before starting any downstream worker.

#### Scenario: Invalid test command
- **WHEN** a project has an empty command or an invalid argument array
- **THEN** BreakGuard returns a usage or configuration error without launching a worker

#### Scenario: Versioned configuration with unknown key
- **WHEN** a plan has an unsupported schema version or unknown field
- **THEN** BreakGuard rejects it with a field-specific diagnostic instead of silently ignoring it

### Requirement: Preflight plan inspection
BreakGuard SHALL provide a non-executing validation mode that reports the normalized plan, supported target, missing inputs, and required Docker capabilities without starting a downstream worker.

#### Scenario: Validate plan before CI
- **WHEN** a user requests plan validation
- **THEN** BreakGuard reports actionable issues and performs no project installation or tests
