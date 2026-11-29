# Spec Delta

## Purpose

Defines stable, auditable results for developers and CI systems, including findings, coverage, provenance, and process outcomes.

## ADDED Requirements

### Requirement: Human and machine reports
BreakGuard SHALL emit a readable terminal summary and a versioned JSON report containing target, snapshot identities, tool and ruleset versions, findings, check coverage, and run status.

#### Scenario: JSON requested
- **WHEN** a user requests JSON output for a completed comparison
- **THEN** BreakGuard writes one schema-valid report with deterministic ordering and no terminal decoration

#### Scenario: No findings with incomplete checks
- **WHEN** no break is detected but at least one required check failed or was inconclusive
- **THEN** the report visibly states incomplete coverage and does not state that the candidate is compatible

### Requirement: CI exit contract
The CLI SHALL use distinct process exit codes for complete clean analysis, findings at or above the configured severity threshold, invalid input, infrastructure or analysis failure, and incomplete analysis without threshold findings.

#### Scenario: Threshold finding
- **WHEN** a completed analysis contains a finding at or above the selected threshold
- **THEN** the process exits with the documented breaking-change code

#### Scenario: Invalid manifest
- **WHEN** a manifest violates the snapshot contract
- **THEN** the process exits with the documented input-error code

#### Scenario: Inconclusive result
- **WHEN** analysis is incomplete and no threshold finding exists
- **THEN** the process exits with the documented incomplete-analysis code

### Requirement: Evidence and privacy
Reports SHALL reference artifact digests and bounded, sanitized evidence; they SHALL not include package-index credentials, environment secrets, or full host paths by default.

#### Scenario: Credential-bearing source URL
- **WHEN** artifact acquisition uses an authenticated source
- **THEN** reports and terminal diagnostics omit authentication material

### Requirement: Stable public contract
The CLI SHALL document supported flags and exit codes, and the JSON report SHALL carry a schema version whose incompatible changes require a major version increment.

#### Scenario: Unknown report major version
- **WHEN** a consumer sees an unsupported report major version
- **THEN** it can reject the report without interpreting fields ambiguously
