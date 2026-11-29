package runner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/breakguard/breakguard/internal/plan"
)

func TestDockerRunArgsMandatoryIsolation(t *testing.T) {
	cfg := plan.Config{Limits: plan.Limits{PIDs: 64, MemoryMB: 512, ScratchMB: 256, TimeoutSeconds: 60, OutputBytes: 65536}}
	staged := plan.Staged{Project: "/stage/project", Wheels: "/stage/wheels", Lock: "/stage/requirements.lock", Command: "/stage/command.json"}
	args := dockerRunArgs(cfg, staged, "/stage/baseline/demo.whl", "breakguard-123", "sha256:abc", 1000, 1000)
	for _, pair := range [][2]string{
		{"--network", "none"}, {"--cap-drop", "ALL"}, {"--security-opt", "no-new-privileges"},
		{"--pids-limit", "64"}, {"--memory", "512m"}, {"--cpus", "1"}, {"--user", "1000:1000"},
		{"--tmpfs", "/scratch:rw,nosuid,nodev,exec,size=256m,mode=1777"},
	} {
		found := false
		for i := 0; i+1 < len(args); i++ {
			if args[i] == pair[0] && args[i+1] == pair[1] {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing %q %q in %#v", pair[0], pair[1], args)
		}
	}
	for _, option := range []string{"--rm", "--read-only"} {
		if !slices.Contains(args, option) {
			t.Fatalf("missing %s", option)
		}
	}
	if args[len(args)-1] != "sha256:abc" {
		t.Fatal("worker must use inspected image ID")
	}
	var mounts []string
	for i, arg := range args {
		if arg == "--mount" {
			mounts = append(mounts, args[i+1])
		}
	}
	if len(mounts) != 5 {
		t.Fatalf("got %d mounts", len(mounts))
	}
	for _, mount := range mounts {
		if !strings.Contains(mount, ",readonly") || strings.Contains(mount, "docker.sock") {
			t.Fatalf("unsafe mount %q", mount)
		}
	}
}

func TestAcquisitionTokenNotPassedToDocker(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "private-canary")
	cmd := dockerCommand(context.Background(), "run", "--network", "none", "runner")
	for _, value := range append(cmd.Env, cmd.Args...) {
		if strings.Contains(value, "private-canary") || strings.HasPrefix(value, "GITHUB_TOKEN=") {
			t.Fatal("GitHub acquisition token reached Docker")
		}
	}
}

func TestPairedDockerArgsDifferOnlyByTarget(t *testing.T) {
	cfg := plan.Config{Limits: plan.Limits{PIDs: 64, MemoryMB: 512, ScratchMB: 256, TimeoutSeconds: 60, OutputBytes: 65536}}
	staged := plan.Staged{Project: "/stage/project", Wheels: "/stage/wheels", Lock: "/stage/requirements.lock", Command: "/stage/command.json"}
	baseline := dockerRunArgs(cfg, staged, "/stage/baseline/demo-1.whl", "breakguard-pair", "sha256:abc", 1000, 1000)
	candidate := dockerRunArgs(cfg, staged, "/stage/candidate/demo-2.whl", "breakguard-pair", "sha256:abc", 1000, 1000)
	if len(baseline) != len(candidate) {
		t.Fatal("paired runs have different argument counts")
	}
	var changes int
	for i := range baseline {
		if baseline[i] == candidate[i] {
			continue
		}
		changes++
		if i == 0 || (baseline[i-1] != "--mount" && baseline[i-1] != "--env") {
			t.Fatalf("unexpected paired difference at %d: %q != %q", i, baseline[i], candidate[i])
		}
		if baseline[i-1] == "--mount" && (!strings.Contains(baseline[i], "dst=/input/target") || !strings.Contains(candidate[i], "dst=/input/target")) {
			t.Fatalf("unexpected mount difference: %q != %q", baseline[i], candidate[i])
		}
		if baseline[i-1] == "--env" && (!strings.HasPrefix(baseline[i], "BG_TARGET_WHEEL=") || !strings.HasPrefix(candidate[i], "BG_TARGET_WHEEL=")) {
			t.Fatalf("unexpected environment difference: %q != %q", baseline[i], candidate[i])
		}
	}
	if changes != 2 {
		t.Fatalf("want only target mount and wheel name to differ, got %d changes", changes)
	}
}

func TestPreflightFailsClosedWithoutSeccomp(t *testing.T) {
	for _, security := range []string{"[]", `["name=seccomp,profile=unconfined"]`, "invalid-json"} {
		t.Run(security, func(t *testing.T) {
			dir := t.TempDir()
			script := "#!/bin/sh\ncase \"$1\" in info) case \"$3\" in *SecurityOptions*) printf '%s\\n' \"$BG_TEST_SECURITY_OPTIONS\";; *) echo linux;; esac;; image) echo sha256:123;; esac\n"
			if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("BG_TEST_SECURITY_OPTIONS", security)
			if _, err := Preflight(context.Background(), "runner:dev"); err == nil {
				t.Fatal("expected seccomp preflight failure")
			}
		})
	}
}

func TestBoundedBuffer(t *testing.T) {
	var buffer boundedBuffer
	buffer.cap = 3
	if n, err := buffer.Write([]byte("abc")); err != nil || n != 3 || buffer.truncated {
		t.Fatalf("exact limit: n=%d err=%v truncated=%v", n, err, buffer.truncated)
	}
	if n, err := buffer.Write([]byte("de")); err != nil || n != 2 || !buffer.truncated || string(buffer.Bytes()) != "abc" {
		t.Fatalf("over limit: n=%d err=%v truncated=%v data=%q", n, err, buffer.truncated, buffer.Bytes())
	}
}

func TestDiagnosticIsBounded(t *testing.T) {
	value := diagnostic([]byte(strings.Repeat("x", 100000)))
	if len(value) > 4200 || !strings.HasSuffix(value, "[truncated]") {
		t.Fatalf("unbounded diagnostic length %d", len(value))
	}
}
