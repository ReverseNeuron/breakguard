package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/breakguard/breakguard/internal/engine"
	"github.com/breakguard/breakguard/internal/plan"
	"github.com/breakguard/breakguard/internal/report"
	"github.com/breakguard/breakguard/internal/runner"
)

var toolVersion = "0.1.0-dev"

var secretPattern = regexp.MustCompile(`(?i)(token|password|secret|api[_-]?key)=\S+`)
var pathPattern = regexp.MustCompile(`/[^\s:]+`)

func redact(s string) string {
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		s = strings.ReplaceAll(s, token, "[REDACTED]")
	}
	return pathPattern.ReplaceAllString(secretPattern.ReplaceAllString(s, "$1=[REDACTED]"), "<path>")
}
func scrub(run *runner.Run) {
	for i := range run.Phases {
		run.Phases[i].Stdout = redact(run.Phases[i].Stdout)
		run.Phases[i].Stderr = redact(run.Phases[i].Stderr)
	}
	if run.JUnit != nil {
		for i := range run.JUnit.Cases {
			c := &run.JUnit.Cases[i]
			c.Suite, c.Class, c.Name = redact(c.Suite), redact(c.Class), redact(c.Name)
		}
	}
}

func scrubAnalysis(analysis *engine.Response) {
	analysis.Coverage.Note = redact(analysis.Coverage.Note)
	for i := range analysis.Findings {
		analysis.Findings[i].Message = redact(analysis.Findings[i].Message)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: breakguard <compare|validate|version> --config breakguard.yaml [--json report.json|-] [--engine path]")
}

func classificationExit(classification string) int {
	switch classification {
	case "regression":
		return 1
	case "no_regression_detected":
		return 0
	default:
		return 4
	}
}

func writeSinglePartial(cfg plan.Config, staged plan.Staged, jsonPath string, baseline *runner.Run, cause error) {
	if jsonPath == "" {
		return
	}
	status := "timed_out"
	if errors.Is(cause, context.Canceled) {
		status = "cancelled"
	}
	command := make([]string, len(cfg.Projects[0].Command))
	for i, arg := range cfg.Projects[0].Command {
		command[i] = redact(arg)
	}
	item := report.ProjectResult{Project: cfg.Projects[0].Name, Identity: staged.Identity, Command: command, Status: status, Error: redact(cause.Error()), Baseline: baseline}
	exitCode := 4
	docStatus := "partial"
	if status == "cancelled" {
		exitCode, docStatus = 130, "cancelled"
	}
	doc := report.BatchDocument{SchemaVersion: "1.1", ToolVersion: toolVersion, Package: cfg.Package, Python: cfg.Python, Concurrency: 1, Status: docStatus, ExitCode: exitCode, Projects: []report.ProjectResult{item}}
	data, err := doc.JSON()
	if err != nil {
		fmt.Fprintln(os.Stderr, "partial report:", err)
		return
	}
	if jsonPath == "-" {
		fmt.Fprintln(os.Stdout, string(data))
	} else if err := report.WriteAtomic(jsonPath, append(data, '\n')); err != nil {
		fmt.Fprintln(os.Stderr, "partial report:", redact(err.Error()))
	}
}

func execute(ctx context.Context, args []string) int {
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprintf(os.Stdout, "breakguard %s (protocol 1.1)\n", toolVersion)
		return 0
	}
	if len(args) == 0 || (args[0] != "compare" && args[0] != "validate") {
		usage()
		return 2
	}
	mode := args[0]
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	configPath := flags.String("config", "breakguard.yaml", "configuration file")
	jsonPath := flags.String("json", "", "write JSON report to file or - for stdout")
	enginePath := flags.String("engine", "", "path to the Rust engine")
	confirmRuns := flags.Int("confirm-runs", 0, "paired confirmation runs (1-5)")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		return 2
	}
	cfg, err := plan.Load(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid plan:", redact(err.Error()))
		return 2
	}
	if *confirmRuns != 0 {
		cfg.ConfirmRuns = *confirmRuns
		if cfg.OverallTimeoutDefaulted {
			cfg.OverallTimeoutSeconds = 0
		}
		if err := cfg.Validate(); err != nil {
			fmt.Fprintln(os.Stderr, "invalid confirmation policy:", redact(err.Error()))
			return 2
		}
	}
	if mode == "validate" {
		cfg.AllowNetwork = false
	}
	cfg, err = plan.ResolvePyPI(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "PyPI input:", redact(err.Error()))
		return 2
	}
	cfg, err = plan.ResolveGitHub(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "GitHub input:", redact(err.Error()))
		return 2
	}
	if len(cfg.Projects) > 1 || cfg.ConfirmRuns > 1 {
		return executeMulti(ctx, mode, cfg, *enginePath, *jsonPath)
	}
	staged, err := plan.Stage(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid inputs:", redact(err.Error()))
		return 2
	}
	defer os.RemoveAll(staged.Root)
	preCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	docker, err := runner.Preflight(preCtx, cfg.RunnerImage, cfg.Python)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Docker preflight:", redact(err.Error()))
		return 3
	}
	staged.Identity.RunnerImage = docker.ImageID
	if mode == "validate" {
		fmt.Fprintf(os.Stdout, "Plan valid: project=%s package=%s python=%s runner=%s\n", cfg.Projects[0].Name, cfg.Package, cfg.Python, docker.ImageID)
		return 0
	}
	if *enginePath == "" {
		self, e := os.Executable()
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 3
		}
		*enginePath = filepath.Join(filepath.Dir(self), "breakguard-engine")
	}
	outer, stop := context.WithTimeout(ctx, time.Duration(cfg.OverallTimeoutSeconds)*time.Second)
	defer stop()
	baseline, err := docker.Run(outer, cfg, staged, staged.Baseline)
	if err != nil {
		fmt.Fprintln(os.Stderr, "baseline worker:", redact(err.Error()))
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			writeSinglePartial(cfg, staged, *jsonPath, nil, err)
			return 4
		}
		return 3
	}
	candidate, err := docker.Run(outer, cfg, staged, staged.Candidate)
	if err != nil {
		fmt.Fprintln(os.Stderr, "candidate worker:", redact(err.Error()))
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			scrub(&baseline)
			writeSinglePartial(cfg, staged, *jsonPath, &baseline, err)
			return 4
		}
		return 3
	}
	scrub(&baseline)
	scrub(&candidate)
	analysis, err := engine.Compare(outer, *enginePath, cfg.Projects[0].Name+":"+staged.Identity.ProjectSHA256, baseline, candidate)
	if err != nil {
		fmt.Fprintln(os.Stderr, "comparison engine:", redact(err.Error()))
		return 3
	}
	scrubAnalysis(&analysis)
	command := make([]string, len(cfg.Projects[0].Command))
	for i, s := range cfg.Projects[0].Command {
		command[i] = redact(s)
	}
	doc := report.Document{SchemaVersion: "1.0", ToolVersion: toolVersion, Project: cfg.Projects[0].Name, Package: cfg.Package, Python: cfg.Python, Identity: staged.Identity, Command: command, Baseline: baseline, Candidate: candidate, Analysis: analysis}
	data, err := doc.JSON()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 3
	}
	if *jsonPath == "-" {
		fmt.Fprintln(os.Stdout, string(data))
	} else if *jsonPath != "" {
		if err := report.WriteAtomic(*jsonPath, append(data, '\n')); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 3
		}
	}
	message := strings.ReplaceAll(analysis.Classification, "_", " ")
	stream := os.Stdout
	if *jsonPath == "-" {
		stream = os.Stderr
	}
	fmt.Fprintf(stream, "%s: %s (%s); %s\n", cfg.Projects[0].Name, message, analysis.Coverage.Mode, analysis.Coverage.Note)
	for _, finding := range analysis.Findings {
		fmt.Fprintf(stream, "  %s: %s [%s]\n", finding.RuleID, finding.Message, finding.Fingerprint[:12])
	}
	return classificationExit(analysis.Classification)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code := execute(ctx, os.Args[1:])
	if ctx.Err() != nil {
		code = 130
	}
	os.Exit(code)
}
