package ui

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
	"github.com/informatica/zeroclic/internal/sys"
)

// Console renders clean interactive menus, declarative plans, and execution progress.
type Console struct {
	In       *bufio.Reader
	Out      io.Writer
	UseColor bool
	Version  string
}

// NewConsole constructs a Console attached to stdin/stdout.
func NewConsole(version string, useColor bool) *Console {
	return &Console{
		In:       bufio.NewReader(os.Stdin),
		Out:      os.Stdout,
		UseColor: useColor,
		Version:  version,
	}
}

func (c *Console) c(code, text string) string {
	if !c.UseColor {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (c *Console) Bold(s string) string   { return c.c("1", s) }
func (c *Console) Green(s string) string  { return c.c("32", s) }
func (c *Console) Yellow(s string) string { return c.c("33", s) }
func (c *Console) Red(s string) string    { return c.c("31", s) }
func (c *Console) Cyan(s string) string   { return c.c("36", s) }
func (c *Console) Dim(s string) string    { return c.c("90", s) }

// PrintBanner renders the startup header and current machine diagnostics.
func (c *Console) PrintBanner(s sys.System, scanDirs []string, dryRun bool) {
	host, _ := s.GetHostname()
	wg, _ := s.GetWorkgroup()
	osInfo := s.GetOSInfo()
	elevLabel := c.Green("ADMINISTRADOR")
	if !s.IsElevated() {
		if dryRun {
			elevLabel = c.Yellow("USUARIO ESTÁNDAR (Dry-Run)")
		} else {
			elevLabel = c.Yellow("SIN ELEVAR (se solicitará UAC al aplicar)")
		}
	}

	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, c.Cyan("========================================================================"))
	fmt.Fprintf(c.Out, "  %s  %s\n", c.Bold("ZERO-CLIC"), c.Dim("Motor Declarativo de Post-Instalación Windows v"+c.Version))
	fmt.Fprintln(c.Out, c.Cyan("========================================================================"))
	fmt.Fprintf(c.Out, "  Equipo     : %s (Grupo: %s)\n", c.Bold(host), wg)
	fmt.Fprintf(c.Out, "  Sistema    : %s\n", osInfo)
	fmt.Fprintf(c.Out, "  Privilegios: %s\n", elevLabel)
	fmt.Fprintf(c.Out, "  Origen USB : %s\n", strings.Join(scanDirs, " | "))
	fmt.Fprintln(c.Out, c.Cyan("------------------------------------------------------------------------"))
}

// SelectProfile presents an interactive numbered list of discovered profiles.
// Returns (selected, true) or (nil, false) if the user chooses to exit.
func (c *Console) SelectProfile(discovered []config.DiscoveredProfile) (*config.Profile, bool) {
	var valid []*config.Profile
	var invalid []config.DiscoveredProfile

	for _, d := range discovered {
		if d.Err != nil {
			invalid = append(invalid, d)
		} else if d.Profile != nil {
			valid = append(valid, d.Profile)
		}
	}

	fmt.Fprintln(c.Out)
	if len(valid) == 0 {
		fmt.Fprintln(c.Out, c.Red("No se encontraron perfiles válidos (.yaml, .yml, .json) junto al ejecutable."))
	} else {
		fmt.Fprintln(c.Out, c.Bold("Perfiles disponibles:"))
		fmt.Fprintln(c.Out)
		for i, p := range valid {
			fmt.Fprintf(c.Out, "  %s %s %s\n",
				c.Cyan(fmt.Sprintf("[%d]", i+1)),
				c.Bold(p.Metadata.Name),
				c.Dim("("+filepath.Base(p.SourcePath)+")"),
			)
			if p.Metadata.Description != "" {
				fmt.Fprintf(c.Out, "      %s\n", p.Metadata.Description)
			}
			fmt.Fprintf(c.Out, "      %s\n", c.Dim(formatSummaryLine(p.Summary())))
		}
	}

	if len(invalid) > 0 {
		fmt.Fprintln(c.Out)
		fmt.Fprintln(c.Out, c.Yellow("Perfiles con errores de sintaxis/validación:"))
		for _, inv := range invalid {
			fmt.Fprintf(c.Out, "  %s %s -> %v\n", c.Red("[!]"), filepath.Base(inv.Path), inv.Err)
		}
	}

	if len(valid) == 0 {
		return nil, false
	}

	fmt.Fprintln(c.Out)
	fmt.Fprintf(c.Out, "  %s Salir\n\n", c.Dim("[0]"))

	for {
		ans, err := c.ReadLine("Selecciona el número de perfil: ")
		if err != nil {
			return nil, false
		}
		if ans == "0" || strings.EqualFold(ans, "q") || strings.EqualFold(ans, "salir") {
			return nil, false
		}
		idx, err := strconv.Atoi(ans)
		if err == nil && idx >= 1 && idx <= len(valid) {
			return valid[idx-1], true
		}
		fmt.Fprintln(c.Out, c.Yellow("Opción inválida. Ingresa un número de la lista o 0 para salir."))
	}
}

func formatSummaryLine(s config.Summary) string {
	var parts []string
	if s.HasHostname {
		parts = append(parts, "Hostname")
	}
	if s.HasCloudFix {
		parts = append(parts, "Desvincular OneDrive")
	}
	if s.BloatwareApps > 0 {
		parts = append(parts, fmt.Sprintf("%d bloatware", s.BloatwareApps))
	}
	if s.Users > 0 {
		parts = append(parts, fmt.Sprintf("%d usuarios", s.Users))
	}
	if s.Interfaces > 0 {
		parts = append(parts, fmt.Sprintf("%d red/IP", s.Interfaces))
	}
	if s.SharedFolders > 0 {
		parts = append(parts, fmt.Sprintf("%d compartidas", s.SharedFolders))
	}
	if s.NetworkDrives > 0 {
		parts = append(parts, fmt.Sprintf("%d unidades red", s.NetworkDrives))
	}
	if s.DriverPaths > 0 {
		parts = append(parts, fmt.Sprintf("%d rutas drivers", s.DriverPaths))
	}
	if s.Printers > 0 {
		parts = append(parts, fmt.Sprintf("%d impresoras", s.Printers))
	}
	if len(parts) == 0 {
		return "Sin acciones declaradas"
	}
	return strings.Join(parts, " | ")
}

// PrintPlan renders the evaluated PlanResult list cleanly before execution.
func (c *Console) PrintPlan(p *config.Profile, planned []engine.PlannedStep) {
	fmt.Fprintln(c.Out)
	fmt.Fprintf(c.Out, "%s %s\n", c.Bold("Plan declarativo para:"), c.Cyan(p.Metadata.Name))
	fmt.Fprintln(c.Out, c.Dim("------------------------------------------------------------------------"))
	for i, ps := range planned {
		badge := c.formatActionBadge(ps.Plan.Action)
		if ps.Err != nil {
			badge = c.Red("[ERROR     ]")
		}
		summary := ps.Plan.Summary
		if ps.Err != nil {
			summary = ps.Err.Error()
		}
		fmt.Fprintf(c.Out, "  %2d. %s %s\n", i+1, badge, c.Bold(ps.Step.Title()))
		fmt.Fprintf(c.Out, "      %s\n", summary)
		for _, d := range ps.Plan.Details {
			fmt.Fprintf(c.Out, "        %s %s\n", c.Dim("-"), c.Dim(d))
		}
	}
	fmt.Fprintln(c.Out, c.Dim("------------------------------------------------------------------------"))
}

func (c *Console) formatActionBadge(a engine.ActionKind) string {
	switch a {
	case engine.ActionCreate:
		return c.Green("[CREAR     ]")
	case engine.ActionUpdate:
		return c.Cyan("[ACTUALIZAR]")
	case engine.ActionDelete:
		return c.Red("[ELIMINAR  ]")
	case engine.ActionRun:
		return c.Cyan("[EJECUTAR  ]")
	case engine.ActionSkip:
		return c.Dim("[OMITIR    ]")
	default:
		return "[PENDIENTE ]"
	}
}

// ConfirmExecution asks whether to apply, simulate (dry-run), or cancel.
// Returns ("apply" | "dry-run" | "back").
func (c *Console) ConfirmExecution(defaultDryRun bool) string {
	if defaultDryRun {
		ans, err := c.ReadLine("¿Ejecutar simulación Dry-Run de este plan? [S/n]: ")
		if err != nil || strings.EqualFold(ans, "n") || strings.EqualFold(ans, "no") {
			return "back"
		}
		return "dry-run"
	}
	fmt.Fprintln(c.Out)
	fmt.Fprintf(c.Out, "  %s Aplicar cambios al sistema ahora\n", c.Green("[1]"))
	fmt.Fprintf(c.Out, "  %s Simular (Dry-Run, sin modificar el equipo)\n", c.Yellow("[2]"))
	fmt.Fprintf(c.Out, "  %s Volver / Cancelar\n\n", c.Dim("[0]"))
	for {
		ans, err := c.ReadLine("Elige una acción [1]: ")
		if err != nil || ans == "0" {
			return "back"
		}
		if ans == "" || ans == "1" {
			return "apply"
		}
		if ans == "2" {
			return "dry-run"
		}
		fmt.Fprintln(c.Out, c.Yellow("Ingresa 1, 2 o 0."))
	}
}

// ConsoleObserver prints live step progress during Engine.Execute.
type ConsoleObserver struct {
	Con *Console
}

func (o *ConsoleObserver) OnStepStart(idx, total int, ps engine.PlannedStep) {
	fmt.Fprintf(o.Con.Out, "  [%d/%d] %-48s ", idx, total, ps.Step.Title())
}

func (o *ConsoleObserver) OnStepDone(_, _ int, res engine.StepResult) {
	ms := res.Duration.Milliseconds()
	switch res.Status {
	case "OK":
		fmt.Fprintf(o.Con.Out, "%s %s\n", o.Con.Green("OK"), o.Con.Dim(fmt.Sprintf("(%dms) - %s", ms, res.Message)))
	case "SKIPPED":
		fmt.Fprintf(o.Con.Out, "%s %s\n", o.Con.Dim("OMITIDO"), o.Con.Dim("- "+res.Message))
	case "DRY_RUN":
		fmt.Fprintf(o.Con.Out, "%s %s\n", o.Con.Yellow("DRY-RUN"), o.Con.Dim("- "+res.Message))
	case "FAILED":
		fmt.Fprintf(o.Con.Out, "%s %s\n", o.Con.Red("ERROR"), o.Con.Red("- "+res.Message))
	default:
		fmt.Fprintf(o.Con.Out, "%s\n", res.Status)
	}
}

// PrintReport displays the final summary and audit log location.
func (c *Console) PrintReport(r engine.ExecutionReport) {
	elapsed := r.FinishedAt.Sub(r.StartedAt).Round(10_000_000)
	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, c.Cyan("========================================================================"))
	if r.DryRun {
		fmt.Fprintf(c.Out, "  %s (%s)\n", c.Yellow("SIMULACIÓN DRY-RUN COMPLETADA"), elapsed)
	} else if r.Failed > 0 {
		fmt.Fprintf(c.Out, "  %s (%s)\n", c.Red("APROVISIONAMIENTO FINALIZADO CON ERRORES"), elapsed)
	} else {
		fmt.Fprintf(c.Out, "  %s (%s)\n", c.Green("APROVISIONAMIENTO COMPLETADO EXITOSAMENTE"), elapsed)
	}
	fmt.Fprintln(c.Out, c.Cyan("------------------------------------------------------------------------"))
	fmt.Fprintf(c.Out, "  Perfil     : %s\n", r.ProfileName)
	if r.DryRun {
		fmt.Fprintf(c.Out, "  Simulados  : %d | Omitidos: %d | Errores: %d\n", r.DryRunCount, r.Skipped, r.Failed)
	} else {
		fmt.Fprintf(c.Out, "  Aplicados  : %d | Omitidos: %d | Errores: %d\n", r.Succeeded, r.Skipped, r.Failed)
	}
	if r.LogPath != "" {
		fmt.Fprintf(c.Out, "  Log USB    : %s\n", r.LogPath)
	}
	if r.NeedsReboot && !r.DryRun {
		fmt.Fprintf(c.Out, "  %s\n", c.Yellow("AVISO: Se requiere reiniciar Windows para aplicar nombre de equipo/drivers."))
	}
	fmt.Fprintln(c.Out, c.Cyan("========================================================================"))
}

// ReadLine displays a prompt and returns the trimmed input line.
func (c *Console) ReadLine(prompt string) (string, error) {
	fmt.Fprint(c.Out, prompt)
	line, err := c.In.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// WaitForExit pauses interactively when launched by double-click from Explorer/USB.
func (c *Console) WaitForExit() {
	fmt.Fprintln(c.Out)
	_, _ = c.ReadLine("Presiona ENTER para salir...")
}
