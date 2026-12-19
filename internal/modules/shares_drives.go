package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
	"github.com/informatica/zeroclic/internal/sys"
)

// SharedFolderStep creates a local folder, configures NTFS permissions, and publishes an SMB share.
type SharedFolderStep struct {
	Cfg config.SharedFolderConfig
}

func (s *SharedFolderStep) ID() string     { return "shares." + strings.ToLower(s.Cfg.Name) }
func (s *SharedFolderStep) Module() string { return "shared_folders" }
func (s *SharedFolderStep) Title() string {
	return fmt.Sprintf("Carpeta compartida %q (%s)", s.Cfg.Name, s.Cfg.Path)
}

func (s *SharedFolderStep) createIfMissing() bool {
	return config.BoolOrDefault(s.Cfg.CreateIfMissing, true)
}

func (s *SharedFolderStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	localPath := env.Sys.ExpandEnvVars(s.Cfg.Path)
	script := fmt.Sprintf(`
$sh = Get-SmbShare -Name %s -ErrorAction SilentlyContinue
if ($null -eq $sh) {
    [PSCustomObject]@{ exists = $false } | ConvertTo-Json -Compress
} else {
    [PSCustomObject]@{ exists = $true; path = [string]$sh.Path } | ConvertTo-Json -Compress
}
`, psQuote(s.Cfg.Name))

	res, err := env.Sys.RunPowerShell(ctx, script)
	if err != nil {
		return engine.PlanResult{}, err
	}
	var info struct {
		Exists bool   `json:"exists"`
		Path   string `json:"path"`
	}
	if strings.TrimSpace(res.Stdout) != "" {
		_ = json.Unmarshal([]byte(res.Stdout), &info)
	}

	if !info.Exists {
		return engine.PlanResult{
			Action:  engine.ActionCreate,
			Summary: fmt.Sprintf("Crear carpeta compartida SMB %q -> %s", s.Cfg.Name, localPath),
		}, nil
	}
	if !strings.EqualFold(strings.TrimRight(info.Path, `\`), strings.TrimRight(localPath, `\`)) || len(s.Cfg.Permissions) > 0 {
		return engine.PlanResult{
			Action:  engine.ActionUpdate,
			Summary: fmt.Sprintf("Sincronizar recurso compartido %q (%s)", s.Cfg.Name, localPath),
		}, nil
	}
	return engine.PlanResult{
		Action:  engine.ActionSkip,
		Summary: fmt.Sprintf("Recurso compartido %q ya existe en %s", s.Cfg.Name, localPath),
	}, nil
}

func (s *SharedFolderStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	localPath := env.Sys.ExpandEnvVars(s.Cfg.Path)
	if s.createIfMissing() && !env.Sys.DirExists(localPath) {
		if err := env.Sys.MkdirAll(localPath); err != nil {
			return engine.StepResult{}, fmt.Errorf("creando carpeta %q: %w", localPath, err)
		}
	}

	var fullAcc, changeAcc, readAcc []string
	var ntfsGrants []struct {
		Account string
		Code    string
	}
	for _, perm := range s.Cfg.Permissions {
		resolved, err := env.Sys.ResolveGroupName(perm.Account)
		if err != nil {
			return engine.StepResult{}, fmt.Errorf("resolviendo cuenta %q: %w", perm.Account, err)
		}
		switch strings.ToLower(strings.TrimSpace(perm.Access)) {
		case "full", "fullcontrol":
			fullAcc = append(fullAcc, resolved)
			ntfsGrants = append(ntfsGrants, struct{ Account, Code string }{resolved, "F"})
		case "change":
			changeAcc = append(changeAcc, resolved)
			ntfsGrants = append(ntfsGrants, struct{ Account, Code string }{resolved, "M"})
		default:
			readAcc = append(readAcc, resolved)
			ntfsGrants = append(ntfsGrants, struct{ Account, Code string }{resolved, "RX"})
		}
	}

	// Ensure underlying NTFS permissions match share permissions so users aren't blocked by NTFS ACLs.
	for _, g := range ntfsGrants {
		grantArg := fmt.Sprintf("%s:(OI)(CI)%s", g.Account, g.Code)
		if _, err := env.Sys.RunCommand(ctx, "icacls.exe", localPath, "/grant", grantArg, "/T", "/C"); err != nil {
			return engine.StepResult{}, fmt.Errorf("asignando permiso NTFS a %q en %q: %w", g.Account, localPath, err)
		}
	}

	script := fmt.Sprintf(`
$name = %s
$path = %s
$desc = %s
$full = %s
$change = %s
$read = %s

$existing = Get-SmbShare -Name $name -ErrorAction SilentlyContinue
if ($null -ne $existing -and ($existing.Path.TrimEnd('\') -ne $path.TrimEnd('\'))) {
    Remove-SmbShare -Name $name -Force -ErrorAction Stop
    $existing = $null
}

if ($null -eq $existing) {
    $p = @{ Name = $name; Path = $path }
    if ($desc -ne '') { $p['Description'] = $desc }
    if ($full.Count -gt 0) { $p['FullAccess'] = $full }
    if ($change.Count -gt 0) { $p['ChangeAccess'] = $change }
    if ($read.Count -gt 0) { $p['ReadAccess'] = $read }
    New-SmbShare @p -ErrorAction Stop | Out-Null
} else {
    foreach ($a in $full) { Grant-SmbShareAccess -Name $name -AccountName $a -AccessRight Full -Force -ErrorAction Stop | Out-Null }
    foreach ($a in $change) { Grant-SmbShareAccess -Name $name -AccountName $a -AccessRight Change -Force -ErrorAction Stop | Out-Null }
    foreach ($a in $read) { Grant-SmbShareAccess -Name $name -AccountName $a -AccessRight Read -Force -ErrorAction Stop | Out-Null }
}
`, psQuote(s.Cfg.Name), psQuote(localPath), psQuote(s.Cfg.Description), psStringArray(fullAcc), psStringArray(changeAcc), psStringArray(readAcc))

	if _, err := env.Sys.RunPowerShell(ctx, script); err != nil {
		return engine.StepResult{}, fmt.Errorf("publicando carpeta compartida %q: %w", s.Cfg.Name, err)
	}

	return engine.StepResult{
		Action:  engine.ActionCreate,
		Status:  "OK",
		Message: fmt.Sprintf("Carpeta compartida %q activa (%s)", s.Cfg.Name, localPath),
		Changed: true,
	}, nil
}

// NetworkDriveStep maps persistent SMB network drives for the current session and optionally future users.
type NetworkDriveStep struct {
	Cfg config.NetworkDriveConfig
}

func (s *NetworkDriveStep) ID() string {
	letter := strings.TrimSuffix(strings.ToUpper(s.Cfg.Letter), ":")
	return "network_drives." + strings.ToLower(letter)
}
func (s *NetworkDriveStep) Module() string { return "network_drives" }
func (s *NetworkDriveStep) Title() string {
	return fmt.Sprintf("Unidad de red %s -> %s", s.Cfg.Letter, s.Cfg.UNCPath)
}

func (s *NetworkDriveStep) isPersistent() bool {
	return config.BoolOrDefault(s.Cfg.Persistent, true)
}

func (s *NetworkDriveStep) resolvePassword(env *engine.Env) (string, error) {
	if strings.EqualFold(strings.TrimSpace(s.Cfg.Password), "@prompt") {
		if !env.Interactive || env.PromptFn == nil {
			return "", fmt.Errorf("contraseña de unidad %s configurada como @prompt en modo no interactivo", s.Cfg.Letter)
		}
		pw, err := env.PromptFn(fmt.Sprintf("Contraseña para unidad de red %s (%s)", s.Cfg.Letter, s.Cfg.UNCPath), true)
		if err != nil {
			return "", err
		}
		if env.Logger != nil && pw != "" {
			env.Logger.AddSecrets(pw)
		}
		return pw, nil
	}
	return s.Cfg.Password, nil
}

func (s *NetworkDriveStep) Plan(_ context.Context, env *engine.Env) (engine.PlanResult, error) {
	letterOnly := strings.TrimSuffix(strings.ToUpper(s.Cfg.Letter), ":")
	curPath, ok, _ := env.Sys.RegGetString(sys.HKCU, `Network\`+letterOnly, "RemotePath")
	if ok && strings.EqualFold(curPath, strings.TrimSpace(s.Cfg.UNCPath)) && !s.Cfg.RegisterForNewUser {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("Unidad %s ya está mapeada a %s", s.Cfg.Letter, curPath),
		}, nil
	}
	action := engine.ActionCreate
	if ok {
		action = engine.ActionUpdate
	}
	var details []string
	if s.isPersistent() {
		details = append(details, "Mapeo persistente (/persistent:yes)")
	}
	if s.Cfg.RegisterForNewUser {
		details = append(details, "Registrar mapeo en Default User (RunOnce)")
	}
	return engine.PlanResult{
		Action:  action,
		Summary: fmt.Sprintf("Mapear unidad %s a %s", s.Cfg.Letter, s.Cfg.UNCPath),
		Details: details,
	}, nil
}

func (s *NetworkDriveStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	pw, err := s.resolvePassword(env)
	if err != nil {
		return engine.StepResult{}, err
	}

	unc := strings.TrimSpace(s.Cfg.UNCPath)
	// Remove conflicting mapping on same drive letter if present.
	_, _ = env.Sys.RunCommand(ctx, "net.exe", "use", s.Cfg.Letter, "/delete", "/y")

	// Store credential cleanly if username/password provided.
	if strings.TrimSpace(s.Cfg.Username) != "" {
		server := extractUNCServer(unc)
		if server != "" && pw != "" {
			_, _ = env.Sys.RunCommand(ctx, "cmdkey.exe", "/add:"+server, "/user:"+strings.TrimSpace(s.Cfg.Username), "/pass:"+pw)
		}
	}

	args := []string{"use", s.Cfg.Letter, unc}
	if strings.TrimSpace(s.Cfg.Username) != "" {
		if pw != "" {
			args = append(args, pw)
		}
		args = append(args, "/user:"+strings.TrimSpace(s.Cfg.Username))
	}
	if s.isPersistent() {
		args = append(args, "/persistent:yes")
	} else {
		args = append(args, "/persistent:no")
	}

	if _, err := env.Sys.RunCommand(ctx, "net.exe", args...); err != nil {
		return engine.StepResult{}, fmt.Errorf("mapeando unidad %s a %s: %w", s.Cfg.Letter, unc, err)
	}

	if strings.TrimSpace(s.Cfg.Label) != "" {
		mpKey := `Software\Microsoft\Windows\CurrentVersion\Explorer\MountPoints2\` + strings.ReplaceAll(unc, `\`, "#")
		_ = env.Sys.RegSetString(sys.HKCU, mpKey, "_LabelFromReg", strings.TrimSpace(s.Cfg.Label), false)
	}

	if s.Cfg.RegisterForNewUser {
		if err := s.registerDefaultUserRunOnce(ctx, env, unc); err != nil {
			return engine.StepResult{}, err
		}
	}

	return engine.StepResult{
		Action:  engine.ActionCreate,
		Status:  "OK",
		Message: fmt.Sprintf("Unidad %s conectada a %s", s.Cfg.Letter, unc),
		Changed: true,
	}, nil
}

func (s *NetworkDriveStep) registerDefaultUserRunOnce(ctx context.Context, env *engine.Env, unc string) error {
	defaultHive := `C:\Users\Default\NTUSER.DAT`
	if !env.Sys.FileExists(defaultHive) {
		return nil
	}
	letterOnly := strings.TrimSuffix(strings.ToUpper(s.Cfg.Letter), ":")
	valName := "ZeroClicMap_" + letterOnly
	cmdLine := fmt.Sprintf(`cmd.exe /c net use %s "%s" /persistent:yes`, s.Cfg.Letter, unc)

	script := fmt.Sprintf(`
$hive = %s
$mount = 'HKU\ZeroClicDefault'
reg.exe load $mount $hive | Out-Null
try {
    $ro = 'Registry::HKEY_USERS\ZeroClicDefault\Software\Microsoft\Windows\CurrentVersion\RunOnce'
    if (-not (Test-Path $ro)) { New-Item -Path $ro -Force | Out-Null }
    Set-ItemProperty -Path $ro -Name %s -Value %s -Type String
} finally {
    [gc]::Collect()
    [gc]::WaitForPendingFinalizers()
    reg.exe unload $mount | Out-Null
}
`, psQuote(defaultHive), psQuote(valName), psQuote(cmdLine))

	if _, err := env.Sys.RunPowerShell(ctx, script); err != nil {
		return fmt.Errorf("registrando mapeo %s en Default User: %w", s.Cfg.Letter, err)
	}
	return nil
}

func extractUNCServer(unc string) string {
	trimmed := strings.TrimPrefix(strings.TrimSpace(unc), `\\`)
	parts := strings.SplitN(trimmed, `\`, 2)
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}
