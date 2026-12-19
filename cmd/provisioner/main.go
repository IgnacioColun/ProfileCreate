//go:build windows

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
	"github.com/informatica/zeroclic/internal/modules"
	"github.com/informatica/zeroclic/internal/state"
	"github.com/informatica/zeroclic/internal/sys"
	"github.com/informatica/zeroclic/internal/ui"
)

const appVersion = "1.4.0"

type cliOptions struct {
	ProfileArg  string
	ProfilesDir string
	DryRun      bool
	Auto        bool
	Confirmed   bool
	Validate    bool
	NewProfile  bool
	NoPause     bool
	Hostname    string
	LogFile     string
	ShowVersion bool
}

func parseFlags() cliOptions {
	var opts cliOptions
	flag.StringVar(&opts.ProfileArg, "profile", "", "Ruta o nombre del archivo de perfil (.yaml/.yml/.json)")
	flag.StringVar(&opts.ProfilesDir, "profiles-dir", "", "Carpeta donde buscar perfiles (por defecto junto al .exe)")
	flag.BoolVar(&opts.DryRun, "dry-run", false, "Simula los pasos sin modificar Windows")
	flag.BoolVar(&opts.Auto, "auto", false, "Ejecución cero-clics sin pedir confirmaciones interactivas")
	flag.BoolVar(&opts.Auto, "yes", false, "Alias de --auto")
	flag.BoolVar(&opts.Confirmed, "confirmed", false, "Uso interno tras elevación UAC para aplicar sin re-confirmar")
	flag.BoolVar(&opts.Validate, "validate", false, "Valida la sintaxis y esquema de los perfiles y termina")
	flag.BoolVar(&opts.NewProfile, "new-profile", false, "Abre el asistente interactivo en CMD para crear un perfil YAML")
	flag.BoolVar(&opts.NoPause, "no-pause", false, "No esperar ENTER al finalizar")
	flag.StringVar(&opts.Hostname, "hostname", "", "Sobrescribe system.hostname del perfil seleccionado")
	flag.StringVar(&opts.LogFile, "log-file", "", "Ruta personalizada del archivo de log")
	flag.BoolVar(&opts.ShowVersion, "version", false, "Muestra la versión del programa")
	flag.Parse()
	return opts
}

func main() {
	os.Exit(run())
}

func run() int {
	opts := parseFlags()
	if opts.ShowVersion {
		fmt.Printf("ProfileCreate v%s\n", appVersion)
		return 0
	}

	useColor := sys.InitConsole("ProfileCreate v" + appVersion + " // Terminal de Aprovisionamiento Windows")
	con := ui.NewConsole(appVersion, useColor)
	sysObj := sys.NewWindowsSystem()

	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	cwd, _ := os.Getwd()

	scanDirs := buildScanDirs(opts.ProfilesDir, exeDir, cwd)

	if opts.Validate {
		return runValidate(con, opts, scanDirs)
	}

	if !opts.Auto {
		con.PrintBanner(sysObj, scanDirs, opts.DryRun)
	}

	if opts.NewProfile {
		discovered := config.DiscoverProfiles(scanDirs...)
		var existing []*config.Profile
		for _, d := range discovered {
			if d.Err == nil && d.Profile != nil {
				existing = append(existing, d.Profile)
			}
		}
		prof, err := ui.RunProfileWizard(con, scanDirs[0], existing...)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", con.Red("[!ERR]"), err)
			maybePause(con, opts)
			return 1
		}
		if prof == nil {
			return 0
		}
		code, _ := executeProfileFlow(con, sysObj, opts, prof)
		return code
	}

	usbStore, _ := state.LoadStore(exeDir)

	var selected *config.Profile
	var err error
	if strings.TrimSpace(opts.ProfileArg) != "" {
		selected, err = resolveRequestedProfile(opts.ProfileArg, scanDirs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", con.Red("Error:"), err)
			maybePause(con, opts)
			return 1
		}
	} else {
		if opts.Auto {
			fmt.Fprintf(os.Stderr, "%s --auto requiere especificar --profile <archivo.yaml>\n", con.Red("Error:"))
			return 1
		}
		firstDraw := true
		for {
			if !firstDraw {
				con.ClearScreen()
				con.PrintBanner(sysObj, scanDirs, opts.DryRun)
			}
			firstDraw = false
			discovered := config.DiscoverProfiles(scanDirs...)
			choice := con.SelectMenu(discovered)
			switch choice.Kind {
			case "exit":
				return 0
			case "rescan":
				usbStore, _ = state.LoadStore(exeDir)
				continue
			case "sequences":
				ui.RunSequencesAndInventoryMenu(con, usbStore, exeDir)
				continue
			case "diag":
				ui.ShowHardwareDiagnostics(context.Background(), con, sysObj)
				continue
			case "create":
				var existing []*config.Profile
				for _, d := range discovered {
					if d.Err == nil && d.Profile != nil {
						existing = append(existing, d.Profile)
					}
				}
				created, wizErr := ui.RunProfileWizard(con, scanDirs[0], existing...)
				if wizErr != nil {
					fmt.Fprintf(os.Stderr, "%s %v\n", con.Red("[!ERR]"), wizErr)
					con.WaitForExit()
					continue
				}
				if created != nil {
					ans, _ := con.ReadLine("¿Usar/previsualizar esta configuración ahora en este PC? [S/n]: ")
					if !strings.EqualFold(ans, "n") && !strings.EqualFold(ans, "no") {
						code, back := runSelectedInteractive(con, sysObj, opts, created)
						if !back {
							return code
						}
					}
				}
				continue
			case "detail":
				con.ClearScreen()
				con.PrintProfileDetail(choice.Profile)
				fmt.Fprintln(con.Out)
				fmt.Fprintf(con.Out, "  %s Usar en este PC   %s Editar configuración   %s Volver\n\n",
					con.Matrix("[1]"), con.Cyan("[2]"), con.Dim("[0]"),
				)
				sub, _ := con.ReadPrompt("acción")
				switch strings.TrimSpace(sub) {
				case "1":
					code, back := runSelectedInteractive(con, sysObj, opts, choice.Profile)
					if !back {
						return code
					}
				case "2":
					_, _ = ui.RunProfileEditor(con, choice.Profile, choice.Profile.SourcePath)
				}
				continue
			case "edit":
				_, _ = ui.RunProfileEditor(con, choice.Profile, choice.Profile.SourcePath)
				continue
			case "delete":
				conf, _ := con.ReadLine(con.Red(fmt.Sprintf("¿Eliminar definitivamente %q del USB? [s/N]: ", choice.Profile.SourcePath)))
				if strings.EqualFold(conf, "s") || strings.EqualFold(conf, "si") {
					if rmErr := os.Remove(choice.Profile.SourcePath); rmErr != nil {
						fmt.Fprintf(os.Stderr, "%s %v\n", con.Red("[!ERR]"), rmErr)
					} else {
						fmt.Fprintf(con.Out, "%s Archivo eliminado.\n", con.Matrix("[+OK]"))
					}
					con.WaitForExit()
				}
				continue
			case "use":
				code, back := runSelectedInteractive(con, sysObj, opts, choice.Profile)
				if !back {
					return code
				}
				continue
			}
		}
	}

	// Trigger UAC immediately only for non-interactive/confirmed runs; interactive mode lets user preview Plan or pick Dry-Run first.
	if !opts.DryRun && (opts.Auto || opts.Confirmed) && !sysObj.IsElevated() {
		return relaunchAsAdmin(con, opts, selected.SourcePath)
	}

	code, _ := executeProfileFlow(con, sysObj, opts, selected)
	return code
}

func runSelectedInteractive(con *ui.Console, sysObj *sys.WindowsSystem, opts cliOptions, selected *config.Profile) (int, bool) {
	for {
		con.ClearScreen()
		con.PrintProfileDetail(selected)
		fmt.Fprintln(con.Out)
		fmt.Fprintf(con.Out, "  %s APLICAR EN ESTE PC (Real + UAC)\n", con.Matrix("[1]"))
		fmt.Fprintf(con.Out, "  %s SIMULAR EN MODO DRY-RUN (sin cambios)\n", con.Yellow("[2]"))
		fmt.Fprintf(con.Out, "  %s VER PLAN DECLARATIVO PASO A PASO\n", con.Cyan("[3]"))
		fmt.Fprintf(con.Out, "  %s EDITAR CONFIGURACIÓN   %s VOLVER AL MENÚ\n\n", con.Cyan("[4]"), con.Dim("[0]"))

		ans, err := con.ReadPrompt("acción [1]")
		if err != nil || strings.TrimSpace(ans) == "0" {
			return 0, true
		}
		switch strings.TrimSpace(ans) {
		case "4":
			if updated, saved := ui.RunProfileEditor(con, selected, selected.SourcePath); saved && updated != nil {
				selected = updated
			}
			continue
		case "2":
			localOpts := opts
			localOpts.DryRun = true
			localOpts.Confirmed = true
			con.ClearScreen()
			return executeProfileFlow(con, sysObj, localOpts, selected)
		case "3":
			con.ClearScreen()
			return executeProfileFlow(con, sysObj, opts, selected)
		case "", "1":
			localOpts := opts
			localOpts.DryRun = false
			localOpts.Confirmed = true
			if !sysObj.IsElevated() {
				return relaunchAsAdmin(con, localOpts, selected.SourcePath), false
			}
			con.ClearScreen()
			return executeProfileFlow(con, sysObj, localOpts, selected)
		}
	}
}

func executeProfileFlow(con *ui.Console, sysObj *sys.WindowsSystem, opts cliOptions, selected *config.Profile) (int, bool) {
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	logPath := opts.LogFile
	if strings.TrimSpace(logPath) == "" {
		logPath = filepath.Join(exeDir, "logs", fmt.Sprintf("provision_%s.log", time.Now().Format("20060102_150405")))
	}

	secrets := engine.CollectProfileSecrets(selected)
	logger, err := engine.NewAuditLogger(logPath, secrets...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s no se pudo crear log en %q: %v\n", con.Yellow("Aviso:"), logPath, err)
		logger = engine.NewMemoryLogger(nil, secrets...)
	} else {
		defer logger.Close()
	}

	logger.Logf("INFO", "engine", "Iniciando perfil %q (%s) dry_run=%v elevated=%v", selected.Metadata.Name, selected.SourcePath, opts.DryRun, sysObj.IsElevated())

	usbStore, _ := state.LoadStore(exeDir)
	oldHostname, _ := sysObj.GetHostname()

	env := &engine.Env{
		Profile:          selected,
		Sys:              sysObj,
		State:            usbStore,
		DryRun:           opts.DryRun,
		Interactive:      !opts.Auto,
		HostnameOverride: opts.Hostname,
		Logger:           logger,
		PromptFn: func(question string, secret bool) (string, error) {
			if secret {
				return sys.ReadConsolePassword(question + ": ")
			}
			return con.ReadLine(question + ": ")
		},
	}

	steps := modules.BuildSteps(selected)
	ctx := context.Background()
	planned := engine.BuildPlan(ctx, env, steps)

	if !opts.Auto && !opts.Confirmed {
		con.PrintPlan(selected, planned)
		choice := con.ConfirmExecution(opts.DryRun)
		switch choice {
		case "back":
			return 0, true
		case "dry-run":
			env.DryRun = true
		case "apply":
			env.DryRun = false
			if !sysObj.IsElevated() {
				_ = logger.Close()
				return relaunchAsAdmin(con, opts, selected.SourcePath), false
			}
		}
	}

	fmt.Fprintln(con.Out)
	if env.DryRun {
		fmt.Fprintln(con.Out, con.Yellow(">>> Ejecutando simulación (Dry-Run) sin modificar el equipo..."))
	} else {
		fmt.Fprintln(con.Out, con.Cyan(">>> Aplicando aprovisionamiento declarativo..."))
	}
	fmt.Fprintln(con.Out)

	report := engine.Execute(ctx, env, planned, &ui.ConsoleObserver{Con: con})
	con.PrintReport(report)
	logger.Logf("INFO", "engine", "Fin perfil %q ok=%d skip=%d dry=%d err=%d", report.ProfileName, report.Succeeded, report.Skipped, report.DryRunCount, report.Failed)

	if !env.DryRun && usbStore != nil {
		recordUSBInventory(ctx, sysObj, usbStore, exeDir, selected, oldHostname, env.AssignedHostname, report)
	}

	if report.NeedsReboot && !env.DryRun && report.Failed == 0 {
		if selected.System != nil && selected.System.RebootAtEnd && opts.Auto {
			fmt.Fprintln(con.Out, con.Yellow("Reiniciando el equipo en 10 segundos por configuración del perfil..."))
			_, _ = sysObj.RunCommand(ctx, "shutdown.exe", "/r", "/t", "10", "/c", "Aprovisionamiento Zero-Clic completado")
		} else if !opts.Auto {
			ans, err := con.ReadLine("¿Deseas reiniciar el equipo ahora para completar los cambios? [s/N]: ")
			if err == nil && (strings.EqualFold(ans, "s") || strings.EqualFold(ans, "si") || strings.EqualFold(ans, "y")) {
				_, _ = sysObj.RunCommand(ctx, "shutdown.exe", "/r", "/t", "5", "/c", "Reinicio solicitado por Zero-Clic")
			}
		}
	}

	maybePause(con, opts)
	if report.Failed > 0 {
		return 1, false
	}
	return 0, false
}

func relaunchAsAdmin(con *ui.Console, opts cliOptions, profilePath string) int {
	fmt.Fprintln(con.Out, con.Yellow("Solicitando permisos de Administrador (UAC) para aplicar el perfil..."))
	args := []string{"--profile", profilePath, "--confirmed"}
	if opts.Auto {
		args = append(args, "--auto")
	}
	if opts.NoPause {
		args = append(args, "--no-pause")
	}
	if opts.Hostname != "" {
		args = append(args, "--hostname", opts.Hostname)
	}
	if opts.LogFile != "" {
		args = append(args, "--log-file", opts.LogFile)
	}
	if err := sys.RelaunchElevated(args); err != nil {
		fmt.Fprintf(os.Stderr, "%s no se pudo elevar permisos (UAC): %v\n", con.Red("Error:"), err)
		maybePause(con, opts)
		return 1
	}
	return 0
}

func runValidate(con *ui.Console, opts cliOptions, scanDirs []string) int {
	if strings.TrimSpace(opts.ProfileArg) != "" {
		p, err := resolveRequestedProfile(opts.ProfileArg, scanDirs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %v\n", con.Red("INVÁLIDO:"), err)
			return 1
		}
		fmt.Fprintf(con.Out, "%s %s (%s)\n", con.Green("VÁLIDO:"), p.Metadata.Name, p.SourcePath)
		return 0
	}

	discovered := config.DiscoverProfiles(scanDirs...)
	if len(discovered) == 0 {
		fmt.Fprintln(con.Out, con.Yellow("No se encontraron archivos de perfil (.yaml/.yml/.json)."))
		return 1
	}

	exitCode := 0
	for _, d := range discovered {
		if d.Err != nil {
			fmt.Fprintf(con.Out, "%s %s -> %v\n", con.Red("INVÁLIDO:"), filepath.Base(d.Path), d.Err)
			exitCode = 1
		} else {
			fmt.Fprintf(con.Out, "%s %s (%s)\n", con.Green("VÁLIDO  :"), filepath.Base(d.Path), d.Profile.Metadata.Name)
		}
	}
	return exitCode
}

func resolveRequestedProfile(arg string, scanDirs []string) (*config.Profile, error) {
	if info, err := os.Stat(arg); err == nil && !info.IsDir() {
		return config.LoadProfile(arg)
	}
	for _, dir := range scanDirs {
		candidate := filepath.Join(dir, arg)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return config.LoadProfile(candidate)
		}
	}
	discovered := config.DiscoverProfiles(scanDirs...)
	for _, d := range discovered {
		base := filepath.Base(d.Path)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if strings.EqualFold(base, arg) || strings.EqualFold(stem, arg) {
			if d.Err != nil {
				return nil, d.Err
			}
			return d.Profile, nil
		}
		if d.Profile != nil && strings.EqualFold(d.Profile.Metadata.Name, arg) {
			return d.Profile, nil
		}
	}
	return nil, errors.New("perfil no encontrado: " + arg)
}

func buildScanDirs(customDir, exeDir, cwd string) []string {
	if strings.TrimSpace(customDir) != "" {
		return []string{customDir}
	}
	cleanExe := strings.ToLower(filepath.Clean(exeDir))
	cleanTmp := strings.ToLower(filepath.Clean(os.TempDir()))
	if strings.HasPrefix(cleanExe, cleanTmp) && strings.TrimSpace(cwd) != "" {
		return []string{cwd}
	}
	return []string{exeDir}
}

func maybePause(con *ui.Console, opts cliOptions) {
	if !opts.NoPause && !opts.Auto {
		con.WaitForExit()
	}
}

func recordUSBInventory(ctx context.Context, sysObj *sys.WindowsSystem, store *state.Store, baseDir string, prof *config.Profile, oldHost, newHost string, report engine.ExecutionReport) {
	if strings.TrimSpace(newHost) == "" {
		newHost = oldHost
	}
	model := ""
	if diag, err := sys.CollectHardwareDiag(ctx, sysObj); err == nil {
		model = strings.TrimSpace(diag.Manufacturer + " " + diag.Model)
	}
	var userNames []string
	for _, u := range prof.Users {
		userNames = append(userNames, u.Username)
	}
	prefixKey := ""
	if prof.System != nil && state.HasSeqToken(prof.System.Hostname) {
		_, prefixKey, _, _ = state.ParseSeqPattern(prof.System.Hostname)
	}
	status := "OK"
	if report.Failed > 0 {
		status = "CON_ERRORES"
	}
	_ = store.RecordDeployment(baseDir, state.MachineRecord{
		ProfileName: prof.Metadata.Name,
		Model:       model,
		Serial:      sysObj.GetBIOSSerial(),
		MAC:         sysObj.GetPrimaryMAC(),
		OldHost:     oldHost,
		NewHost:     newHost,
		PrefixKey:   prefixKey,
		Users:       strings.Join(userNames, ";"),
		Status:      status,
	})
}
