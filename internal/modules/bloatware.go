package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
)

// BloatwareStep removes declared Appx packages and provisioned Appx packages cleanly.
type BloatwareStep struct {
	Cfg config.BloatwareConfig
}

func (s *BloatwareStep) ID() string     { return "bloatware.remove" }
func (s *BloatwareStep) Module() string { return "bloatware" }
func (s *BloatwareStep) Title() string  { return "Eliminación de bloatware (Appx / Provisioned)" }

func (s *BloatwareStep) allUsers() bool {
	return config.BoolOrDefault(s.Cfg.RemoveForAllUsers, true)
}

type bloatScanResult struct {
	Installed   []string `json:"installed"`
	Provisioned []string `json:"provisioned"`
}

func (s *BloatwareStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	if len(s.Cfg.RemoveApps) == 0 {
		return engine.PlanResult{Action: engine.ActionSkip, Summary: "Sin paquetes configurados"}, nil
	}

	elevated := env.Sys.IsElevated()
	allUsersFlag := ""
	if s.allUsers() && elevated {
		allUsersFlag = "-AllUsers"
	}

	provScript := "$prov = @()"
	if elevated {
		provScript = `
$prov = @()
try {
    $allProv = Get-AppxProvisionedPackage -Online -ErrorAction Stop
    foreach ($p in $patterns) {
        foreach ($item in $allProv) {
            if ($item.DisplayName -like $p) { $prov += $item.DisplayName }
        }
    }
} catch {}`
	}

	script := fmt.Sprintf(`
$patterns = %s
$installed = @()
foreach ($p in $patterns) {
    try {
        $pkgs = Get-AppxPackage %s -Name $p -ErrorAction SilentlyContinue
        foreach ($pkg in $pkgs) { $installed += $pkg.Name }
    } catch {}
}
%s
[PSCustomObject]@{
    installed = @($installed | Sort-Object -Unique)
    provisioned = @($prov | Sort-Object -Unique)
} | ConvertTo-Json -Compress
`, psStringArray(s.Cfg.RemoveApps), allUsersFlag, provScript)

	res, err := env.Sys.RunPowerShell(ctx, script)
	if err != nil {
		return engine.PlanResult{}, fmt.Errorf("consultando paquetes Appx: %w", err)
	}

	var scan bloatScanResult
	if strings.TrimSpace(res.Stdout) != "" {
		if err := json.Unmarshal([]byte(res.Stdout), &scan); err != nil {
			return engine.PlanResult{}, fmt.Errorf("interpretando lista de bloatware: %w", err)
		}
	}

	var details []string
	for _, n := range scan.Installed {
		details = append(details, "Appx: "+n)
	}
	for _, n := range scan.Provisioned {
		details = append(details, "Provisioned: "+n)
	}
	if !elevated && s.allUsers() {
		details = append(details, "Nota: paquetes AllUsers y Provisioned se evaluarán al elevar con UAC")
	}

	total := len(scan.Installed) + len(scan.Provisioned)
	if total == 0 && (elevated || !s.allUsers()) {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: "No se encontraron aplicaciones bloatware instaladas de la lista",
		}, nil
	}

	summary := fmt.Sprintf("%d paquetes instalados y %d aprovisionados por eliminar", len(scan.Installed), len(scan.Provisioned))
	if !elevated && s.allUsers() {
		summary = fmt.Sprintf("%d paquetes en sesión actual (+ revisión AllUsers/Provisioned con UAC)", len(scan.Installed))
	}

	return engine.PlanResult{
		Action:  engine.ActionDelete,
		Summary: summary,
		Details: details,
	}, nil
}

func (s *BloatwareStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	allUsersFlag := ""
	if s.allUsers() {
		allUsersFlag = "-AllUsers"
	}

	script := fmt.Sprintf(`
$patterns = %s
$removed = 0
$failed = @()
foreach ($p in $patterns) {
    $pkgs = Get-AppxPackage %s -Name $p -ErrorAction SilentlyContinue
    foreach ($pkg in $pkgs) {
        try {
            Remove-AppxPackage -Package $pkg.PackageFullName %s -ErrorAction Stop
            $removed++
        } catch {
            $failed += "$($pkg.Name): $($_.Exception.Message)"
        }
    }
}
$allProv = Get-AppxProvisionedPackage -Online -ErrorAction SilentlyContinue
foreach ($p in $patterns) {
    foreach ($item in $allProv) {
        if ($item.DisplayName -like $p) {
            try {
                Remove-AppxProvisionedPackage -Online -PackageName $item.PackageName -ErrorAction Stop | Out-Null
                $removed++
            } catch {
                $failed += "$($item.DisplayName) (prov): $($_.Exception.Message)"
            }
        }
    }
}
[PSCustomObject]@{ removed = $removed; failed = @($failed) } | ConvertTo-Json -Compress
`, psStringArray(s.Cfg.RemoveApps), allUsersFlag, allUsersFlag)

	res, err := env.Sys.RunPowerShell(ctx, script)
	if err != nil {
		return engine.StepResult{}, err
	}

	var out struct {
		Removed int      `json:"removed"`
		Failed  []string `json:"failed"`
	}
	if strings.TrimSpace(res.Stdout) != "" {
		_ = json.Unmarshal([]byte(res.Stdout), &out)
	}
	msg := fmt.Sprintf("%d paquetes/aprovisionamientos eliminados", out.Removed)
	if len(out.Failed) > 0 {
		msg += fmt.Sprintf(" (%d protegidos/omitidos: %s)", len(out.Failed), firstLines(strings.Join(out.Failed, "; "), 140))
	}

	return engine.StepResult{
		Action:  engine.ActionDelete,
		Status:  "OK",
		Message: msg,
		Changed: out.Removed > 0,
	}, nil
}
