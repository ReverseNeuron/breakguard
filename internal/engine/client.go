package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"

	"github.com/breakguard/breakguard/internal/runner"
)

const Version = "1.1"

type Phase struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	ExitCode *int   `json:"exit_code"`
}
type Run struct {
	Phases []Phase       `json:"phases"`
	JUnit  *runner.JUnit `json:"junit,omitempty"`
}
type Request struct {
	ProtocolVersion string            `json:"protocol_version"`
	Project         string            `json:"project"`
	Baseline        Run               `json:"baseline"`
	Candidate       Run               `json:"candidate"`
	Attempts        []ProtocolAttempt `json:"attempts,omitempty"`
}
type ProtocolAttempt struct {
	Baseline  Run `json:"baseline"`
	Candidate Run `json:"candidate"`
}
type Attempt struct {
	Baseline  runner.Run
	Candidate runner.Run
}
type Finding struct {
	RuleID      string `json:"rule_id"`
	Severity    string `json:"severity"`
	Stage       string `json:"stage"`
	Fingerprint string `json:"fingerprint"`
	Message     string `json:"message"`
}
type Coverage struct {
	Mode      string  `json:"mode"`
	TestCount *uint64 `json:"test_count"`
	Note      string  `json:"note"`
	Passed    *uint64 `json:"passed,omitempty"`
	Failed    *uint64 `json:"failed,omitempty"`
	Skipped   *uint64 `json:"skipped,omitempty"`
}
type Response struct {
	ProtocolVersion string    `json:"protocol_version"`
	Classification  string    `json:"classification"`
	Complete        bool      `json:"complete"`
	Findings        []Finding `json:"findings"`
	Coverage        Coverage  `json:"coverage"`
}

type boundedOutput struct {
	bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	n := len(p)
	remaining := b.limit - b.Len()
	if remaining > 0 {
		if remaining > n {
			remaining = n
		}
		_, _ = b.Buffer.Write(p[:remaining])
	}
	if n > remaining {
		b.truncated = true
	}
	return n, nil
}

func convert(run runner.Run) Run {
	result := Run{Phases: make([]Phase, 0, len(run.Phases)), JUnit: run.JUnit}
	for _, p := range run.Phases {
		result.Phases = append(result.Phases, Phase{Name: p.Name, Status: p.Status, ExitCode: p.ExitCode})
	}
	return result
}

func validateRequest(req Request) error {
	if req.ProtocolVersion != Version && req.ProtocolVersion != "1.0" {
		return fmt.Errorf("unsupported protocol version %s", req.ProtocolVersion)
	}
	if req.Project == "" {
		return errors.New("project identity is empty")
	}
	runs := []Run{req.Baseline, req.Candidate}
	for _, attempt := range req.Attempts {
		runs = append(runs, attempt.Baseline, attempt.Candidate)
	}
	for _, run := range runs {
		if len(run.Phases) == 0 || len(run.Phases) > 3 {
			return errors.New("invalid phase count")
		}
		seen := map[string]bool{}
		for _, p := range run.Phases {
			if p.Name != "install" && p.Name != "pip_check" && p.Name != "test" {
				return errors.New("unknown phase")
			}
			if seen[p.Name] {
				return errors.New("duplicate phase")
			}
			seen[p.Name] = true
			if p.Status != "passed" && p.Status != "failed" && p.Status != "timeout" && p.Status != "limit" && p.Status != "not_run" {
				return errors.New("unknown phase status")
			}
		}
	}
	return nil
}

func Compare(ctx context.Context, binary, project string, baseline, candidate runner.Run) (Response, error) {
	return CompareAttempts(ctx, binary, project, []Attempt{{Baseline: baseline, Candidate: candidate}})
}

func CompareAttempts(ctx context.Context, binary, project string, attempts []Attempt) (Response, error) {
	if len(attempts) < 1 || len(attempts) > 5 {
		return Response{}, errors.New("attempt count must be between 1 and 5")
	}
	req := Request{ProtocolVersion: Version, Project: project, Baseline: convert(attempts[0].Baseline), Candidate: convert(attempts[0].Candidate)}
	if len(attempts) > 1 {
		for _, attempt := range attempts {
			req.Attempts = append(req.Attempts, ProtocolAttempt{Baseline: convert(attempt.Baseline), Candidate: convert(attempt.Candidate)})
		}
	}
	if err := validateRequest(req); err != nil {
		return Response{}, err
	}
	input, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	if len(input) > 4<<20 {
		return Response{}, errors.New("engine request exceeds 4 MiB")
	}
	cmd := exec.CommandContext(ctx, binary)
	cmd.Stdin = bytes.NewReader(input)
	stdout := &boundedOutput{limit: 4 << 20}
	stderr := &boundedOutput{limit: 64 << 10}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return Response{}, fmt.Errorf("engine failed: %s: %w", stderr.String(), err)
	}
	if stdout.truncated {
		return Response{}, errors.New("engine response exceeds 4 MiB")
	}
	dec := json.NewDecoder(&stdout.Buffer)
	dec.DisallowUnknownFields()
	var res Response
	if err := dec.Decode(&res); err != nil {
		return Response{}, fmt.Errorf("invalid engine response: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Response{}, errors.New("engine emitted extra JSON")
	}
	if res.ProtocolVersion != Version {
		return Response{}, fmt.Errorf("engine protocol mismatch: %s", res.ProtocolVersion)
	}
	switch res.Classification {
	case "regression", "no_regression_detected", "inconclusive", "improvement":
	default:
		return Response{}, errors.New("engine returned unknown classification")
	}
	return res, nil
}
