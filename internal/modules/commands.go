package modules

import (
	"context"
	"fmt"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
)

// PostCommandStep runs a technician-defined PowerShell or CMD command at the end of provisioning.
type PostCommandStep struct {
	Index int
	Cfg   config.PostCommandConfig
}

func (s *PostCommandStep) ID() string     { return fmt.Sprintf("post_commands.%d", s.Index) }
func (s *PostCommandStep) Module() string { return "post_commands" }
func (s *PostCommandStep) Title() string  { return fmt.Sprintf("Comando personalizado %q", s.Cfg.Name) }

func (s *PostCommandStep) shellKind() string {
	sh := strings.ToLower(strings.TrimSpace(s.Cfg.Shell))
	if sh == "cmd" {
		return "cmd"
	}
	return "powershell"
}

func (s *PostCommandStep) Plan(_ context.Context, _ *engine.Env) (engine.PlanResult, error) {
	return engine.PlanResult{
		Action:  engine.ActionRun,
		Summary: fmt.Sprintf("Ejecutar en %s: %s", s.shellKind(), firstLines(s.Cfg.Run, 90)),
	}, nil
}

func (s *PostCommandStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	var err error
	if s.shellKind() == "cmd" {
		_, err = env.Sys.RunCommand(ctx, "cmd.exe", "/c", s.Cfg.Run)
	} else {
		_, err = env.Sys.RunPowerShell(ctx, s.Cfg.Run)
	}
	if err != nil {
		return engine.StepResult{}, fmt.Errorf("ejecutando comando %q: %w", s.Cfg.Name, err)
	}
	return engine.StepResult{
		Action:  engine.ActionRun,
		Status:  "OK",
		Message: fmt.Sprintf("Comando %q ejecutado", s.Cfg.Name),
		Changed: true,
	}, nil
}
