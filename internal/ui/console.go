package ui

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
	"github.com/informatica/zeroclic/internal/sys"
)

// MenuChoice represents the action chosen by the technician in the main terminal menu.
type MenuChoice struct {
	Kind    string // "use" | "detail" | "create" | "edit" | "delete" | "rescan" | "exit"
	Profile *config.Profile
}

// Console renders a Matrix/Hacker-style tactical CMD interface, interactive selector, and live progress bars.
type Console struct {
	In       *bufio.Reader
	Out      io.Writer
	UseColor bool
	Version  string
	HostName string
	Elevated bool
}

// ClearScreen clears the Windows console cleanly when interactive ANSI VT is enabled.
func (c *Console) ClearScreen() {
	if c.UseColor {
		fmt.Fprint(c.Out, "\x1b[2J\x1b[H")
	}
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

func (c *Console) Bold(s string) string      { return c.c("1", s) }
func (c *Console) Matrix(s string) string    { return c.c("92", s) } // Bright phosphor green
func (c *Console) DarkGreen(s string) string { return c.c("32", s) } // Classic terminal green
func (c *Console) Green(s string) string     { return c.c("92", s) }
func (c *Console) Yellow(s string) string    { return c.c("93", s) }
func (c *Console) Red(s string) string       { return c.c("91", s) }
func (c *Console) Cyan(s string) string      { return c.c("96", s) }
func (c *Console) Dim(s string) string       { return c.c("90", s) }

const hudInnerWidth = 74

func (c *Console) boxTop() string {
	return c.DarkGreen("╔" + strings.Repeat("═", hudInnerWidth) + "╗")
}

func (c *Console) boxMid() string {
	return c.DarkGreen("╠" + strings.Repeat("═", hudInnerWidth) + "╣")
}

func (c *Console) boxBot() string {
	return c.DarkGreen("╚" + strings.Repeat("═", hudInnerWidth) + "╝")
}

func (c *Console) boxRow(rawPlain string, styled string) string {
	rLen := utf8.RuneCountInString(rawPlain)
	pad := ""
	if rLen < hudInnerWidth {
		pad = strings.Repeat(" ", hudInnerWidth-rLen)
	}
	return c.DarkGreen("║") + styled + pad + c.DarkGreen("║")
}

// PrintBanner renders the Hacker/Cyber terminal HUD and live host telemetry.
func (c *Console) PrintBanner(s sys.System, scanDirs []string, dryRun bool) {
	host, _ := s.GetHostname()
	wg, _ := s.GetWorkgroup()
	osInfo := s.GetOSInfo()
	mac := s.GetPrimaryMAC()
	c.HostName = host
	c.Elevated = s.IsElevated()

	privPlain := "PRIV: ADMIN/ROOT ELEVATED"
	privStyled := c.Matrix(privPlain)
	if !c.Elevated {
		if dryRun {
			privPlain = "PRIV: USER (MODO SIMULACION DRY-RUN)"
			privStyled = c.Yellow(privPlain)
		} else {
			privPlain = "PRIV: USER (UAC SE SOLICITARA AL APLICAR)"
			privStyled = c.Yellow(privPlain)
		}
	}

	logo := []string{
		"   ███████╗███████╗██████╗  ██████╗        ██████╗██╗     ██╗ ██████╗",
		"   ╚══███╔╝██╔════╝██╔══██╗██╔═══██╗      ██╔════╝██║     ██║██╔════╝",
		"     ███╔╝ █████╗  ██████╔╝██║   ██║█████╗██║     ██║     ██║██║     ",
		"    ███╔╝  ██╔══╝  ██╔══██╗██║   ██║╚════╝██║     ██║     ██║██║     ",
		"   ███████╗███████╗██║  ██║╚██████╔╝      ╚██████╗███████╗██║╚██████╗",
		"   ╚══════╝╚══════╝╚═╝  ╚═╝ ╚═════╝        ╚═════╝╚══════╝╚═╝ ╚═════╝",
	}

	subPlain := fmt.Sprintf("  >> USB ZERO-CLICK PROVISIONER v%s // MOTOR DECLARATIVO WINDOWS <<", c.Version)
	nodePlain := fmt.Sprintf("  [NODE] %-15s  [WG] %-12s  [MAC] %s", host, wg, mac)
	osPlain := fmt.Sprintf("  [OS  ] %s", truncateRunes(osInfo, 64))
	privLinePlain := fmt.Sprintf("  [%s]", privPlain)
	usbPlain := fmt.Sprintf("  [USB ] %s", truncateRunes(strings.Join(scanDirs, " | "), 64))

	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, c.boxTop())
	for i, line := range logo {
		styled := c.Matrix(line)
		if i >= 4 {
			styled = c.Cyan(line)
		}
		fmt.Fprintln(c.Out, c.boxRow(line, styled))
	}
	fmt.Fprintln(c.Out, c.boxMid())
	fmt.Fprintln(c.Out, c.boxRow(subPlain, c.Bold(c.Cyan(subPlain))))
	fmt.Fprintln(c.Out, c.boxMid())
	fmt.Fprintln(c.Out, c.boxRow(nodePlain, c.DarkGreen(nodePlain)))
	fmt.Fprintln(c.Out, c.boxRow(osPlain, c.DarkGreen(osPlain)))
	fmt.Fprintln(c.Out, c.boxRow(privLinePlain, "  ["+privStyled+"]"))
	fmt.Fprintln(c.Out, c.boxRow(usbPlain, c.Dim(usbPlain)))
	fmt.Fprintln(c.Out, c.boxBot())
}

// SelectMenu presents the classic interactive CMD main menu alongside discovered USB profiles.
func (c *Console) SelectMenu(discovered []config.DiscoveredProfile) MenuChoice {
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
	fmt.Fprintf(c.Out, "%s %s\n", c.Matrix("[USB ]"), c.Bold("CONFIGURACIONES GUARDADAS DETECTADAS:"))
	fmt.Fprintln(c.Out, c.DarkGreen("----------------------------------------------------------------------------"))

	if len(valid) == 0 {
		fmt.Fprintf(c.Out, "  %s No hay configuraciones guardadas en el pendrive todavía.\n", c.Yellow("[!]"))
		fmt.Fprintf(c.Out, "  %s Elige %s para crear y guardar tu primera configuración.\n", c.Dim("Tip:"), c.Cyan("[3]"))
	} else {
		for i, p := range valid {
			fmt.Fprintf(c.Out, "  %s %s %s\n",
				c.Matrix(fmt.Sprintf("[%02d]", i+1)),
				c.Bold(c.Cyan(p.Metadata.Name)),
				c.Dim(":: "+filepath.Base(p.SourcePath)),
			)
			if p.Metadata.Description != "" {
				fmt.Fprintf(c.Out, "       %s\n", p.Metadata.Description)
			}
			fmt.Fprintf(c.Out, "       %s\n", c.DarkGreen(formatBadges(p.Summary())))
		}
	}

	if len(invalid) > 0 {
		fmt.Fprintln(c.Out)
		fmt.Fprintf(c.Out, "%s %s\n", c.Red("[ERR ]"), c.Red("Archivos con errores de sintaxis/validación:"))
		for _, inv := range invalid {
			fmt.Fprintf(c.Out, "  %s %s -> %v\n", c.Red("[!]"), filepath.Base(inv.Path), inv.Err)
		}
	}

	fmt.Fprintln(c.Out, c.DarkGreen("----------------------------------------------------------------------------"))
	fmt.Fprintf(c.Out, "%s %s\n", c.Matrix("[MENU]"), c.Bold("¿QUÉ DESEAS HACER?"))
	fmt.Fprintf(c.Out, "  %s Usar configuración guardada %s\n", c.Matrix("[1]"), c.Dim("(ver usuarios/permisos y aplicar en este PC)"))
	fmt.Fprintf(c.Out, "  %s Ver detalle completo         %s\n", c.Cyan("[2]"), c.Dim("(usuarios, claves, permisos, red, impresoras)"))
	fmt.Fprintf(c.Out, "  %s Crear nueva configuración    %s\n", c.Cyan("[3]"), c.Dim("(configurar usuarios/ajustes y guardar en USB)"))
	fmt.Fprintf(c.Out, "  %s Editar configuración         %s\n", c.Cyan("[4]"), c.Dim("(agregar/modificar usuarios, permisos, red...)"))
	fmt.Fprintf(c.Out, "  %s Eliminar configuración       %s   %s Re-escanear   %s Salir\n\n",
		c.Red("[5]"), c.Dim("(borrar del USB)"), c.Cyan("[R]"), c.Dim("[0]"),
	)

	for {
		ans, err := c.ReadPrompt("opción")
		if err != nil {
			return MenuChoice{Kind: "exit"}
		}
		norm := strings.ToLower(strings.TrimSpace(ans))
		switch norm {
		case "0", "q", "exit", "salir":
			return MenuChoice{Kind: "exit"}
		case "r", "reload", "rescan":
			return MenuChoice{Kind: "rescan"}
		case "3", "n", "new", "nuevo":
			return MenuChoice{Kind: "create"}
		case "1":
			if len(valid) == 0 {
				fmt.Fprintln(c.Out, c.Yellow("[!] Primero crea una configuración con [3]."))
				continue
			}
			if prof, ok := c.pickProfile(valid, "usar en este PC"); ok {
				return MenuChoice{Kind: "use", Profile: prof}
			}
			return MenuChoice{Kind: "rescan"}
		case "2":
			if len(valid) == 0 {
				fmt.Fprintln(c.Out, c.Yellow("[!] No hay configuraciones para inspeccionar."))
				continue
			}
			if prof, ok := c.pickProfile(valid, "ver detalle completo"); ok {
				return MenuChoice{Kind: "detail", Profile: prof}
			}
			return MenuChoice{Kind: "rescan"}
		case "4":
			if len(valid) == 0 {
				fmt.Fprintln(c.Out, c.Yellow("[!] No hay configuraciones para editar."))
				continue
			}
			if prof, ok := c.pickProfile(valid, "editar"); ok {
				return MenuChoice{Kind: "edit", Profile: prof}
			}
			return MenuChoice{Kind: "rescan"}
		case "5":
			if len(valid) == 0 {
				fmt.Fprintln(c.Out, c.Yellow("[!] No hay configuraciones para eliminar."))
				continue
			}
			if prof, ok := c.pickProfile(valid, "eliminar del USB"); ok {
				return MenuChoice{Kind: "delete", Profile: prof}
			}
			return MenuChoice{Kind: "rescan"}
		default:
			fmt.Fprintln(c.Out, c.Yellow("[!] Elige 1, 2, 3, 4, 5, R o 0."))
		}
	}
}

func (c *Console) pickProfile(valid []*config.Profile, actionLabel string) (*config.Profile, bool) {
	if len(valid) == 1 {
		return valid[0], true
	}
	for {
		ans, err := c.ReadLine(c.Cyan(fmt.Sprintf("  Número de configuración para %s [01..%02d, 0=volver]: ", actionLabel, len(valid))))
		if err != nil || strings.TrimSpace(ans) == "0" {
			return nil, false
		}
		idx, convErr := strconv.Atoi(strings.TrimSpace(ans))
		if convErr == nil && idx >= 1 && idx <= len(valid) {
			return valid[idx-1], true
		}
		fmt.Fprintln(c.Out, c.Yellow("  [!] Número fuera de rango."))
	}
}

func formatBadges(s config.Summary) string {
	var parts []string
	if s.HasHostname {
		parts = append(parts, "[HOST]")
	}
	if s.HasCloudFix {
		parts = append(parts, "[ONEDRIVE:OFF]")
	}
	if s.BloatwareApps > 0 {
		parts = append(parts, fmt.Sprintf("[BLOAT:-%d]", s.BloatwareApps))
	}
	if s.HasTweaks {
		parts = append(parts, "[TWEAKS]")
	}
	if s.Users > 0 {
		parts = append(parts, fmt.Sprintf("[USERS:%d]", s.Users))
	}
	if s.Interfaces > 0 {
		parts = append(parts, fmt.Sprintf("[NET:%d]", s.Interfaces))
	}
	if s.SharedFolders > 0 {
		parts = append(parts, fmt.Sprintf("[SMB:%d]", s.SharedFolders))
	}
	if s.NetworkDrives > 0 {
		parts = append(parts, fmt.Sprintf("[MAP:%d]", s.NetworkDrives))
	}
	if s.DriverPaths > 0 {
		parts = append(parts, fmt.Sprintf("[DRV:%d]", s.DriverPaths))
	}
	if s.Printers > 0 {
		parts = append(parts, fmt.Sprintf("[PRN:%d]", s.Printers))
	}
	if s.SoftwarePackages > 0 {
		parts = append(parts, fmt.Sprintf("[APP:%d]", s.SoftwarePackages))
	}
	if s.PostCommands > 0 {
		parts = append(parts, fmt.Sprintf("[CMD:%d]", s.PostCommands))
	}
	if len(parts) == 0 {
		return "[VACIO]"
	}
	return strings.Join(parts, " ")
}

// PrintPlan renders the evaluated PlanResult list cleanly before execution.
func (c *Console) PrintPlan(p *config.Profile, planned []engine.PlannedStep) {
	fmt.Fprintln(c.Out)
	fmt.Fprintf(c.Out, "%s %s\n", c.Matrix("[PLAN]"), c.Bold(c.Cyan(p.Metadata.Name)))
	fmt.Fprintln(c.Out, c.DarkGreen("----------------------------------------------------------------------------"))
	for i, ps := range planned {
		badge := c.formatActionBadge(ps.Plan.Action)
		if ps.Err != nil {
			badge = c.Red("[ERROR     ]")
		}
		summary := ps.Plan.Summary
		if ps.Err != nil {
			summary = ps.Err.Error()
		}
		fmt.Fprintf(c.Out, "  %s %s %s\n", c.Dim(fmt.Sprintf("%02d.", i+1)), badge, c.Bold(ps.Step.Title()))
		fmt.Fprintf(c.Out, "      %s\n", summary)
		for _, d := range ps.Plan.Details {
			fmt.Fprintf(c.Out, "        %s %s\n", c.DarkGreen(">"), c.Dim(d))
		}
	}
	fmt.Fprintln(c.Out, c.DarkGreen("----------------------------------------------------------------------------"))
}

func (c *Console) formatActionBadge(a engine.ActionKind) string {
	switch a {
	case engine.ActionCreate:
		return c.Matrix("[CREAR     ]")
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
	fmt.Fprintf(c.Out, "  %s %s\n", c.Matrix("[1]"), c.Bold("EJECUTAR APROVISIONAMIENTO REAL (solicitará UAC si falta)"))
	fmt.Fprintf(c.Out, "  %s %s\n", c.Yellow("[2]"), "SIMULAR EN MODO DRY-RUN (sin modificar el equipo)")
	fmt.Fprintf(c.Out, "  %s %s\n\n", c.Dim("[0]"), "Volver al menú principal")
	for {
		ans, err := c.ReadPrompt("acción [1]")
		if err != nil || ans == "0" {
			return "back"
		}
		if ans == "" || ans == "1" {
			return "apply"
		}
		if ans == "2" {
			return "dry-run"
		}
		fmt.Fprintln(c.Out, c.Yellow("[!] Ingresa 1, 2 o 0."))
	}
}

// ConsoleObserver prints live cyber-style step progress and a dynamic bar during Engine.Execute.
type ConsoleObserver struct {
	Con *Console
}

func (o *ConsoleObserver) OnStepStart(idx, total int, ps engine.PlannedStep) {
	bar := renderBar(idx, total, 12)
	fmt.Fprintf(o.Con.Out, "  %s %s %-44s ",
		o.Con.DarkGreen(fmt.Sprintf("[%02d/%02d]", idx, total)),
		o.Con.Matrix(bar),
		truncateRunes(ps.Step.Title(), 44),
	)
}

func (o *ConsoleObserver) OnStepDone(_, _ int, res engine.StepResult) {
	ms := res.Duration.Milliseconds()
	switch res.Status {
	case "OK":
		fmt.Fprintf(o.Con.Out, "%s %s\n", o.Con.Matrix("[+OK]"), o.Con.Dim(fmt.Sprintf("(%dms) %s", ms, res.Message)))
	case "SKIPPED":
		fmt.Fprintf(o.Con.Out, "%s %s\n", o.Con.Dim("[~OMIT]"), o.Con.Dim(res.Message))
	case "DRY_RUN":
		fmt.Fprintf(o.Con.Out, "%s %s\n", o.Con.Yellow("[*DRY]"), o.Con.Dim(res.Message))
	case "FAILED":
		fmt.Fprintf(o.Con.Out, "%s %s\n", o.Con.Red("[!ERR]"), o.Con.Red(res.Message))
	default:
		fmt.Fprintf(o.Con.Out, "[%s]\n", res.Status)
	}
}

func renderBar(cur, total, width int) string {
	if total <= 0 {
		total = 1
	}
	filled := (cur * width) / total
	if filled > width {
		filled = width
	}
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

// PrintReport displays the final summary and audit log location.
func (c *Console) PrintReport(r engine.ExecutionReport) {
	elapsed := r.FinishedAt.Sub(r.StartedAt).Round(10_000_000)
	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, c.boxTop())
	var statusPlain, statusStyled string
	if r.DryRun {
		statusPlain = fmt.Sprintf("  [*] SIMULACIÓN DRY-RUN COMPLETADA (%s)", elapsed)
		statusStyled = c.Yellow(c.Bold(statusPlain))
	} else if r.Failed > 0 {
		statusPlain = fmt.Sprintf("  [!] APROVISIONAMIENTO FINALIZADO CON ERRORES (%s)", elapsed)
		statusStyled = c.Red(c.Bold(statusPlain))
	} else {
		statusPlain = fmt.Sprintf("  [+] EQUIPO APROVISIONADO Y LISTO PARA PRODUCCIÓN (%s)", elapsed)
		statusStyled = c.Matrix(c.Bold(statusPlain))
	}
	fmt.Fprintln(c.Out, c.boxRow(statusPlain, statusStyled))
	fmt.Fprintln(c.Out, c.boxMid())

	pLine := fmt.Sprintf("  PERFIL   : %s", truncateRunes(r.ProfileName, 60))
	fmt.Fprintln(c.Out, c.boxRow(pLine, c.Cyan(pLine)))

	var statsLine string
	if r.DryRun {
		statsLine = fmt.Sprintf("  RESUMEN  : Simulados=%d  |  Omitidos=%d  |  Errores=%d", r.DryRunCount, r.Skipped, r.Failed)
	} else {
		statsLine = fmt.Sprintf("  RESUMEN  : Aplicados=%d  |  Omitidos=%d  |  Errores=%d", r.Succeeded, r.Skipped, r.Failed)
	}
	fmt.Fprintln(c.Out, c.boxRow(statsLine, c.DarkGreen(statsLine)))

	if r.LogPath != "" {
		logLine := fmt.Sprintf("  LOG USB  : %s", truncateRunes(r.LogPath, 60))
		fmt.Fprintln(c.Out, c.boxRow(logLine, c.Dim(logLine)))
	}
	if r.NeedsReboot && !r.DryRun {
		rebLine := "  REINICIO : Requerido para aplicar Hostname / Drivers / Grupo"
		fmt.Fprintln(c.Out, c.boxRow(rebLine, c.Yellow(rebLine)))
	}
	fmt.Fprintln(c.Out, c.boxBot())
}

// ReadPrompt renders a hacker-style shell prompt and reads input.
func (c *Console) ReadPrompt(hint string) (string, error) {
	host := c.HostName
	if host == "" {
		host = "win-pc"
	}
	sigil := "$"
	if c.Elevated {
		sigil = "#"
	}
	prompt := fmt.Sprintf("%s%s%s ",
		c.Matrix("zeroclic@"+strings.ToLower(host)),
		c.Dim(":"+hint),
		c.Cyan(sigil),
	)
	return c.ReadLine(prompt)
}

// ReadLine displays a prompt and returns the trimmed input line.
func (c *Console) ReadLine(prompt string) (string, error) {
	fmt.Fprint(c.Out, prompt)
	line, err := c.In.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	cleaned := strings.TrimPrefix(strings.TrimSpace(line), "\uFEFF")
	return strings.TrimSpace(cleaned), nil
}

// WaitForExit pauses interactively when launched by double-click from Explorer/USB.
func (c *Console) WaitForExit() {
	fmt.Fprintln(c.Out)
	_, _ = c.ReadLine(c.Dim("Presiona ENTER para salir..."))
}

func truncateRunes(s string, max int) string {
	if max <= 3 || utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max-3]) + "..."
}
