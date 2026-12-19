package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/state"
	"github.com/informatica/zeroclic/internal/sys"
)

// ActionKind classifies the declarative state transition for a step.
type ActionKind string

const (
	ActionCreate ActionKind = "CREAR"
	ActionUpdate ActionKind = "ACTUALIZAR"
	ActionDelete ActionKind = "ELIMINAR"
	ActionRun    ActionKind = "EJECUTAR"
	ActionSkip   ActionKind = "OMITIR"
)

// PlanResult describes what a step intends to do after inspecting current OS state.
type PlanResult struct {
	Action      ActionKind
	Summary     string
	Details     []string
	NeedsReboot bool
}

// StepResult captures the outcome after executing (or simulating) a step.
type StepResult struct {
	StepID      string
	Module      string
	Title       string
	Action      ActionKind
	Status      string // OK, SKIPPED, DRY_RUN, FAILED
	Message     string
	Changed     bool
	NeedsReboot bool
	Duration    time.Duration
	Err         error
}

// Step defines a single deterministic, idempotent provisioning unit.
type Step interface {
	ID() string
	Module() string
	Title() string
	Plan(ctx context.Context, env *Env) (PlanResult, error)
	Apply(ctx context.Context, env *Env, plan PlanResult) (StepResult, error)
}

// Env holds runtime dependencies and execution settings passed to every step.
type Env struct {
	Profile          *config.Profile
	Sys              sys.System
	State            *state.Store
	DryRun           bool
	Interactive      bool
	HostnameOverride string
	AssignedHostname string
	Logger           *AuditLogger
	PromptFn         func(question string, secret bool) (string, error)
}

// PlannedStep pairs a Step with its evaluated PlanResult.
type PlannedStep struct {
	Step Step
	Plan PlanResult
	Err  error
}

// ExecutionReport summarizes the full run across all steps.
type ExecutionReport struct {
	ProfileName  string
	SourcePath   string
	DryRun       bool
	StartedAt    time.Time
	FinishedAt   time.Time
	Results      []StepResult
	NeedsReboot  bool
	Succeeded    int
	Skipped      int
	Failed       int
	DryRunCount  int
	LogPath      string
}

// Observer receives real-time callbacks as steps are planned and applied.
type Observer interface {
	OnStepStart(idx, total int, ps PlannedStep)
	OnStepDone(idx, total int, res StepResult)
}

// CollectProfileSecrets gathers all password fields so the logger can redact them.
func CollectProfileSecrets(p *config.Profile) []string {
	if p == nil {
		return nil
	}
	var secrets []string
	for _, u := range p.Users {
		if u.Password != "" && !strings.EqualFold(u.Password, "@prompt") {
			secrets = append(secrets, u.Password)
		}
	}
	for _, nd := range p.NetworkDrives {
		if nd.Password != "" && !strings.EqualFold(nd.Password, "@prompt") {
			secrets = append(secrets, nd.Password)
		}
	}
	for _, wp := range p.WiFiProfiles {
		if wp.Password != "" && !strings.EqualFold(wp.Password, "@prompt") {
			secrets = append(secrets, wp.Password)
		}
	}
	return secrets
}

// BuildPlan evaluates Plan() sequentially for every registered step without modifying the system.
func BuildPlan(ctx context.Context, env *Env, steps []Step) []PlannedStep {
	planned := make([]PlannedStep, 0, len(steps))
	for _, st := range steps {
		if ctx.Err() != nil {
			planned = append(planned, PlannedStep{
				Step: st,
				Err:  ctx.Err(),
			})
			continue
		}
		pr, err := st.Plan(ctx, env)
		if err != nil {
			env.Logger.Logf("ERROR", st.Module(), "Error planificando %s: %v", st.ID(), err)
		} else {
			env.Logger.Logf("INFO", st.Module(), "Plan [%s] %s -> %s", pr.Action, st.Title(), pr.Summary)
		}
		planned = append(planned, PlannedStep{
			Step: st,
			Plan: pr,
			Err:  err,
		})
	}
	return planned
}

// Execute runs all planned steps deterministically and returns an ExecutionReport.
func Execute(ctx context.Context, env *Env, planned []PlannedStep, obs Observer) ExecutionReport {
	report := ExecutionReport{
		ProfileName: env.Profile.Metadata.Name,
		SourcePath:  env.Profile.SourcePath,
		DryRun:      env.DryRun,
		StartedAt:   time.Now(),
	}
	if env.Logger != nil {
		report.LogPath = env.Logger.Path()
	}

	total := len(planned)
	for i, ps := range planned {
		if obs != nil {
			obs.OnStepStart(i+1, total, ps)
		}
		start := time.Now()
		var res StepResult

		if ps.Err != nil {
			res = StepResult{
				StepID:   ps.Step.ID(),
				Module:   ps.Step.Module(),
				Title:    ps.Step.Title(),
				Action:   ps.Plan.Action,
				Status:   "FAILED",
				Message:  fmt.Sprintf("Error en planificación previa: %v", ps.Err),
				Duration: time.Since(start),
				Err:      ps.Err,
			}
		} else if ps.Plan.Action == ActionSkip {
			res = StepResult{
				StepID:   ps.Step.ID(),
				Module:   ps.Step.Module(),
				Title:    ps.Step.Title(),
				Action:   ActionSkip,
				Status:   "SKIPPED",
				Message:  ps.Plan.Summary,
				Duration: time.Since(start),
			}
		} else if env.DryRun {
			msg := ps.Plan.Summary
			if len(ps.Plan.Details) > 0 {
				msg = msg + " (" + strings.Join(ps.Plan.Details, "; ") + ")"
			}
			res = StepResult{
				StepID:      ps.Step.ID(),
				Module:      ps.Step.Module(),
				Title:       ps.Step.Title(),
				Action:      ps.Plan.Action,
				Status:      "DRY_RUN",
				Message:     msg,
				NeedsReboot: ps.Plan.NeedsReboot,
				Duration:    time.Since(start),
			}
			env.Logger.Logf("DRYRUN", ps.Step.Module(), "[%s] %s: %s", ps.Plan.Action, ps.Step.Title(), msg)
		} else {
			res = safeApply(ctx, env, ps, start)
		}

		if res.NeedsReboot {
			report.NeedsReboot = true
		}

		switch res.Status {
		case "OK":
			report.Succeeded++
		case "SKIPPED":
			report.Skipped++
		case "DRY_RUN":
			report.DryRunCount++
		case "FAILED":
			report.Failed++
		}

		report.Results = append(report.Results, res)
		if obs != nil {
			obs.OnStepDone(i+1, total, res)
		}
	}

	report.FinishedAt = time.Now()
	return report
}

func safeApply(ctx context.Context, env *Env, ps PlannedStep, start time.Time) StepResult {
	res, err := ps.Step.Apply(ctx, env, ps.Plan)
	res.StepID = ps.Step.ID()
	res.Module = ps.Step.Module()
	res.Title = ps.Step.Title()
	if res.Action == "" {
		res.Action = ps.Plan.Action
	}
	res.Duration = time.Since(start)
	if err != nil {
		res.Err = err
		res.Status = "FAILED"
		if res.Message == "" {
			res.Message = err.Error()
		}
		env.Logger.Logf("ERROR", ps.Step.Module(), "Fallo en %s: %v", ps.Step.Title(), err)
		return res
	}
	if res.Status == "" {
		res.Status = "OK"
	}
	if ps.Plan.NeedsReboot {
		res.NeedsReboot = true
	}
	env.Logger.Logf("OK", ps.Step.Module(), "%s -> %s", ps.Step.Title(), res.Message)
	return res
}
