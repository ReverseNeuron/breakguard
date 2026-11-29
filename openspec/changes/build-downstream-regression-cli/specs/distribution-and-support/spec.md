# Spec Delta

## Purpose

Defines how users obtain compatible, verifiable BreakGuard releases and understand the supported CLI and Docker execution environments.

## ADDED Requirements

### Requirement: Supported CLI archives
Each stable release SHALL publish Go and Rust executables together for Linux AMD64, Linux ARM64, macOS AMD64, macOS ARM64, and Windows AMD64.

#### Scenario: Release archive
- **WHEN** a user downloads an archive for a supported platform
- **THEN** it contains compatible `breakguard` and Rust engine executables with matching protocol versions

#### Scenario: Platform smoke verification
- **WHEN** a platform archive is selected for publication
- **THEN** CI has launched both packaged executables on that platform or a documented equivalent test environment

### Requirement: Verifiable versioned release
Each release SHALL have an immutable version tag, SHA-256 checksums, and a documented way to verify archive integrity and runner-image identity.

#### Scenario: Checksum verification
- **WHEN** a user hashes a downloaded release archive
- **THEN** the digest matches its published checksum

### Requirement: Docker runtime availability
The CLI SHALL detect whether a compatible Linux-container Docker runtime and worker image are available before starting downstream execution and SHALL report unsupported configurations clearly.

#### Scenario: Docker unavailable
- **WHEN** a user runs a comparison without a compatible Docker runtime
- **THEN** BreakGuard returns an infrastructure error before executing project code

### Requirement: Open-source project documentation
The repository SHALL publish Apache-2.0 licensing, truthful product status, setup and usage instructions, architecture and configuration references, contributor and security guidance, a code of conduct, changelog, examples, and issue and pull request templates.

#### Scenario: New contributor
- **WHEN** a contributor follows the documented development setup from a clean checkout
- **THEN** they can build both executables and run the documented local verification commands
