package modules

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
)

// WingetPackageStep silently installs a package ID via winget if not already present.
type WingetPackageStep struct {
	Index     int
	PackageID string
}

func (s *WingetPackageStep) ID() string     { return fmt.Sprintf("software.winget.%d", s.Index) }
func (s *WingetPackageStep) Module() string { return "software" }
func (s *WingetPackageStep) Title() string  { return fmt.Sprintf("Software Winget %q", s.PackageID) }

func (s *WingetPackageStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	if _, err := env.Sys.RunCommand(ctx, "winget.exe", "--version"); err != nil {
		return engine.PlanResult{}, fmt.Errorf("winget.exe no disponible en este equipo: %w", err)
	}
	res, err := env.Sys.RunCommand(ctx, "winget.exe", "list", "--id", s.PackageID, "--exact", "--accept-source-agreements")
	if err == nil && strings.Contains(strings.ToLower(res.Stdout), strings.ToLower(s.PackageID)) {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("%s ya está instalado", s.PackageID),
		}, nil
	}
	return engine.PlanResult{
		Action:  engine.ActionCreate,
		Summary: fmt.Sprintf("Instalar %s silenciosamente vía winget", s.PackageID),
	}, nil
}

func (s *WingetPackageStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	_, err := env.Sys.RunCommand(ctx, "winget.exe", "install",
		"--id", s.PackageID,
		"--exact",
		"--silent",
		"--accept-package-agreements",
		"--accept-source-agreements",
	)
	if err != nil {
		return engine.StepResult{}, fmt.Errorf("instalando %q vía winget: %w", s.PackageID, err)
	}
	return engine.StepResult{
		Action:  engine.ActionCreate,
		Status:  "OK",
		Message: fmt.Sprintf("Paquete %s instalado", s.PackageID),
		Changed: true,
	}, nil
}

// LocalInstallerStep executes an offline installer (.exe, .msi, .cmd, .bat) from the USB drive.
type LocalInstallerStep struct {
	Index int
	Spec  config.LocalInstallerSpec
}

func (s *LocalInstallerStep) ID() string     { return fmt.Sprintf("software.local.%d", s.Index) }
func (s *LocalInstallerStep) Module() string { return "software" }
func (s *LocalInstallerStep) Title() string  { return fmt.Sprintf("Instalador USB %q", s.Spec.Name) }

func (s *LocalInstallerStep) Plan(_ context.Context, env *engine.Env) (engine.PlanResult, error) {
	resolved := env.Profile.ResolvePath(s.Spec.Path)
	if !env.Sys.FileExists(resolved) {
		return engine.PlanResult{}, fmt.Errorf("instalador no encontrado en USB: %q", resolved)
	}
	return engine.PlanResult{
		Action:  engine.ActionRun,
		Summary: fmt.Sprintf("Ejecutar instalador %s (%s)", s.Spec.Name, resolved),
		Details: []string{"Argumentos: " + defaultInstallerArgsLabel(resolved, s.Spec.Args)},
	}, nil
}

func (s *LocalInstallerStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	resolved := env.Profile.ResolvePath(s.Spec.Path)
	ext := strings.ToLower(filepath.Ext(resolved))
	rawArgs := splitCommandArgs(s.Spec.Args)

	var err error
	switch ext {
	case ".msi":
		args := []string{"/i", resolved}
		if len(rawArgs) == 0 {
			args = append(args, "/qn", "/norestart")
		} else {
			args = append(args, rawArgs...)
		}
		_, err = env.Sys.RunCommand(ctx, "msiexec.exe", args...)
	case ".bat", ".cmd":
		args := append([]string{"/c", resolved}, rawArgs...)
		_, err = env.Sys.RunCommand(ctx, "cmd.exe", args...)
	default:
		_, err = env.Sys.RunCommand(ctx, resolved, rawArgs...)
	}

	if err != nil {
		return engine.StepResult{}, fmt.Errorf("instalando %q: %w", s.Spec.Name, err)
	}
	return engine.StepResult{
		Action:  engine.ActionRun,
		Status:  "OK",
		Message: fmt.Sprintf("%s instalado desde USB", s.Spec.Name),
		Changed: true,
	}, nil
}

func defaultInstallerArgsLabel(path, args string) string {
	if strings.TrimSpace(args) != "" {
		return args
	}
	if strings.EqualFold(filepath.Ext(path), ".msi") {
		return "/qn /norestart (por defecto)"
	}
	return "(sin argumentos)"
}

func splitCommandArgs(raw string) []string {
	var args []string
	var cur strings.Builder
	inQuote := false
	for _, r := range strings.TrimSpace(raw) {
		switch r {
		case '"':
			inQuote = !inQuote
		case ' ', '\t':
			if inQuote {
				cur.WriteRune(r)
			} else if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		args = append(args, cur.String())
	}
	return args
}
