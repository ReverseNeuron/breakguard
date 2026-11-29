# Spec Delta

## Purpose

Defines observable behavior when BreakGuard installs each dependency side and executes actual downstream project tests under a shared plan.

## ADDED Requirements

### Requirement: Paired isolated runs
For each downstream project, BreakGuard SHALL create separate baseline and candidate environments using the same project snapshot, target runtime, pinned non-target artifacts, test command, and limits.

#### Scenario: Paired test run
- **WHEN** both installations succeed for a valid plan
- **THEN** BreakGuard executes the configured downstream command once per side and records each outcome independently

#### Scenario: Baseline installation fails
- **WHEN** baseline installation fails
- **THEN** BreakGuard records the failure and does not present the candidate as a proven regression for that project

### Requirement: Real execution evidence
BreakGuard SHALL record installation status, command exit status, termination reason, bounded stdout and stderr, duration, and available structured test-case results from actual worker execution.

#### Scenario: Passing baseline and failing candidate
- **WHEN** the baseline test command exits successfully and the candidate command fails
- **THEN** both observed exit statuses and bounded diagnostics are available to the comparison engine

#### Scenario: Test command never runs
- **WHEN** installation fails before a test command starts
- **THEN** the outcome explicitly says the test command did not run

### Requirement: Observable test coverage
BreakGuard SHALL distinguish a test command that completed from evidence that tests were collected and executed; when structured results are configured, it SHALL record collected, passed, failed, and skipped counts for each side.

#### Scenario: Empty structured suite
- **WHEN** configured structured test output contains zero collected tests
- **THEN** BreakGuard marks the run incomplete rather than clean

#### Scenario: Command-only runner
- **WHEN** a runner provides only a successful process exit and no structured test inventory
- **THEN** BreakGuard records command success while stating that test count and per-test coverage are unknown

#### Scenario: Configured structured output missing
- **WHEN** a project requests structured test output but the file is missing or invalid after its command runs
- **THEN** BreakGuard preserves the command outcome and marks structured coverage incomplete

#### Scenario: Command and structured results disagree
- **WHEN** a test command exits successfully but valid structured results report failed tests
- **THEN** BreakGuard marks the outcome inconsistent and does not report that side as passing

### Requirement: Bounded concurrency
BreakGuard SHALL support a user-configured concurrency limit and SHALL never start more downstream workers than that limit permits.

#### Scenario: Multiple projects
- **WHEN** several projects are queued with a concurrency limit of two
- **THEN** at most two project-side workers run simultaneously

### Requirement: Timeouts and cancellation
BreakGuard SHALL enforce configurable per-stage and overall deadlines, cancel active workers on user interruption, and report affected runs as timed out or cancelled.

#### Scenario: Hung test
- **WHEN** a test exceeds its deadline
- **THEN** BreakGuard terminates its worker, records a timeout, and does not classify that test as passed

#### Scenario: User interruption
- **WHEN** the user interrupts the comparison
- **THEN** active workers are stopped, pending work is not started, and a partial report identifies cancelled work

### Requirement: Independent project outcomes
A failure in one downstream project SHALL not erase completed outcomes from other projects; the report SHALL identify each project's status.

#### Scenario: One project fails to run
- **WHEN** one project fails acquisition or execution while another completes
- **THEN** BreakGuard retains the completed project's evidence and marks the failed project separately
