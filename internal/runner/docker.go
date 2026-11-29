package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/breakguard/breakguard/internal/plan"
)

type Phase struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	ExitCode   *int   `json:"exit_code"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	DurationMS int64  `json:"duration_ms"`
}

type Run struct {
	Phases  []Phase `json:"phases"`
	Context Context `json:"context"`
	JUnit   *JUnit  `json:"junit,omitempty"`
}

type JUnitCase struct {
	Suite  string `json:"suite"`
	Class  string `json:"class"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type JUnit struct {
	Status    string      `json:"status"`
	Collected int         `json:"collected"`
	Passed    int         `json:"passed"`
	Failed    int         `json:"failed"`
	Skipped   int         `json:"skipped"`
	Cases     []JUnitCase `json:"cases"`
}

type Context struct {
	ProjectSHA256    string      `json:"project_sha256"`
	LockSHA256       string      `json:"lock_sha256"`
	WheelhouseSHA256 string      `json:"wheelhouse_sha256"`
	CommandSHA256    string      `json:"command_sha256"`
	TargetSHA256     string      `json:"target_sha256"`
	RunnerImage      string      `json:"runner_image"`
	Python           string      `json:"python"`
	Limits           plan.Limits `json:"limits"`
	ContainerName    string      `json:"container_name"`
}

type Docker struct{ ImageID string }

func dockerCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "docker", args...)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GITHUB_TOKEN=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	return cmd
}

func Preflight(ctx context.Context, image string, python ...string) (Docker, error) {
	cmd := dockerCommand(ctx, "info", "--format", "{{.OSType}}")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return Docker{}, fmt.Errorf("Docker unavailable: %s: %w", strings.TrimSpace(string(out)), err)
	}
	if strings.TrimSpace(string(out)) != "linux" {
		return Docker{}, errors.New("Docker daemon must support Linux containers")
	}
	cmd = dockerCommand(ctx, "info", "--format", "{{json .SecurityOptions}}")
	out, err = cmd.CombinedOutput()
	if err != nil {
		return Docker{}, fmt.Errorf("Docker security preflight failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	var securityOptions []string
	if err := json.Unmarshal(bytes.TrimSpace(out), &securityOptions); err != nil {
		return Docker{}, fmt.Errorf("invalid Docker security options: %w", err)
	}
	seccomp := false
	for _, option := range securityOptions {
		if strings.Contains(option, "name=seccomp") && !strings.Contains(option, "unconfined") {
			seccomp = true
		}
	}
	if !seccomp {
		return Docker{}, errors.New("Docker seccomp enforcement is required")
	}
	cmd = dockerCommand(ctx, "image", "inspect", "--format", "{{.Id}}", image)
	out, err = cmd.CombinedOutput()
	if err != nil {
		return Docker{}, fmt.Errorf("runner image unavailable: %s: %w", strings.TrimSpace(string(out)), err)
	}
	id := strings.TrimSpace(string(out))
	if !strings.HasPrefix(id, "sha256:") {
		return Docker{}, errors.New("Docker returned invalid image ID")
	}
	if len(python) > 0 {
		cmd = dockerCommand(ctx, "image", "inspect", "--format", `{{index .Config.Labels "org.breakguard.python"}}`, image)
		out, err = cmd.CombinedOutput()
		if err != nil {
			return Docker{}, fmt.Errorf("runner Python label inspection failed: %w", err)
		}
		label := strings.TrimSpace(string(out))
		if label == "3.12" || label == "3.13" {
			if label != python[0] {
				return Docker{}, fmt.Errorf("runner image uses Python %s but plan requests %s", label, python[0])
			}
		} else if python[0] != "3.12" {
			return Docker{}, errors.New("Python 3.13 requires a labeled BreakGuard runner image")
		}
	}
	return Docker{ImageID: id}, nil
}

type boundedBuffer struct {
	b         bytes.Buffer
	cap       int
	truncated bool
}

func diagnostic(data []byte) string {
	const max = 4096
	if len(data) > max {
		return strings.TrimSpace(string(data[:max])) + " [truncated]"
	}
	return strings.TrimSpace(string(data))
}

func (w *boundedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	room := w.cap - w.b.Len()
	if room < 0 {
		room = 0
	}
	if n > room {
		w.truncated = true
	}
	if w.b.Len() < w.cap {
		if room > n {
			room = n
		}
		_, _ = w.b.Write(p[:room])
	}
	return n, nil
}
func (w *boundedBuffer) Bytes() []byte { return w.b.Bytes() }

func dockerRunArgs(cfg plan.Config, staged plan.Staged, target, name, imageID string, uid, gid int) []string {
	mount := func(src, dst string) string { return "type=bind,src=" + src + ",dst=" + dst + ",readonly" }
	return []string{"run", "--rm", "--name", name, "--label", "org.breakguard.run=" + name,
		"--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--pids-limit", fmt.Sprint(cfg.Limits.PIDs), "--memory", fmt.Sprintf("%dm", cfg.Limits.MemoryMB),
		"--cpus", "1", "--user", fmt.Sprintf("%d:%d", uid, gid),
		"--tmpfs", fmt.Sprintf("/scratch:rw,nosuid,nodev,exec,size=%dm,mode=1777", cfg.Limits.ScratchMB),
		"--mount", mount(staged.Project, "/input/project"),
		"--mount", mount(staged.Wheels, "/input/wheels"),
		"--mount", mount(staged.Lock, "/input/requirements.lock"),
		"--mount", mount(staged.Command, "/input/command.json"),
		"--mount", mount(filepath.Dir(target), "/input/target"),
		"--env", "BG_TARGET_WHEEL=" + filepath.Base(target),
		"--env", fmt.Sprintf("BG_TIMEOUT_SECONDS=%d", cfg.Limits.TimeoutSeconds),
		"--env", fmt.Sprintf("BG_OUTPUT_BYTES=%d", cfg.Limits.OutputBytes),
		"--env", "BG_JUNIT_PATH=" + staged.JUnitPath,
		imageID}
}

func (d Docker) Run(ctx context.Context, cfg plan.Config, staged plan.Staged, target string) (Run, error) {
	return d.RunAttempt(ctx, cfg, staged, target, 1)
}

func (d Docker) RunAttempt(ctx context.Context, cfg plan.Config, staged plan.Staged, target string, attempt int) (Run, error) {
	if err := staged.Verify(); err != nil {
		return Run{}, err
	}
	uid := os.Getuid()
	gid := os.Getgid()
	if uid == 0 {
		return Run{}, errors.New("running BreakGuard as root is unsupported")
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Run{}, err
	}
	name := "breakguard-" + hex.EncodeToString(random[:])
	args := dockerRunArgs(cfg, staged, target, name, d.ImageID, uid, gid)
	args = append(args[:len(args)-1], append([]string{"--env", fmt.Sprintf("BG_ATTEMPT=%d", attempt)}, args[len(args)-1:]...)...)
	limit := cfg.Limits.OutputBytes*4 + 65536
	stdout := &boundedBuffer{cap: limit}
	stderr := &boundedBuffer{cap: limit}
	cmd := dockerCommand(ctx, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cleanupOut := &boundedBuffer{cap: 4096}
	cleanupCmd := dockerCommand(cleanupCtx, "rm", "-f", name)
	cleanupCmd.Stdout, cleanupCmd.Stderr = cleanupOut, cleanupOut
	cleanupErr := cleanupCmd.Run()
	if cleanupErr != nil && !strings.Contains(string(cleanupOut.Bytes()), "No such container") {
		return Run{}, fmt.Errorf("worker cleanup failed for %s: %s: %w", name, diagnostic(cleanupOut.Bytes()), cleanupErr)
	}
	if ctx.Err() != nil {
		return Run{}, ctx.Err()
	}
	if err != nil {
		return Run{}, fmt.Errorf("Docker worker failed: %s: %w", diagnostic(stderr.Bytes()), err)
	}
	if stdout.truncated {
		return Run{}, errors.New("Docker worker output exceeded protocol limit")
	}
	dec := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	dec.DisallowUnknownFields()
	var run Run
	if err := dec.Decode(&run); err != nil {
		return Run{}, fmt.Errorf("invalid worker JSON: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Run{}, errors.New("worker emitted extra JSON")
	}
	if len(run.Phases) != 3 {
		return Run{}, errors.New("worker returned incomplete phases")
	}
	for i, name := range []string{"install", "pip_check", "test"} {
		if run.Phases[i].Name != name {
			return Run{}, errors.New("worker returned phases out of order")
		}
	}
	targetDigest := staged.Identity.BaselineSHA256
	if target == staged.Candidate {
		targetDigest = staged.Identity.CandidateSHA256
	}
	run.Context = Context{ProjectSHA256: staged.Identity.ProjectSHA256,
		LockSHA256: staged.Identity.LockSHA256, WheelhouseSHA256: staged.Identity.WheelhouseSHA256,
		CommandSHA256: staged.Identity.CommandSHA256, TargetSHA256: targetDigest,
		RunnerImage: d.ImageID, Python: cfg.Python, Limits: cfg.Limits, ContainerName: name}
	return run, nil
}
