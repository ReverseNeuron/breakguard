package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidConfigExit(t *testing.T) {
	if code := execute(context.Background(), []string{"compare", "--config", filepath.Join(t.TempDir(), "missing.yaml")}); code != 2 {
		t.Fatalf("want 2, got %d", code)
	}
}

func TestValidateDoesNotLaunchWorker(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "docker.log")
	script := "#!/bin/sh\necho \"$1\" >> \"$BG_TEST_DOCKER_LOG\"\ncase \"$1\" in info) case \"$3\" in *SecurityOptions*) echo '[\"name=seccomp,profile=default\"]';; *) echo linux;; esac;; image) echo sha256:1234567890;; *) exit 93;; esac\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("BG_TEST_DOCKER_LOG", log)
	config := filepath.Join("..", "..", "fixtures", "regression.yaml")
	if code := execute(context.Background(), []string{"validate", "--config", config}); code != 0 {
		t.Fatalf("want 0, got %d", code)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "info\ninfo\nimage\nimage\n" {
		t.Fatalf("unexpected Docker calls %q", got)
	}
}

func TestRedact(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "private-canary")
	got := redact("token=private private-canary /home/alice/project")
	if strings.Contains(got, "private") || strings.Contains(got, "/home/alice") {
		t.Fatalf("not redacted: %q", got)
	}
}

func TestDockerFailureExit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	config := filepath.Join("..", "..", "fixtures", "regression.yaml")
	if code := execute(context.Background(), []string{"compare", "--config", config}); code != 3 {
		t.Fatalf("want 3, got %d", code)
	}
}

func TestClassificationExitCodes(t *testing.T) {
	for classification, want := range map[string]int{"regression": 1, "no_regression_detected": 0, "inconclusive": 4, "improvement": 4} {
		if got := classificationExit(classification); got != want {
			t.Fatalf("%s: got %d, want %d", classification, got, want)
		}
	}
}
