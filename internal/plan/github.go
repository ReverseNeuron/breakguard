package plan

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

type projectCacheManifest struct {
	Repo          string `json:"repo"`
	Commit        string `json:"commit"`
	ArchiveSHA256 string `json:"archive_sha256"`
	ProjectSHA256 string `json:"project_sha256"`
}

func ResolveGitHub(ctx context.Context, c Config) (Config, error) {
	cacheBase, err := os.UserCacheDir()
	if err != nil {
		return c, err
	}
	client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		req.Header.Del("Authorization")
		if len(via) > 3 || req.URL.Scheme != "https" || req.URL.Hostname() != "codeload.github.com" || req.URL.User != nil {
			return errors.New("unsafe GitHub archive redirect")
		}
		return nil
	}}
	return resolveGitHub(ctx, c, filepath.Join(cacheBase, "breakguard", "projects"), "https://api.github.com", client)
}

func resolveGitHub(ctx context.Context, c Config, cacheRoot, apiBase string, client *http.Client) (Config, error) {
	for i := range c.Projects {
		p := &c.Projects[i]
		if p.GithubRepo == "" {
			continue
		}
		dir, manifest, err := acquireGitHub(ctx, cacheRoot, apiBase, p.GithubRepo, p.GithubCommit, c.AllowNetwork, client)
		if err != nil {
			return c, err
		}
		p.LocalPath = dir
		p.ExpectedSHA256 = manifest.ProjectSHA256
		p.ArchiveSHA256 = manifest.ArchiveSHA256
	}
	return c, nil
}

func acquireGitHub(ctx context.Context, cacheRoot, apiBase, repo, commit string, allowNetwork bool, client *http.Client) (string, projectCacheManifest, error) {
	if !githubRepoPattern.MatchString(repo) || !githubCommitPattern.MatchString(commit) {
		return "", projectCacheManifest{}, errors.New("GitHub source requires owner/repo and a full commit SHA")
	}
	commit = strings.ToLower(commit)
	cacheDir := filepath.Join(cacheRoot, strings.ReplaceAll(strings.ToLower(repo), "/", "-")+"-"+commit)
	source := filepath.Join(cacheDir, "source")
	manifestPath := filepath.Join(cacheDir, "manifest.json")
	if data, err := os.ReadFile(manifestPath); err == nil {
		var m projectCacheManifest
		if json.Unmarshal(data, &m) == nil && strings.EqualFold(m.Repo, repo) && m.Commit == commit && sha256Pattern.MatchString(m.ArchiveSHA256) && sha256Pattern.MatchString(m.ProjectSHA256) {
			got, err := hashTree(source)
			if err == nil && got == m.ProjectSHA256 {
				return source, m, nil
			}
		}
		return "", projectCacheManifest{}, errors.New("GitHub project cache failed integrity check")
	} else if !os.IsNotExist(err) {
		return "", projectCacheManifest{}, err
	}
	if !allowNetwork {
		return "", projectCacheManifest{}, fmt.Errorf("pinned GitHub project %s@%s is not cached; enable allow_network to acquire it", repo, commit)
	}
	metadataURL := apiBase + "/repos/" + repo + "/commits/" + commit
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metadataURL, nil)
	if err != nil {
		return "", projectCacheManifest{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		if strings.ContainsAny(token, "\r\n") {
			return "", projectCacheManifest{}, errors.New("GITHUB_TOKEN contains invalid control characters")
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", projectCacheManifest{}, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return "", projectCacheManifest{}, fmt.Errorf("GitHub commit lookup returned HTTP %d", resp.StatusCode)
	}
	var commitMetadata struct {
		SHA string `json:"sha"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&commitMetadata)
	resp.Body.Close()
	if err != nil || !strings.EqualFold(commitMetadata.SHA, commit) {
		return "", projectCacheManifest{}, errors.New("GitHub did not confirm the requested full commit")
	}
	archiveURL := apiBase + "/repos/" + repo + "/tarball/" + commit
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, archiveURL, nil)
	if err != nil {
		return "", projectCacheManifest{}, err
	}
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err = client.Do(req)
	if err != nil {
		return "", projectCacheManifest{}, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return "", projectCacheManifest{}, fmt.Errorf("GitHub archive returned HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(cacheRoot, 0700); err != nil {
		resp.Body.Close()
		return "", projectCacheManifest{}, err
	}
	tmpRoot, err := os.MkdirTemp(cacheRoot, ".project-")
	if err != nil {
		resp.Body.Close()
		return "", projectCacheManifest{}, err
	}
	defer os.RemoveAll(tmpRoot)
	tmpArchive := filepath.Join(tmpRoot, "archive.tar.gz")
	f, err := os.OpenFile(tmpArchive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		resp.Body.Close()
		return "", projectCacheManifest{}, err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxProjectBytes+1))
	resp.Body.Close()
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || n > maxProjectBytes {
		return "", projectCacheManifest{}, errors.New("GitHub archive download failed or exceeded 64 MiB")
	}
	tmpSource := filepath.Join(tmpRoot, "source")
	if err := os.Mkdir(tmpSource, 0700); err != nil {
		return "", projectCacheManifest{}, err
	}
	if err := extractGitHubArchive(tmpArchive, tmpSource); err != nil {
		return "", projectCacheManifest{}, err
	}
	projectHash, err := hashTree(tmpSource)
	if err != nil {
		return "", projectCacheManifest{}, err
	}
	m := projectCacheManifest{Repo: repo, Commit: commit, ArchiveSHA256: hex.EncodeToString(h.Sum(nil)), ProjectSHA256: projectHash}
	manifest, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(tmpRoot, "manifest.json"), manifest, 0600); err != nil {
		return "", projectCacheManifest{}, err
	}
	if err := os.Rename(tmpRoot, cacheDir); err != nil {
		return "", projectCacheManifest{}, err
	}
	return source, m, nil
}

func extractGitHubArchive(archive, destination string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var root string
	var count int
	var total int64
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		count++
		if count > 10000 {
			return errors.New("GitHub archive has too many entries")
		}
		if header.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := strings.TrimSuffix(header.Name, "/")
		if strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || path.Clean(name) != name || strings.ContainsRune(name, 0) {
			return fmt.Errorf("unsafe GitHub archive path %q", header.Name)
		}
		parts := strings.SplitN(name, "/", 2)
		if root == "" {
			root = parts[0]
		}
		if parts[0] != root || len(parts) == 1 {
			if parts[0] == root && len(parts) == 1 && header.Typeflag == tar.TypeDir {
				continue
			}
			return fmt.Errorf("GitHub archive must contain one root directory: %q outside %q", name, root)
		}
		rel := parts[1]
		if rel == ".git" || strings.HasPrefix(rel, ".git/") {
			return errors.New("GitHub archive contains .git entries")
		}
		out := filepath.Join(destination, filepath.FromSlash(rel))
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(out, 0700); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if header.Size < 0 || header.Size > maxProjectBytes-total {
				return errors.New("GitHub archive expands beyond 64 MiB")
			}
			total += header.Size
			if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
				return err
			}
			file, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, copyErr := io.CopyN(file, tr, header.Size)
			closeErr := file.Close()
			if copyErr != nil || closeErr != nil {
				return errors.New("GitHub archive file extraction failed")
			}
		default:
			return fmt.Errorf("unsupported GitHub archive member type %d", header.Typeflag)
		}
	}
	if count == 0 {
		return errors.New("GitHub archive is empty")
	}
	return nil
}
