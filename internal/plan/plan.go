package plan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Limits struct {
	TimeoutSeconds int `yaml:"timeout_seconds" json:"timeout_seconds"`
	MemoryMB       int `yaml:"memory_mb" json:"memory_mb"`
	PIDs           int `yaml:"pids" json:"pids"`
	ScratchMB      int `yaml:"scratch_mb" json:"scratch_mb"`
	OutputBytes    int `yaml:"output_bytes" json:"output_bytes"`
}

type Project struct {
	Name           string   `yaml:"name" json:"name"`
	LocalPath      string   `yaml:"local_path" json:"local_path,omitempty"`
	GithubRepo     string   `yaml:"github_repo" json:"github_repo,omitempty"`
	GithubCommit   string   `yaml:"github_commit" json:"github_commit,omitempty"`
	Command        []string `yaml:"command" json:"command"`
	JUnitPath      string   `yaml:"junit_path" json:"junit_path,omitempty"`
	ExpectedSHA256 string   `yaml:"-" json:"-"`
	ArchiveSHA256  string   `yaml:"-" json:"-"`
}

type PyPIWheel struct {
	Version string `yaml:"version" json:"version"`
	SHA256  string `yaml:"sha256" json:"sha256"`
}

type Config struct {
	SchemaVersion           int        `yaml:"schema_version" json:"schema_version"`
	Package                 string     `yaml:"package" json:"package"`
	Python                  string     `yaml:"python" json:"python"`
	Baseline                string     `yaml:"baseline_wheel" json:"baseline_wheel"`
	Candidate               string     `yaml:"candidate_wheel" json:"candidate_wheel"`
	BaselinePyPI            *PyPIWheel `yaml:"baseline_pypi" json:"baseline_pypi,omitempty"`
	CandidatePyPI           *PyPIWheel `yaml:"candidate_pypi" json:"candidate_pypi,omitempty"`
	AllowNetwork            bool       `yaml:"allow_network" json:"allow_network"`
	BaselineExpectedSHA256  string     `yaml:"-" json:"-"`
	CandidateExpectedSHA256 string     `yaml:"-" json:"-"`
	Wheelhouse              string     `yaml:"wheelhouse" json:"wheelhouse"`
	Lock                    string     `yaml:"lock" json:"lock"`
	RunnerImage             string     `yaml:"runner_image" json:"runner_image"`
	Projects                []Project  `yaml:"projects" json:"projects"`
	Concurrency             int        `yaml:"concurrency" json:"concurrency"`
	ConfirmRuns             int        `yaml:"confirm_runs" json:"confirm_runs"`
	OverallTimeoutSeconds   int        `yaml:"overall_timeout_seconds" json:"overall_timeout_seconds"`
	OverallTimeoutDefaulted bool       `yaml:"-" json:"-"`
	Limits                  Limits     `yaml:"limits" json:"limits"`
}

type Identity struct {
	ProjectSHA256        string `json:"project_sha256"`
	ProjectRepo          string `json:"project_repo,omitempty"`
	ProjectCommit        string `json:"project_commit,omitempty"`
	ProjectArchiveSHA256 string `json:"project_archive_sha256,omitempty"`
	BaselineSHA256       string `json:"baseline_sha256"`
	CandidateSHA256      string `json:"candidate_sha256"`
	LockSHA256           string `json:"lock_sha256"`
	WheelhouseSHA256     string `json:"wheelhouse_sha256"`
	CommandSHA256        string `json:"command_sha256"`
	RunnerImage          string `json:"runner_image"`
}

var wheelPattern = regexp.MustCompile(`^([A-Za-z0-9_.]+)-([A-Za-z0-9_.!+]+)-[^/]+\.whl$`)
var pinPattern = regexp.MustCompile(`^([A-Za-z0-9_.-]+)==([A-Za-z0-9_.!+]+)\s+--hash=sha256:([a-fA-F0-9]{64})$`)
var normalizeName = regexp.MustCompile(`[-_.]+`)
var sha256Pattern = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
var githubRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`)
var githubCommitPattern = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)

func Canonical(name string) string {
	return normalizeName.ReplaceAllString(strings.ToLower(name), "-")
}

func Load(path string) (Config, error) {
	var c Config
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if len(data) > 1<<20 {
		return c, errors.New("configuration exceeds 1 MiB")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("configuration: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return c, errors.New("configuration must contain one document")
	}
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return c, err
	}
	for _, p := range []*string{&c.Baseline, &c.Candidate, &c.Wheelhouse, &c.Lock} {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	for i := range c.Projects {
		if c.Projects[i].LocalPath != "" && !filepath.IsAbs(c.Projects[i].LocalPath) {
			c.Projects[i].LocalPath = filepath.Join(base, c.Projects[i].LocalPath)
		}
	}
	c.OverallTimeoutDefaulted = c.OverallTimeoutSeconds == 0
	if err := c.Validate(); err != nil {
		return c, err
	}
	return c, nil
}

func (c *Config) Validate() error {
	if c.SchemaVersion != 1 {
		return errors.New("schema_version must be 1")
	}
	if c.Package == "" || Canonical(c.Package) == "" {
		return errors.New("package is required")
	}
	if c.Python != "3.12" && c.Python != "3.13" {
		return errors.New("python must be 3.12 or 3.13")
	}
	if len(c.Projects) < 1 || len(c.Projects) > 32 {
		return errors.New("projects must contain between 1 and 32 projects")
	}
	if c.Concurrency == 0 {
		c.Concurrency = 2
	}
	if c.Concurrency < 1 || c.Concurrency > 8 {
		return errors.New("concurrency must be between 1 and 8")
	}
	if c.ConfirmRuns == 0 {
		c.ConfirmRuns = 1
	}
	if c.ConfirmRuns < 1 || c.ConfirmRuns > 5 {
		return errors.New("confirm_runs must be between 1 and 5")
	}
	if c.RunnerImage == "" {
		return errors.New("runner_image is required")
	}
	if c.Lock == "" || c.Wheelhouse == "" {
		return errors.New("lock and wheelhouse are required")
	}
	if (c.Baseline == "") == (c.BaselinePyPI == nil) || (c.Candidate == "") == (c.CandidatePyPI == nil) {
		return errors.New("each side requires exactly one local wheel or PyPI version")
	}
	for _, remote := range []*PyPIWheel{c.BaselinePyPI, c.CandidatePyPI} {
		if remote != nil && (remote.Version == "" || !sha256Pattern.MatchString(remote.SHA256)) {
			return errors.New("PyPI version and 64-character SHA-256 are required")
		}
	}
	if c.Limits.TimeoutSeconds == 0 {
		c.Limits.TimeoutSeconds = 120
	}
	if c.OverallTimeoutSeconds == 0 {
		c.OverallTimeoutSeconds = c.Limits.TimeoutSeconds * 12 * len(c.Projects) * c.ConfirmRuns
		if c.OverallTimeoutSeconds > 86400 {
			c.OverallTimeoutSeconds = 86400
		}
	}
	if c.OverallTimeoutSeconds < 1 || c.OverallTimeoutSeconds > 86400 {
		return errors.New("overall_timeout_seconds must be between 1 and 86400")
	}
	if c.Limits.MemoryMB == 0 {
		c.Limits.MemoryMB = 512
	}
	if c.Limits.PIDs == 0 {
		c.Limits.PIDs = 64
	}
	if c.Limits.ScratchMB == 0 {
		c.Limits.ScratchMB = 256
	}
	if c.Limits.OutputBytes == 0 {
		c.Limits.OutputBytes = 65536
	}
	if c.Limits.TimeoutSeconds < 1 || c.Limits.TimeoutSeconds > 3600 || c.Limits.MemoryMB < 128 || c.Limits.MemoryMB > 8192 || c.Limits.PIDs < 16 || c.Limits.PIDs > 512 || c.Limits.ScratchMB < 64 || c.Limits.ScratchMB > 4096 || c.Limits.OutputBytes < 1024 || c.Limits.OutputBytes > 1<<20 {
		return errors.New("limits are outside supported finite ranges")
	}
	names := map[string]bool{}
	for _, p := range c.Projects {
		if p.Name == "" || len(p.Command) == 0 {
			return errors.New("project name and command are required")
		}
		if (p.LocalPath == "") == (p.GithubRepo == "") {
			return errors.New("project requires exactly one local_path or github_repo")
		}
		if p.GithubRepo != "" && (!githubRepoPattern.MatchString(p.GithubRepo) || !githubCommitPattern.MatchString(p.GithubCommit)) {
			return errors.New("github_repo must be owner/repo and github_commit must be a full 40-character SHA")
		}
		if p.GithubRepo == "" && p.GithubCommit != "" {
			return errors.New("github_commit requires github_repo")
		}
		if names[p.Name] {
			return fmt.Errorf("duplicate project name %q", p.Name)
		}
		names[p.Name] = true
		for _, arg := range p.Command {
			if arg == "" || strings.ContainsRune(arg, 0) {
				return errors.New("command arguments must be nonempty and contain no NUL")
			}
		}
		if p.JUnitPath != "" {
			clean := filepath.Clean(p.JUnitPath)
			if filepath.IsAbs(p.JUnitPath) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || strings.ContainsRune(p.JUnitPath, 0) {
				return errors.New("junit_path must be a relative path inside the project")
			}
		}
	}
	for _, path := range []string{c.Baseline, c.Candidate, c.Lock} {
		if path == "" {
			continue
		}
		if err := regular(path); err != nil {
			return err
		}
	}
	paths := []string{c.Wheelhouse}
	for _, p := range c.Projects {
		if p.LocalPath != "" {
			paths = append(paths, p.LocalPath)
		}
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", path)
		}
	}
	for _, path := range []string{c.Baseline, c.Candidate} {
		if path == "" {
			continue
		}
		m := wheelPattern.FindStringSubmatch(filepath.Base(path))
		if m == nil || Canonical(m[1]) != Canonical(c.Package) {
			return fmt.Errorf("wheel %s does not match package %s", filepath.Base(path), c.Package)
		}
		if !wheelCompatibleForPython(filepath.Base(path), c.Python) {
			return fmt.Errorf("wheel %s is not compatible with CPython %s", filepath.Base(path), c.Python)
		}
	}
	return nil
}

func regular(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	return nil
}

func Digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type Pin struct{ Name, Version, Hash string }

func ParseLock(path string) ([]Pin, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, errors.New("lock exceeds 1 MiB")
	}
	var pins []Pin
	seen := map[string]bool{}
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := pinPattern.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("lock line %d must be name==version --hash=sha256:<digest>", i+1)
		}
		name := Canonical(m[1])
		if seen[name] {
			return nil, fmt.Errorf("duplicate lock package %s", name)
		}
		seen[name] = true
		pins = append(pins, Pin{Name: name, Version: m[2], Hash: strings.ToLower(m[3])})
	}
	return pins, nil
}
