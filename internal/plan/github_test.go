package plan

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func githubTestArchive(t *testing.T, name string, kind byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	content := []byte("[project]\nname='example'\n")
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(content)), Typeflag: kind}); err != nil {
		t.Fatal(err)
	}
	if kind == tar.TypeReg {
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGitHubPinnedFetchAndOfflineReplay(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "private-canary")
	commit := strings.Repeat("a", 40)
	archive := githubTestArchive(t, "owner-repo/pyproject.toml", tar.TypeReg)
	requests := 0
	missingAuth := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer private-canary" {
			missingAuth = true
		}
		if strings.Contains(r.URL.Path, "/commits/") {
			json.NewEncoder(w).Encode(map[string]string{"sha": commit})
			return
		}
		w.Write(archive)
	}))
	defer server.Close()
	cache := t.TempDir()
	source, manifest, err := acquireGitHub(context.Background(), cache, server.URL, "owner/repo", commit, true, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Commit != commit || len(manifest.ProjectSHA256) != 64 || len(manifest.ArchiveSHA256) != 64 || requests != 2 || missingAuth {
		t.Fatalf("unexpected provenance: %+v requests=%d", manifest, requests)
	}
	encoded, _ := json.Marshal(manifest)
	if strings.Contains(string(encoded), "private-canary") {
		t.Fatal("token leaked into provenance")
	}
	if _, err := os.Stat(filepath.Join(source, "pyproject.toml")); err != nil {
		t.Fatal(err)
	}
	replayed, _, err := acquireGitHub(context.Background(), cache, server.URL, "owner/repo", commit, false, server.Client())
	if err != nil || replayed != source || requests != 2 {
		t.Fatalf("offline replay: %q %v requests=%d", replayed, err, requests)
	}
	if err := os.WriteFile(filepath.Join(source, "pyproject.toml"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := acquireGitHub(context.Background(), cache, server.URL, "owner/repo", commit, false, server.Client()); err == nil {
		t.Fatal("tampered project cache was accepted")
	}
}

func TestGitHubRejectsUnsafeArchiveAndMutableReference(t *testing.T) {
	for _, name := range []string{"owner-repo/../escape", "/absolute/file", "owner-repo/link"} {
		kind := byte(tar.TypeReg)
		if strings.HasSuffix(name, "/link") {
			kind = tar.TypeSymlink
		}
		archive := githubTestArchive(t, name, kind)
		archivePath := filepath.Join(t.TempDir(), "archive.tar.gz")
		if err := os.WriteFile(archivePath, archive, 0600); err != nil {
			t.Fatal(err)
		}
		if err := extractGitHubArchive(archivePath, t.TempDir()); err == nil {
			t.Fatalf("unsafe archive entry %q accepted", name)
		}
	}
	if _, _, err := acquireGitHub(context.Background(), t.TempDir(), "https://api.github.com", "owner/repo", "main", false, http.DefaultClient); err == nil {
		t.Fatal("mutable GitHub reference was accepted")
	}
}
