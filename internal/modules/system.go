package modules

import (
	"context"
	"fmt"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
	"github.com/informatica/zeroclic/internal/state"
	"github.com/informatica/zeroclic/internal/sys"
)

// HostnameStep configures the Windows computer name deterministically.
type HostnameStep struct {
	Pattern string
}

func (s *HostnameStep) ID() string     { return "system.hostname" }
func (s *HostnameStep) Module() string { return "system" }
func (s *HostnameStep) Title() string  { return "Asignación de nombre de equipo (Hostname)" }

func (s *HostnameStep) resolveTarget(env *engine.Env, commitSeq bool) (target string, seqNote string, err error) {
	if strings.TrimSpace(env.HostnameOverride) != "" {
		raw := strings.TrimSpace(env.HostnameOverride)
		t := expandHostnameTemplates(raw, env.Sys)
		if state.HasSeqToken(t) {
			t, seqNote, err = resolveSeqWithStore(env, t, commitSeq)
			if err != nil {
				return "", "", err
			}
		}
		if err := config.ValidateHostnamePattern(t); err != nil {
			return "", "", err
		}
		return t, seqNote, nil
	}

	raw := strings.TrimSpace(s.Pattern)
	if strings.EqualFold(raw, "@prompt") {
		if !env.Interactive || env.PromptFn == nil {
			return "", "", fmt.Errorf("hostname configurado como @prompt pero no se proporcionó --hostname en modo automático")
		}
		ans, pErr := env.PromptFn("Ingresa el nuevo nombre de equipo (Hostname, máx. 15 caracteres)", false)
		if pErr != nil {
			return "", "", pErr
		}
		raw = strings.TrimSpace(ans)
	}

	t := expandHostnameTemplates(raw, env.Sys)
	if state.HasSeqToken(t) {
		t, seqNote, err = resolveSeqWithStore(env, t, commitSeq)
		if err != nil {
			return "", "", err
		}
	}
	t = strings.TrimRight(truncateAt(t, 15), "-")
	if err := config.ValidateHostnamePattern(t); err != nil {
		return "", "", err
	}
	return t, seqNote, nil
}

func resolveSeqWithStore(env *engine.Env, pattern string, commit bool) (string, string, error) {
	if env.State != nil {
		resolved, pKey, num, reused, err := env.State.ResolveSequence(pattern, env.Sys.GetPrimaryMAC(), env.Sys.GetBIOSSerial(), commit)
		if err != nil {
			return "", "", err
		}
		if reused {
			return resolved, fmt.Sprintf("Hostname %s reutilizado por hardware registrado (%s)", resolved, pKey), nil
		}
		return resolved, fmt.Sprintf("Secuencia USB [%s] -> #%d", pKey, num), nil
	}
	return state.SampleSeqPattern(pattern), "Secuencia USB (sin estado persistente)", nil
}

func expandHostnameTemplates(pattern string, s sys.System) string {
	out := pattern
	if strings.Contains(out, "{SERIAL}") {
		serial := s.GetBIOSSerial()
		if len(serial) > 6 {
			serial = serial[len(serial)-6:]
		}
		if serial == "" {
			serial = "PC0001"
		}
		out = strings.ReplaceAll(out, "{SERIAL}", serial)
	}
	if strings.Contains(out, "{MAC4}") {
		mac := s.GetPrimaryMAC()
		if len(mac) > 4 {
			mac = mac[len(mac)-4:]
		}
		if mac == "" {
			mac = "0000"
		}
		out = strings.ReplaceAll(out, "{MAC4}", mac)
	}
	// Preserve {SEQ[:N]} length until ResolveSequence substitutes digits.
	if !state.HasSeqToken(out) {
		out = strings.TrimRight(truncateAt(out, 15), "-")
	}
	return out
}

func (s *HostnameStep) Plan(_ context.Context, env *engine.Env) (engine.PlanResult, error) {
	target, seqNote, err := s.resolveTarget(env, false)
	if err != nil {
		return engine.PlanResult{}, err
	}
	active, _ := env.Sys.GetHostname()
	pending, hasPending, _ := env.Sys.RegGetString(sys.HKLM, `SYSTEM\CurrentControlSet\Control\ComputerName\ComputerName`, "ComputerName")

	if strings.EqualFold(active, target) {
		env.AssignedHostname = active
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("El hostname actual ya es %q", active),
		}, nil
	}
	if hasPending && strings.EqualFold(pending, target) {
		env.AssignedHostname = pending
		return engine.PlanResult{
			Action:      engine.ActionSkip,
			Summary:     fmt.Sprintf("El hostname %q ya está asignado y pendiente de reinicio (actual: %q)", pending, active),
			NeedsReboot: true,
		}, nil
	}

	details := []string{"Rename-Computer -NewName " + target, "Requiere reinicio para aplicarse"}
	if seqNote != "" {
		details = append([]string{seqNote}, details...)
	}
	return engine.PlanResult{
		Action:      engine.ActionUpdate,
		Summary:     fmt.Sprintf("Cambiar hostname de %q a %q", active, target),
		Details:     details,
		NeedsReboot: true,
	}, nil
}

func (s *HostnameStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	target, _, err := s.resolveTarget(env, false)
	if err != nil {
		return engine.StepResult{}, err
	}
	script := fmt.Sprintf("Rename-Computer -NewName %s -Force -ErrorAction Stop", psQuote(target))
	if _, err := env.Sys.RunPowerShell(ctx, script); err != nil {
		return engine.StepResult{}, err
	}
	// Advance USB sequence counter only after Rename-Computer succeeds.
	if state.HasSeqToken(s.Pattern) || state.HasSeqToken(env.HostnameOverride) {
		_, _, _ = s.resolveTarget(env, true)
	}
	env.AssignedHostname = target
	return engine.StepResult{
		Action:      engine.ActionUpdate,
		Status:      "OK",
		Message:     fmt.Sprintf("Hostname configurado como %q (se aplicará tras reiniciar)", target),
		Changed:     true,
		NeedsReboot: true,
	}, nil
}

// WorkgroupStep assigns the Windows Workgroup name if different from current.
type WorkgroupStep struct {
	Workgroup string
}

func (s *WorkgroupStep) ID() string     { return "system.workgroup" }
func (s *WorkgroupStep) Module() string { return "system" }
func (s *WorkgroupStep) Title() string  { return "Configuración de grupo de trabajo (Workgroup)" }

func (s *WorkgroupStep) Plan(_ context.Context, env *engine.Env) (engine.PlanResult, error) {
	current, err := env.Sys.GetWorkgroup()
	target := strings.TrimSpace(s.Workgroup)
	if err == nil && strings.EqualFold(current, target) {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("El equipo ya pertenece al grupo %q", current),
		}, nil
	}
	return engine.PlanResult{
		Action:      engine.ActionUpdate,
		Summary:     fmt.Sprintf("Cambiar grupo de trabajo de %q a %q", current, target),
		NeedsReboot: true,
	}, nil
}

func (s *WorkgroupStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	target := strings.TrimSpace(s.Workgroup)
	script := fmt.Sprintf("Add-Computer -WorkgroupName %s -Force -ErrorAction Stop", psQuote(target))
	if _, err := env.Sys.RunPowerShell(ctx, script); err != nil {
		return engine.StepResult{}, err
	}
	return engine.StepResult{
		Action:      engine.ActionUpdate,
		Status:      "OK",
		Message:     fmt.Sprintf("Grupo de trabajo actualizado a %q", target),
		Changed:     true,
		NeedsReboot: true,
	}, nil
}

// TimezoneStep configures the Windows system timezone using tzutil.
type TimezoneStep struct {
	Timezone string
}

func (s *TimezoneStep) ID() string     { return "system.timezone" }
func (s *TimezoneStep) Module() string { return "system" }
func (s *TimezoneStep) Title() string  { return "Zona horaria del sistema" }

func (s *TimezoneStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	target := strings.TrimSpace(s.Timezone)
	res, err := env.Sys.RunCommand(ctx, "tzutil.exe", "/g")
	if err == nil && strings.EqualFold(strings.TrimSpace(res.Stdout), target) {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("La zona horaria ya es %q", target),
		}, nil
	}
	return engine.PlanResult{
		Action:  engine.ActionUpdate,
		Summary: fmt.Sprintf("Establecer zona horaria %q", target),
	}, nil
}

func (s *TimezoneStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	target := strings.TrimSpace(s.Timezone)
	if _, err := env.Sys.RunCommand(ctx, "tzutil.exe", "/s", target); err != nil {
		return engine.StepResult{}, err
	}
	return engine.StepResult{
		Action:  engine.ActionUpdate,
		Status:  "OK",
		Message: fmt.Sprintf("Zona horaria establecida a %q", target),
		Changed: true,
	}, nil
}

// PowerPlanStep sets the active Windows power scheme via powercfg.
type PowerPlanStep struct {
	PlanName string
}

func (s *PowerPlanStep) ID() string     { return "system.power_plan" }
func (s *PowerPlanStep) Module() string { return "system" }
func (s *PowerPlanStep) Title() string  { return "Plan de energía del sistema" }

func powerPlanGUID(name string) (string, string, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "balanced":
		return "381b4222-f694-41f0-9685-ff5bb260df2e", "Equilibrado", nil
	case "high_performance":
		return "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c", "Alto rendimiento", nil
	case "power_saver":
		return "a1841308-3541-4fab-bc81-f71556f20b4a", "Economizador", nil
	default:
		return "", "", fmt.Errorf("plan de energía desconocido: %q", name)
	}
}

func (s *PowerPlanStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	guid, label, err := powerPlanGUID(s.PlanName)
	if err != nil {
		return engine.PlanResult{}, err
	}
	res, err := env.Sys.RunCommand(ctx, "powercfg.exe", "/getactivescheme")
	if err == nil && strings.Contains(strings.ToLower(res.Stdout), guid) {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("El plan %q ya está activo", label),
		}, nil
	}
	return engine.PlanResult{
		Action:  engine.ActionUpdate,
		Summary: fmt.Sprintf("Activar plan de energía %q (%s)", label, guid),
	}, nil
}

func (s *PowerPlanStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	guid, label, err := powerPlanGUID(s.PlanName)
	if err != nil {
		return engine.StepResult{}, err
	}
	if _, err := env.Sys.RunCommand(ctx, "powercfg.exe", "/setactive", guid); err != nil {
		return engine.StepResult{}, err
	}
	return engine.StepResult{
		Action:  engine.ActionUpdate,
		Status:  "OK",
		Message: fmt.Sprintf("Plan de energía activo: %s", label),
		Changed: true,
	}, nil
}
