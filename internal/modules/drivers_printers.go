package modules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
)

// DriversStep installs driver packages from USB directories using pnputil.
type DriversStep struct {
	Cfg config.DriversConfig
}

func (s *DriversStep) ID() string     { return "drivers.install" }
func (s *DriversStep) Module() string { return "drivers" }
func (s *DriversStep) Title() string  { return "Inyección masiva de drivers (pnputil)" }

func (s *DriversStep) recursive() bool {
	return config.BoolOrDefault(s.Cfg.Recursive, true)
}

func (s *DriversStep) Plan(_ context.Context, env *engine.Env) (engine.PlanResult, error) {
	if len(s.Cfg.Paths) == 0 {
		return engine.PlanResult{Action: engine.ActionSkip, Summary: "Sin rutas de drivers configuradas"}, nil
	}
	var resolved []string
	var missing []string
	for _, raw := range s.Cfg.Paths {
		p := env.Profile.ResolvePath(raw)
		if env.Sys.DirExists(p) || env.Sys.FileExists(p) {
			resolved = append(resolved, p)
		} else {
			missing = append(missing, p)
		}
	}
	if len(resolved) == 0 {
		return engine.PlanResult{}, fmt.Errorf("ninguna ruta de drivers existe en el USB: %s", strings.Join(missing, ", "))
	}
	details := make([]string, 0, len(resolved)+len(missing))
	for _, p := range resolved {
		details = append(details, "Ruta: "+p)
	}
	for _, m := range missing {
		details = append(details, "ADVERTENCIA ruta no encontrada: "+m)
	}
	return engine.PlanResult{
		Action:  engine.ActionRun,
		Summary: fmt.Sprintf("Instalar drivers desde %d ruta(s) del pendrive", len(resolved)),
		Details: details,
	}, nil
}

func (s *DriversStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	installed := 0
	needsReboot := false
	for _, raw := range s.Cfg.Paths {
		p := env.Profile.ResolvePath(raw)
		if !env.Sys.DirExists(p) && !env.Sys.FileExists(p) {
			continue
		}
		target := p
		args := []string{"/add-driver"}
		if env.Sys.DirExists(p) {
			target = filepath.Join(p, "*.inf")
			args = append(args, target)
			if s.recursive() {
				args = append(args, "/subdirs")
			}
		} else {
			args = append(args, target)
		}
		args = append(args, "/install")

		res, err := env.Sys.RunCommand(ctx, "pnputil.exe", args...)
		if err != nil {
			// pnputil exits 3010 (reboot needed) or 259 (no more items / already installed)
			if res.ExitCode == 3010 {
				needsReboot = true
			} else if res.ExitCode != 259 && !isPnputilNoItems(err) {
				return engine.StepResult{}, fmt.Errorf("pnputil en %q: %w", p, err)
			}
		}
		installed++
	}

	return engine.StepResult{
		Action:      engine.ActionRun,
		Status:      "OK",
		Message:     fmt.Sprintf("Drivers procesados en %d ruta(s)", installed),
		Changed:     installed > 0,
		NeedsReboot: needsReboot,
	}, nil
}

func isPnputilNoItems(err error) bool {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		return code == 259 || code == 3010
	}
	return false
}

// PrinterStep silently creates a TCP/IP port, installs INF/system driver if needed, and adds the printer.
type PrinterStep struct {
	Index int
	Cfg   config.PrinterConfig
}

func (s *PrinterStep) ID() string     { return fmt.Sprintf("printers.%d", s.Index) }
func (s *PrinterStep) Module() string { return "printers" }
func (s *PrinterStep) Title() string {
	return fmt.Sprintf("Impresora TCP/IP %q (%s:%d)", s.Cfg.Name, s.Cfg.IPAddress, s.Cfg.PortNumber)
}

type printerInspect struct {
	PortExists    bool   `json:"port_exists"`
	PortHost      string `json:"port_host"`
	DriverExists  bool   `json:"driver_exists"`
	PrinterExists bool   `json:"printer_exists"`
	PrinterPort   string `json:"printer_port"`
	PrinterDriver string `json:"printer_driver"`
	IsDefault     bool   `json:"is_default"`
}

func (s *PrinterStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	if strings.TrimSpace(s.Cfg.InfPath) != "" {
		infAbs := env.Profile.ResolvePath(s.Cfg.InfPath)
		if !env.Sys.FileExists(infAbs) {
			return engine.PlanResult{}, fmt.Errorf("archivo INF de impresora no encontrado en %q", infAbs)
		}
	}

	script := fmt.Sprintf(`
$port = Get-PrinterPort -Name %s -ErrorAction SilentlyContinue
$drv = Get-PrinterDriver -Name %s -ErrorAction SilentlyContinue
$pr = Get-Printer -Name %s -ErrorAction SilentlyContinue
$def = Get-CimInstance -ClassName Win32_Printer -Filter "Default = True" -ErrorAction SilentlyContinue | Select-Object -First 1
[PSCustomObject]@{
    port_exists = ($null -ne $port)
    port_host = if ($null -ne $port) { [string]$port.PrinterHostAddress } else { '' }
    driver_exists = ($null -ne $drv)
    printer_exists = ($null -ne $pr)
    printer_port = if ($null -ne $pr) { [string]$pr.PortName } else { '' }
    printer_driver = if ($null -ne $pr) { [string]$pr.DriverName } else { '' }
    is_default = ($null -ne $def -and $def.Name -eq %s)
} | ConvertTo-Json -Compress
`, psQuote(s.Cfg.PortName), psQuote(s.Cfg.DriverName), psQuote(s.Cfg.Name), psQuote(s.Cfg.Name))

	res, err := env.Sys.RunPowerShell(ctx, script)
	if err != nil {
		return engine.PlanResult{}, fmt.Errorf("consultando estado de impresora %q: %w", s.Cfg.Name, err)
	}

	var info printerInspect
	if strings.TrimSpace(res.Stdout) != "" {
		if err := json.Unmarshal([]byte(res.Stdout), &info); err != nil {
			return engine.PlanResult{}, fmt.Errorf("interpretando estado de impresora %q: %w", s.Cfg.Name, err)
		}
	}

	portOK := info.PortExists && strings.EqualFold(info.PortHost, s.Cfg.IPAddress)
	printerOK := info.PrinterExists &&
		strings.EqualFold(info.PrinterPort, s.Cfg.PortName) &&
		strings.EqualFold(info.PrinterDriver, s.Cfg.DriverName)
	defaultOK := !s.Cfg.SetDefault || info.IsDefault

	if portOK && info.DriverExists && printerOK && defaultOK {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("Impresora %q ya instalada en puerto %s (%s)", s.Cfg.Name, s.Cfg.PortName, s.Cfg.IPAddress),
		}, nil
	}

	var details []string
	if !portOK {
		details = append(details, fmt.Sprintf("Puerto TCP/IP %s (%s:%d)", s.Cfg.PortName, s.Cfg.IPAddress, s.Cfg.PortNumber))
	}
	if !info.DriverExists {
		if s.Cfg.InfPath != "" {
			details = append(details, "Instalar driver desde INF: "+env.Profile.ResolvePath(s.Cfg.InfPath))
		} else {
			details = append(details, "Registrar driver: "+s.Cfg.DriverName)
		}
	}
	if !printerOK {
		details = append(details, fmt.Sprintf("Crear/vincular cola %q", s.Cfg.Name))
	}
	if s.Cfg.SetDefault && !info.IsDefault {
		details = append(details, "Establecer como impresora predeterminada")
	}

	action := engine.ActionCreate
	if info.PrinterExists {
		action = engine.ActionUpdate
	}
	return engine.PlanResult{
		Action:  action,
		Summary: fmt.Sprintf("Instalar impresora %q en %s", s.Cfg.Name, s.Cfg.IPAddress),
		Details: details,
	}, nil
}

func (s *PrinterStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	if strings.TrimSpace(s.Cfg.InfPath) != "" {
		infAbs := env.Profile.ResolvePath(s.Cfg.InfPath)
		res, err := env.Sys.RunCommand(ctx, "pnputil.exe", "/add-driver", infAbs, "/install")
		if err != nil && res.ExitCode != 259 && res.ExitCode != 3010 && !isPnputilNoItems(err) {
			return engine.StepResult{}, fmt.Errorf("inyectando INF %q: %w", infAbs, err)
		}
	}

	sharedLit := "$false"
	if s.Cfg.Shared {
		sharedLit = "$true"
	}
	setDefLit := "$false"
	if s.Cfg.SetDefault {
		setDefLit = "$true"
	}

	script := fmt.Sprintf(`
$printerName = %s
$portName = %s
$ip = %s
$portNum = %d
$driverName = %s
$shared = %s
$shareName = %s
$setDefault = %s

Start-Service -Name 'Spooler' -ErrorAction SilentlyContinue

$drv = Get-PrinterDriver -Name $driverName -ErrorAction SilentlyContinue
if ($null -eq $drv) {
    Add-PrinterDriver -Name $driverName -ErrorAction Stop
}

$port = Get-PrinterPort -Name $portName -ErrorAction SilentlyContinue
if ($null -ne $port -and $port.PrinterHostAddress -ne $ip) {
    # Remove port only if detached; otherwise create/overwrite after updating printer
    Remove-PrinterPort -Name $portName -ErrorAction SilentlyContinue
    $port = Get-PrinterPort -Name $portName -ErrorAction SilentlyContinue
}
if ($null -eq $port) {
    Add-PrinterPort -Name $portName -PrinterHostAddress $ip -PortNumber $portNum -ErrorAction Stop
}

$pr = Get-Printer -Name $printerName -ErrorAction SilentlyContinue
if ($null -eq $pr) {
    $params = @{
        Name = $printerName
        DriverName = $driverName
        PortName = $portName
    }
    if ($shared) {
        $params['Shared'] = $true
        if ($shareName -ne '') { $params['ShareName'] = $shareName }
    }
    Add-Printer @params -ErrorAction Stop
} else {
    $setParams = @{
        Name = $printerName
        DriverName = $driverName
        PortName = $portName
        Shared = $shared
    }
    if ($shared -and $shareName -ne '') { $setParams['ShareName'] = $shareName }
    Set-Printer @setParams -ErrorAction Stop
}

if ($setDefault) {
    $wmi = Get-CimInstance -ClassName Win32_Printer -Filter ("Name='" + $printerName.Replace("'", "''") + "'") -ErrorAction Stop
    Invoke-CimMethod -InputObject $wmi -MethodName SetDefaultPrinter -ErrorAction Stop | Out-Null
}
`, psQuote(s.Cfg.Name), psQuote(s.Cfg.PortName), psQuote(s.Cfg.IPAddress), s.Cfg.PortNumber, psQuote(s.Cfg.DriverName), sharedLit, psQuote(s.Cfg.ShareName), setDefLit)

	if _, err := env.Sys.RunPowerShell(ctx, script); err != nil {
		return engine.StepResult{}, fmt.Errorf("configurando impresora %q: %w", s.Cfg.Name, err)
	}

	return engine.StepResult{
		Action:  engine.ActionCreate,
		Status:  "OK",
		Message: fmt.Sprintf("Impresora %q instalada en puerto %s (%s)", s.Cfg.Name, s.Cfg.PortName, s.Cfg.IPAddress),
		Changed: true,
	}, nil
}
