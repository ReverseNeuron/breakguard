# Spec Delta

## Purpose

Defines how paired installation and downstream test evidence becomes deterministic classifications without overstating compatibility or causation.

## ADDED Requirements

### Requirement: Candidate-only failure classification
BreakGuard SHALL classify a candidate installation or test failure as an observed regression only when the corresponding baseline stage succeeded under the same plan.

#### Scenario: Candidate test failure
- **WHEN** the baseline test passes and the candidate test fails
- **THEN** the result identifies a candidate-only test regression with both outcomes as evidence

#### Scenario: Candidate installation failure
- **WHEN** baseline installation succeeds and candidate installation fails
- **THEN** the result identifies a candidate-only installation regression and states that candidate tests did not run

### Requirement: Pre-existing and improved outcomes
BreakGuard SHALL distinguish failures present in both sides from candidate improvements, and SHALL retain distinct test-case evidence when available.

#### Scenario: Both sides fail same test
- **WHEN** the same identified test case fails in both sides
- **THEN** BreakGuard classifies it as pre-existing rather than candidate-only

#### Scenario: Candidate fixes test
- **WHEN** a baseline test case fails and the same candidate test case passes
- **THEN** BreakGuard classifies the change as an improvement

#### Scenario: Both commands fail without matching cases
- **WHEN** both test commands fail but no valid matching test-case evidence identifies the same failure
- **THEN** BreakGuard marks the comparison inconclusive rather than calling it pre-existing

### Requirement: Inconclusive and unstable outcomes
BreakGuard SHALL classify timeouts, cancellation, missing test evidence, and inconsistent repeated outcomes as inconclusive rather than clean or confirmed regressions.

#### Scenario: Candidate timeout
- **WHEN** the candidate test worker times out while baseline passes
- **THEN** BreakGuard reports an inconclusive candidate outcome, not a proven test regression

#### Scenario: Flaky confirmation runs
- **WHEN** configured confirmation runs for the same side disagree
- **THEN** BreakGuard marks the affected comparison unstable and includes the observed attempts

### Requirement: Test-level comparison
BreakGuard SHALL compare structured test cases by stable project-scoped identifiers when provided and SHALL fall back to command-level status when structured cases are unavailable.

#### Scenario: JUnit evidence
- **WHEN** both sides provide valid structured test results
- **THEN** BreakGuard reports candidate-only failures by matching test identity and preserves command-level status

#### Scenario: No structured evidence
- **WHEN** structured results were not configured and the test runner provides only process exit and output
- **THEN** BreakGuard compares command-level outcomes and states that per-test attribution is unavailable

#### Scenario: Configured structured evidence unavailable
- **WHEN** structured results were configured but are missing, invalid, or inconsistent with command status
- **THEN** BreakGuard retains command-level evidence but marks the comparison incomplete

#### Scenario: Candidate omits baseline test
- **WHEN** a test-case identifier executed in the baseline is absent from otherwise valid candidate results
- **THEN** BreakGuard reports a coverage change and does not classify the missing case as passing

#### Scenario: Zero collected tests
- **WHEN** configured structured results show zero collected tests on either side
- **THEN** BreakGuard marks that comparison incomplete even if the command exits successfully

### Requirement: Deterministic comparison diagnostics
Given identical normalized outcome records and comparison policy, the Rust engine SHALL produce the same ordered classifications, rule IDs, fingerprints, and bounded diagnostics.

#### Scenario: Identical outcome records
- **WHEN** the same versioned records are compared twice
- **THEN** the engine emits byte-equivalent canonical comparison results

### Requirement: Coverage statement
BreakGuard SHALL state the configured projects and commands that ran and SHALL describe clean outcomes as no regression detected by those checks, never as proof of general compatibility.

#### Scenario: All tests pass
- **WHEN** every configured baseline and candidate test passes
- **THEN** the report says no regression was detected by the configured tests and lists their scope
