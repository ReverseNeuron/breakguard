package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/breakguard/breakguard/internal/engine"
	"github.com/breakguard/breakguard/internal/plan"
	"github.com/breakguard/breakguard/internal/runner"
)

type Document struct {
	SchemaVersion string          `json:"schema_version"`
	ToolVersion   string          `json:"tool_version"`
	Project       string          `json:"project"`
	Package       string          `json:"package"`
	Python        string          `json:"python"`
	Identity      plan.Identity   `json:"identity"`
	Command       []string        `json:"command"`
	Baseline      runner.Run      `json:"baseline"`
	Candidate     runner.Run      `json:"candidate"`
	Analysis      engine.Response `json:"analysis"`
}

type ProjectResult struct {
	Project   string           `json:"project"`
	Identity  plan.Identity    `json:"identity"`
	Command   []string         `json:"command"`
	Status    string           `json:"status"`
	Baseline  *runner.Run      `json:"baseline,omitempty"`
	Candidate *runner.Run      `json:"candidate,omitempty"`
	Analysis  *engine.Response `json:"analysis,omitempty"`
	Error     string           `json:"error,omitempty"`
	Attempts  []AttemptResult  `json:"attempts,omitempty"`
}

type AttemptResult struct {
	Number    int         `json:"number"`
	Baseline  *runner.Run `json:"baseline,omitempty"`
	Candidate *runner.Run `json:"candidate,omitempty"`
	Status    string      `json:"status"`
	Error     string      `json:"error,omitempty"`
}

type BatchDocument struct {
	SchemaVersion string          `json:"schema_version"`
	ToolVersion   string          `json:"tool_version"`
	Package       string          `json:"package"`
	Python        string          `json:"python"`
	Concurrency   int             `json:"concurrency"`
	Status        string          `json:"status"`
	ExitCode      int             `json:"exit_code"`
	Projects      []ProjectResult `json:"projects"`
}

func (d BatchDocument) JSON() ([]byte, error) { return json.MarshalIndent(d, "", "  ") }

func (d Document) JSON() ([]byte, error) { return json.MarshalIndent(d, "", "  ") }

func WriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".breakguard-report-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("publish report: %w", err)
	}
	return nil
}
