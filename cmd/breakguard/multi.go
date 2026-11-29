package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/breakguard/breakguard/internal/engine"
	"github.com/breakguard/breakguard/internal/plan"
	"github.com/breakguard/breakguard/internal/report"
	"github.com/breakguard/breakguard/internal/runner"
	"github.com/breakguard/breakguard/internal/scheduler"
)

func executeMulti(ctx context.Context, mode string, cfg plan.Config, enginePath, jsonPath string) int {
	stages := make([]plan.Staged, len(cfg.Projects))
	for i, project := range cfg.Projects {
		staged, err := plan.StageProject(cfg, project)
		if err != nil {
			fmt.Fprintln(os.Stderr, "invalid inputs for", project.Name+":", redact(err.Error()))
			for j := 0; j < i; j++ {
				os.RemoveAll(stages[j].Root)
			}
			return 2
		}
		stages[i] = staged
		defer os.RemoveAll(staged.Root)
	}
	preCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	docker, err := runner.Preflight(preCtx, cfg.RunnerImage, cfg.Python)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Docker preflight:", redact(err.Error()))
		return 3
	}
	for i := range stages {
		stages[i].Identity.RunnerImage = docker.ImageID
	}
	if mode == "validate" {
		fmt.Fprintf(os.Stdout, "Plan valid: projects=%d package=%s python=%s runner=%s\n", len(stages), cfg.Package, cfg.Python, docker.ImageID)
		return 0
	}
	if enginePath == "" {
		self, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 3
		}
		enginePath = filepath.Join(filepath.Dir(self), "breakguard-engine")
	}
	outer, stop := context.WithTimeout(ctx, time.Duration(cfg.OverallTimeoutSeconds)*time.Second)
	defer stop()
	jobs := make([]scheduler.Job, 0, len(stages)*cfg.ConfirmRuns*2)
	for i := range stages {
		for attempt := 1; attempt <= cfg.ConfirmRuns; attempt++ {
			jobs = append(jobs, scheduler.Job{Project: i, Side: "baseline", Attempt: attempt}, scheduler.Job{Project: i, Side: "candidate", Attempt: attempt})
		}
	}
	outcomes, err := scheduler.Run(outer, jobs, cfg.Concurrency, func(runCtx context.Context, job scheduler.Job) (runner.Run, error) {
		staged := stages[job.Project]
		target := staged.Baseline
		if job.Side == "candidate" {
			target = staged.Candidate
		}
		return docker.RunAttempt(runCtx, cfg, staged, target, job.Attempt)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 3
	}
	doc := report.BatchDocument{SchemaVersion: "1.1", ToolVersion: toolVersion, Package: cfg.Package, Python: cfg.Python, Concurrency: cfg.Concurrency, Projects: make([]report.ProjectResult, len(stages))}
	exit := 0
	for i, project := range cfg.Projects {
		command := make([]string, len(project.Command))
		for j, arg := range project.Command {
			command[j] = redact(arg)
		}
		item := report.ProjectResult{Project: project.Name, Identity: stages[i].Identity, Command: command, Status: "incomplete"}
		pairs := make([]engine.Attempt, 0, cfg.ConfirmRuns)
		for attempt := 0; attempt < cfg.ConfirmRuns; attempt++ {
			index := 2 * (i*cfg.ConfirmRuns + attempt)
			b, c := outcomes[index], outcomes[index+1]
			entry := report.AttemptResult{Number: attempt + 1, Status: "incomplete"}
			if b.Done && b.Err == nil {
				scrub(&b.Value)
				entry.Baseline = &b.Value
				if attempt == 0 {
					item.Baseline = &b.Value
				}
			}
			if c.Done && c.Err == nil {
				scrub(&c.Value)
				entry.Candidate = &c.Value
				if attempt == 0 {
					item.Candidate = &c.Value
				}
			}
			if b.Err != nil || c.Err != nil {
				failure := b.Err
				if failure == nil {
					failure = c.Err
				}
				for _, candidate := range []error{b.Err, c.Err} {
					if candidate != nil && !errors.Is(candidate, context.Canceled) && !errors.Is(candidate, context.DeadlineExceeded) {
						failure = candidate
						break
					}
				}
				entry.Error = redact(failure.Error())
				entry.Status = "failed"
				if errors.Is(failure, context.Canceled) {
					entry.Status = "cancelled"
				}
				if errors.Is(failure, context.DeadlineExceeded) {
					entry.Status = "timed_out"
				}
				if item.Status != "failed" || entry.Status == "failed" {
					item.Status, item.Error = entry.Status, entry.Error
				}
			} else if !b.Done || !c.Done {
				entry.Status = "cancelled"
				if item.Status == "incomplete" {
					item.Status = "cancelled"
				}
			} else {
				entry.Status = "completed"
				pairs = append(pairs, engine.Attempt{Baseline: b.Value, Candidate: c.Value})
			}
			if cfg.ConfirmRuns > 1 {
				item.Attempts = append(item.Attempts, entry)
			}
		}
		switch {
		case len(pairs) != cfg.ConfirmRuns:
			if item.Status == "failed" {
				exit = 3
			} else if exit == 0 {
				exit = 4
			}
		default:
			analysisCtx, analysisCancel := context.WithTimeout(context.Background(), 10*time.Second)
			analysis, compareErr := engine.CompareAttempts(analysisCtx, enginePath, project.Name+":"+stages[i].Identity.ProjectSHA256, pairs)
			analysisCancel()
			if compareErr != nil {
				item.Status = "failed"
				item.Error = redact(compareErr.Error())
				exit = 3
			} else {
				scrubAnalysis(&analysis)
				item.Analysis = &analysis
				item.Status = "completed"
				if exit != 3 {
					code := classificationExit(analysis.Classification)
					if code == 1 || (code == 4 && exit == 0) {
						exit = code
					}
				}
			}
		}
		doc.Projects[i] = item
	}
	doc.Status = "complete"
	for _, item := range doc.Projects {
		if item.Status != "completed" || item.Analysis == nil || !item.Analysis.Complete {
			doc.Status = "partial"
			break
		}
	}
	if exit == 3 {
		doc.Status = "failed"
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		doc.Status, exit = "cancelled", 130
	}
	doc.ExitCode = exit
	data, err := doc.JSON()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 3
	}
	if jsonPath == "-" {
		fmt.Fprintln(os.Stdout, string(data))
	} else if jsonPath != "" {
		if err := report.WriteAtomic(jsonPath, append(data, '\n')); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 3
		}
	}
	stream := os.Stdout
	if jsonPath == "-" {
		stream = os.Stderr
	}
	for _, item := range doc.Projects {
		if item.Analysis != nil {
			fmt.Fprintf(stream, "%s: %s (%s); %s\n", item.Project, item.Analysis.Classification, item.Analysis.Coverage.Mode, item.Analysis.Coverage.Note)
		} else if item.Error != "" {
			fmt.Fprintf(stream, "%s: %s; %s\n", item.Project, item.Status, item.Error)
		} else {
			fmt.Fprintf(stream, "%s: %s\n", item.Project, item.Status)
		}
	}
	return exit
}
