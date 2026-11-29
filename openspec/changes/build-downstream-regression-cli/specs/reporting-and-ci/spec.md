# Spec Delta

## Purpose

Defines auditable terminal and JSON results and stable process behavior for local use and GitHub Actions workflows.

## ADDED Requirements

### Requirement: Versioned JSON report
BreakGuard SHALL produce a schema-versioned JSON report containing plan and artifact identities, per-project/per-side execution records, classified comparisons, coverage, limits, and tool versions.

#### Scenario: Requested JSON file
- **WHEN** a user requests a JSON output path
- **THEN** BreakGuard writes one schema-valid report atomically, including partial outcomes when available

#### Scenario: JSON stdout
- **WHEN** JSON is directed to stdout
- **THEN** stdout contains only the JSON document and diagnostics go to stderr

#### Scenario: Reproduction details
- **WHEN** a comparison completes or partially completes
- **THEN** its report contains the sanitized plan identity, source and artifact digests, runner image digest, redacted command arguments, Python target, and test coverage needed to reproduce its observed result

### Requirement: Human diagnostics
BreakGuard SHALL show a concise summary of candidate-only regressions, pre-existing failures, improvements, inconclusive work, and commands that actually ran.

#### Scenario: Candidate-only failure
- **WHEN** a downstream test fails only for the candidate
- **THEN** terminal output names the project, test or command, baseline result, candidate result, and bounded evidence

#### Scenario: Coverage gap
- **WHEN** a project has zero, missing, skipped, or unknown test-case coverage
- **THEN** terminal output identifies the gap and does not describe the project as fully verified

### Requirement: Stable exit codes
BreakGuard SHALL document distinct codes for no detected regression in a complete run, observed regression, invalid input, fatal infrastructure failure, incomplete analysis, and user cancellation.

#### Scenario: Complete clean comparison
- **WHEN** all configured checks complete without candidate-only regression
- **THEN** the CLI exits with the documented clean code

#### Scenario: Regression
- **WHEN** a complete comparison finds a candidate-only regression
- **THEN** the CLI exits with the documented regression code

#### Scenario: Incomplete without regression
- **WHEN** work is inconclusive and no regression is observed
- **THEN** the CLI exits with the documented incomplete code

#### Scenario: Fatal error after a regression
- **WHEN** a regression is observed but a fatal orchestration or cleanup error also occurs
- **THEN** the CLI exits with the infrastructure-error code and retains the regression in a partial report

### Requirement: Provenance and privacy
Reports SHALL include exact project commit or snapshot digest and package artifact digests, while omitting secrets and full host paths by default.

#### Scenario: Authenticated acquisition
- **WHEN** package or GitHub acquisition uses credentials
- **THEN** report and terminal diagnostics do not disclose them

### Requirement: GitHub Actions consumption
BreakGuard SHALL provide a supported GitHub Actions workflow example that pins tool and runner versions, uploads the JSON report, and fails the job according to documented exit semantics.

#### Scenario: Candidate regression in CI
- **WHEN** a GitHub Actions job runs BreakGuard and observes a candidate-only regression
- **THEN** the job fails and retains the report as an artifact

#### Scenario: Nonzero CLI result
- **WHEN** BreakGuard exits nonzero in the documented Actions workflow
- **THEN** report upload is still attempted before the job concludes
