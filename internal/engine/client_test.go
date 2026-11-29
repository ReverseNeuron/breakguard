package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/breakguard/breakguard/internal/runner"
)

func TestSharedProtocolFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "protocol-request-valid.json"))
	if err != nil {
		t.Fatal(err)
	}
	var req Request
	if err := json.Unmarshal(data, &req); err != nil {
		t.Fatal(err)
	}
	if req.ProtocolVersion != "1.0" || req.Candidate.Phases[2].Status != "failed" {
		t.Fatalf("unexpected fixture: %+v", req)
	}
	if err := validateRequest(req); err != nil {
		t.Fatal(err)
	}
	invalidData, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "protocol-request-invalid.json"))
	if err != nil {
		t.Fatal(err)
	}
	var invalid Request
	if err := json.Unmarshal(invalidData, &invalid); err != nil {
		t.Fatal(err)
	}
	if err := validateRequest(invalid); err == nil {
		t.Fatal("invalid protocol fixture accepted")
	}
}

func TestEngineRejectsMissingExecutable(t *testing.T) {
	_, err := Compare(context.Background(), filepath.Join(t.TempDir(), "missing-engine"), "fixture", runner.Run{}, runner.Run{})
	if err == nil {
		t.Fatal("missing engine accepted")
	}
}

func TestEngineCrashAndVersionMismatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is Unix only")
	}
	dir := t.TempDir()
	for name, body := range map[string]string{
		"crash":    "#!/bin/sh\nexit 7\n",
		"mismatch": "#!/bin/sh\necho '{\"protocol_version\":\"2.0\",\"classification\":\"no_regression_detected\",\"complete\":true,\"findings\":[],\"coverage\":{\"mode\":\"command\",\"test_count\":null,\"note\":\"unknown\"}}'\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		_, err := Compare(context.Background(), path, "fixture", runner.Run{Phases: []runner.Phase{{Name: "test", Status: "passed"}}}, runner.Run{Phases: []runner.Phase{{Name: "test", Status: "passed"}}})
		if err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
