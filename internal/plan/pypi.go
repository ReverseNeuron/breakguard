package plan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type pypiRelease struct {
	URLs []struct {
		Filename    string `json:"filename"`
		PackageType string `json:"packagetype"`
		URL         string `json:"url"`
		Size        int64  `json:"size"`
		Digests     struct {
			SHA256 string `json:"sha256"`
		} `json:"digests"`
	} `json:"urls"`
}

// ResolvePyPI converts digest-pinned PyPI inputs into local, verified cache files.
// A cache hit never contacts PyPI; a miss needs allow_network in the plan.
func ResolvePyPI(ctx context.Context, c Config) (Config, error) {
	cacheBase, err := os.UserCacheDir()
	if err != nil {
		return c, err
	}
	return resolvePyPI(ctx, c, filepath.Join(cacheBase, "breakguard", "wheels"), "https://pypi.org")
}

func resolvePyPI(ctx context.Context, c Config, cacheRoot, indexBase string) (Config, error) {
	for _, side := range []struct {
		input    **PyPIWheel
		path     *string
		expected *string
	}{
		{&c.BaselinePyPI, &c.Baseline, &c.BaselineExpectedSHA256},
		{&c.CandidatePyPI, &c.Candidate, &c.CandidateExpectedSHA256},
	} {
		if *side.input == nil {
			continue
		}
		remote := **side.input
		file, err := acquirePyPI(ctx, cacheRoot, indexBase, c.Package, c.Python, remote, c.AllowNetwork)
		if err != nil {
			return c, err
		}
		*side.path = file
		*side.expected = strings.ToLower(remote.SHA256)
		*side.input = nil
	}
	return c, nil
}

func acquirePyPI(ctx context.Context, cacheRoot, indexBase, pkg, python string, spec PyPIWheel, allowNetwork bool) (string, error) {
	client := &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || req.URL.Scheme != "https" || req.URL.Hostname() != "files.pythonhosted.org" {
			return errors.New("unsafe PyPI redirect")
		}
		return nil
	}}
	return acquirePyPIWithClient(ctx, cacheRoot, indexBase, "files.pythonhosted.org", pkg, python, spec, allowNetwork, client)
}

func acquirePyPIWithClient(ctx context.Context, cacheRoot, indexBase, artifactHost, pkg, python string, spec PyPIWheel, allowNetwork bool, client *http.Client) (string, error) {
	if !sha256Pattern.MatchString(spec.SHA256) || spec.Version == "" {
		return "", errors.New("PyPI input requires exact version and SHA-256")
	}
	hash := strings.ToLower(spec.SHA256)
	cacheDir := filepath.Join(cacheRoot, hash)
	entries, err := os.ReadDir(cacheDir)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !matchesPyPIWheel(entry.Name(), pkg, spec.Version, python) {
			continue
		}
		file := filepath.Join(cacheDir, entry.Name())
		digest, err := Digest(file)
		if err == nil && strings.EqualFold(digest, hash) {
			if _, err := ValidateWheelForPython(file, python); err == nil {
				return file, nil
			}
		}
	}
	if !allowNetwork {
		return "", fmt.Errorf("verified cached wheel for %s==%s (%s) is missing; enable allow_network to acquire it", pkg, spec.Version, hash)
	}
	indexURL := indexBase + "/pypi/" + url.PathEscape(Canonical(pkg)) + "/" + url.PathEscape(spec.Version) + "/json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, indexURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("PyPI release metadata returned HTTP %d", resp.StatusCode)
	}
	var release pypiRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&release); err != nil {
		return "", fmt.Errorf("invalid PyPI metadata: %w", err)
	}
	sort.Slice(release.URLs, func(i, j int) bool { return release.URLs[i].Filename < release.URLs[j].Filename })
	for _, artifact := range release.URLs {
		if artifact.PackageType != "bdist_wheel" || !matchesPyPIWheel(artifact.Filename, pkg, spec.Version, python) || !strings.EqualFold(artifact.Digests.SHA256, hash) || artifact.Size < 1 || artifact.Size > maxWheelBytes {
			continue
		}
		u, err := url.Parse(artifact.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() != artifactHost || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (artifactHost == "files.pythonhosted.org" && u.Port() != "") {
			return "", errors.New("PyPI artifact URL is not an approved HTTPS host")
		}
		if err := os.MkdirAll(cacheDir, 0700); err != nil {
			return "", err
		}
		file := filepath.Join(cacheDir, artifact.Filename)
		tmp, err := os.CreateTemp(cacheDir, ".download-")
		if err != nil {
			return "", err
		}
		tmpName := tmp.Name()
		defer os.Remove(tmpName)
		downloadReq, err := http.NewRequestWithContext(ctx, http.MethodGet, artifact.URL, nil)
		if err != nil {
			tmp.Close()
			return "", err
		}
		download, err := client.Do(downloadReq)
		if err != nil {
			tmp.Close()
			return "", err
		}
		if download.StatusCode != http.StatusOK {
			download.Body.Close()
			tmp.Close()
			return "", fmt.Errorf("PyPI wheel download returned HTTP %d", download.StatusCode)
		}
		n, copyErr := io.Copy(tmp, io.LimitReader(download.Body, maxWheelBytes+1))
		download.Body.Close()
		closeErr := tmp.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if n != artifact.Size || n > maxWheelBytes {
			return "", errors.New("PyPI wheel size differs from release metadata")
		}
		digest, err := Digest(tmpName)
		if err != nil {
			return "", err
		}
		if !strings.EqualFold(digest, hash) {
			return "", errors.New("PyPI wheel SHA-256 mismatch")
		}
		if err := os.Rename(tmpName, file); err != nil {
			return "", err
		}
		if _, err := ValidateWheelForPython(file, python); err != nil {
			os.Remove(file)
			return "", err
		}
		return file, nil
	}
	return "", fmt.Errorf("PyPI has no compatible wheel for %s==%s with requested SHA-256", pkg, spec.Version)
}

func matchesPyPIWheel(filename, pkg, version, python string) bool {
	if filepath.Base(filename) != filename || strings.ContainsAny(filename, "/\\") {
		return false
	}
	m := wheelPattern.FindStringSubmatch(filename)
	return m != nil && Canonical(m[1]) == Canonical(pkg) && m[2] == version && wheelCompatibleForPython(filename, python)
}
