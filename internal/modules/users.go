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

// LocalUserStep creates or reconciles a local Windows user account, groups, policies, AutoLogon, and NTFS ACLs.
type LocalUserStep struct {
	User config.UserConfig
}

func (s *LocalUserStep) ID() string     { return "users." + strings.ToLower(s.User.Username) }
func (s *LocalUserStep) Module() string { return "users" }
func (s *LocalUserStep) Title() string {
	return fmt.Sprintf("Usuario local %q", s.User.Username)
}

func (s *LocalUserStep) passwordNeverExpires() bool {
	return config.BoolOrDefault(s.User.PasswordNeverExpires, true)
}

func (s *LocalUserStep) resolvePassword(env *engine.Env) (string, error) {
	if strings.EqualFold(strings.TrimSpace(s.User.Password), "@prompt") {
		if !env.Interactive || env.PromptFn == nil {
			return "", fmt.Errorf("contraseña de %q configurada como @prompt pero no disponible en modo no interactivo", s.User.Username)
		}
		pw, err := env.PromptFn(fmt.Sprintf("Ingresa la contraseña para el usuario local %q", s.User.Username), true)
		if err != nil {
			return "", err
		}
		if env.Logger != nil && pw != "" {
			env.Logger.AddSecrets(pw)
		}
		return pw, nil
	}
	return s.User.Password, nil
}

func (s *LocalUserStep) resolveGroups(env *engine.Env) ([]string, error) {
	resolved := make([]string, 0, len(s.User.Groups))
	seen := make(map[string]bool)
	for _, g := range s.User.Groups {
		name, err := env.Sys.ResolveGroupName(g)
		if err != nil {
			return nil, fmt.Errorf("resolviendo grupo %q: %w", g, err)
		}
		key := strings.ToLower(name)
		if !seen[key] && name != "" {
			seen[key] = true
			resolved = append(resolved, name)
		}
	}
	return resolved, nil
}

type localUserInspect struct {
	Exists                   bool     `json:"exists"`
	Enabled                  bool     `json:"enabled"`
	FullName                 string   `json:"full_name"`
	Description              string   `json:"description"`
	PasswordNeverExpires     bool     `json:"password_never_expires"`
	UserMayNotChangePassword bool     `json:"user_may_not_change_password"`
	Groups                   []string `json:"groups"`
}

func (s *LocalUserStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	groups, err := s.resolveGroups(env)
	if err != nil {
		return engine.PlanResult{}, err
	}

	script := fmt.Sprintf(`
$u = Get-LocalUser -Name %s -ErrorAction SilentlyContinue
if ($null -eq $u) {
    [PSCustomObject]@{ exists = $false } | ConvertTo-Json -Compress
} else {
    $memberGroups = @()
    foreach ($g in (Get-LocalGroup -ErrorAction SilentlyContinue)) {
        try {
            $members = Get-LocalGroupMember -Group $g.Name -ErrorAction SilentlyContinue
            if ($members | Where-Object { $_.Name -eq "$env:COMPUTERNAME\$($u.Name)" -or $_.Name -eq $u.Name }) {
                $memberGroups += $g.Name
            }
        } catch {}
    }
    [PSCustomObject]@{
        exists = $true
        enabled = [bool]$u.Enabled
        full_name = [string]$u.FullName
        description = [string]$u.Description
        password_never_expires = [bool]($u.PasswordExpires -eq $null)
        user_may_not_change_password = [bool](-not $u.UserMayChangePassword)
        groups = @($memberGroups)
    } | ConvertTo-Json -Compress
}
`, psQuote(s.User.Username))

	res, err := env.Sys.RunPowerShell(ctx, script)
	if err != nil {
		return engine.PlanResult{}, fmt.Errorf("inspeccionando usuario %q: %w", s.User.Username, err)
	}

	var info localUserInspect
	if strings.TrimSpace(res.Stdout) != "" {
		if err := json.Unmarshal([]byte(res.Stdout), &info); err != nil {
			return engine.PlanResult{}, fmt.Errorf("interpretando estado de usuario %q: %w", s.User.Username, err)
		}
	}

	if !info.Exists {
		var details []string
		if len(groups) > 0 {
			details = append(details, "Grupos: "+strings.Join(groups, ", "))
		}
		if s.passwordNeverExpires() {
			details = append(details, "Contraseña no expira")
		}
		if s.User.AutoLogon {
			details = append(details, "AutoLogon habilitado")
		}
		if len(s.User.FolderPermissions) > 0 {
			details = append(details, fmt.Sprintf("%d permisos NTFS", len(s.User.FolderPermissions)))
		}
		return engine.PlanResult{
			Action:  engine.ActionCreate,
			Summary: fmt.Sprintf("Crear usuario local %q", s.User.Username),
			Details: details,
		}, nil
	}

	var diffs []string
	if s.User.Password != "" {
		diffs = append(diffs, "Sincronizar contraseña")
	}
	if info.Enabled != !s.User.AccountDisabled {
		diffs = append(diffs, "Estado activo/deshabilitado")
	}
	if s.User.FullName != "" && info.FullName != s.User.FullName {
		diffs = append(diffs, "Nombre completo")
	}
	if s.User.Description != "" && info.Description != s.User.Description {
		diffs = append(diffs, "Descripción")
	}
	if info.PasswordNeverExpires != s.passwordNeverExpires() {
		diffs = append(diffs, "Política de expiración de contraseña")
	}
	if info.UserMayNotChangePassword != s.User.UserCannotChangePassword {
		diffs = append(diffs, "Política de cambio de contraseña")
	}

	curGroups := make(map[string]bool)
	for _, cg := range info.Groups {
		curGroups[strings.ToLower(cg)] = true
	}
	for _, tg := range groups {
		if !curGroups[strings.ToLower(tg)] {
			diffs = append(diffs, "Agregar a grupo "+tg)
		}
	}
	if s.User.AutoLogon {
		curAuto, _, _ := env.Sys.RegGetString(sys.HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`, "AutoAdminLogon")
		curDefUser, _, _ := env.Sys.RegGetString(sys.HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`, "DefaultUserName")
		if curAuto != "1" || !strings.EqualFold(curDefUser, s.User.Username) {
			diffs = append(diffs, "Configurar AutoLogon")
		}
	}
	if len(s.User.FolderPermissions) > 0 {
		diffs = append(diffs, fmt.Sprintf("Asegurar %d permisos NTFS", len(s.User.FolderPermissions)))
	}

	if len(diffs) == 0 {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("El usuario %q ya cumple la configuración declarada", s.User.Username),
		}, nil
	}

	return engine.PlanResult{
		Action:  engine.ActionUpdate,
		Summary: fmt.Sprintf("Actualizar usuario local %q (%d ajustes)", s.User.Username, len(diffs)),
		Details: diffs,
	}, nil
}

func (s *LocalUserStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	pw, err := s.resolvePassword(env)
	if err != nil {
		return engine.StepResult{}, err
	}
	groups, err := s.resolveGroups(env)
	if err != nil {
		return engine.StepResult{}, err
	}

	neverExp := "$false"
	if s.passwordNeverExpires() {
		neverExp = "$true"
	}
	cantChange := "$false"
	if s.User.UserCannotChangePassword {
		cantChange = "$true"
	}
	enabledLiteral := "$true"
	if s.User.AccountDisabled {
		enabledLiteral = "$false"
	}

	script := fmt.Sprintf(`
$uname = %s
$fullName = %s
$desc = %s
$pwPlain = %s
$neverExp = %s
$cantChange = %s
$shouldEnable = %s
$groups = %s

$u = Get-LocalUser -Name $uname -ErrorAction SilentlyContinue
$hasPw = ($pwPlain -ne '')
if ($hasPw) {
    $sec = ConvertTo-SecureString -String $pwPlain -AsPlainText -Force
}

if ($null -eq $u) {
    $params = @{
        Name = $uname
        AccountNeverExpires = $true
        PasswordNeverExpires = $neverExp
        UserMayNotChangePassword = $cantChange
    }
    if ($fullName -ne '') { $params['FullName'] = $fullName }
    if ($desc -ne '') { $params['Description'] = $desc }
    if ($hasPw) { $params['Password'] = $sec } else { $params['NoPassword'] = $true }
    New-LocalUser @params | Out-Null
} else {
    $params = @{
        Name = $uname
        PasswordNeverExpires = $neverExp
        UserMayNotChangePassword = $cantChange
    }
    if ($fullName -ne '') { $params['FullName'] = $fullName }
    if ($desc -ne '') { $params['Description'] = $desc }
    if ($hasPw) { $params['Password'] = $sec }
    Set-LocalUser @params | Out-Null
}

if ($shouldEnable) {
    Enable-LocalUser -Name $uname -ErrorAction SilentlyContinue
} else {
    Disable-LocalUser -Name $uname -ErrorAction SilentlyContinue
}

foreach ($g in $groups) {
    if ($g -eq '') { continue }
    $already = $false
    try {
        $members = Get-LocalGroupMember -Group $g -ErrorAction Stop
        if ($members | Where-Object { $_.Name -eq "$env:COMPUTERNAME\$uname" -or $_.Name -eq $uname }) {
            $already = $true
        }
    } catch {}
    if (-not $already) {
        Add-LocalGroupMember -Group $g -Member $uname -ErrorAction Stop
    }
}
`, psQuote(s.User.Username), psQuote(s.User.FullName), psQuote(s.User.Description), psQuote(pw), neverExp, cantChange, enabledLiteral, psStringArray(groups))

	if _, err := env.Sys.RunPowerShell(ctx, script); err != nil {
		return engine.StepResult{}, fmt.Errorf("aplicando usuario local %q: %w", s.User.Username, err)
	}

	if s.User.AutoLogon {
		const winlogon = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`
		host, _ := env.Sys.GetHostname()
		if err := env.Sys.RegSetString(sys.HKLM, winlogon, "AutoAdminLogon", "1", false); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando AutoAdminLogon: %w", err)
		}
		if err := env.Sys.RegSetString(sys.HKLM, winlogon, "DefaultUserName", s.User.Username, false); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando DefaultUserName: %w", err)
		}
		if host != "" {
			_ = env.Sys.RegSetString(sys.HKLM, winlogon, "DefaultDomainName", host, false)
		}
		if pw != "" {
			if err := env.Sys.RegSetString(sys.HKLM, winlogon, "DefaultPassword", pw, false); err != nil {
				return engine.StepResult{}, fmt.Errorf("configurando DefaultPassword: %w", err)
			}
		}
	}

	for _, fp := range s.User.FolderPermissions {
		targetPath := env.Sys.ExpandEnvVars(fp.Path)
		if fp.CreateIfMissing && !env.Sys.DirExists(targetPath) {
			if err := env.Sys.MkdirAll(targetPath); err != nil {
				return engine.StepResult{}, fmt.Errorf("creando carpeta %q: %w", targetPath, err)
			}
		}
		permCode := mapNTFSCode(fp.Access)
		grantArg := fmt.Sprintf("%s:(OI)(CI)%s", s.User.Username, permCode)
		if _, err := env.Sys.RunCommand(ctx, "icacls.exe", targetPath, "/grant", grantArg, "/T", "/C"); err != nil {
			return engine.StepResult{}, fmt.Errorf("asignando permiso %s en %q: %w", fp.Access, targetPath, err)
		}
	}

	groupSummary := "sin grupos adicionales"
	if len(groups) > 0 {
		groupSummary = "grupos: " + strings.Join(groups, ", ")
	}
	return engine.StepResult{
		Action:  engine.ActionUpdate,
		Status:  "OK",
		Message: fmt.Sprintf("Usuario %q configurado (%s)", s.User.Username, groupSummary),
		Changed: true,
	}, nil
}

func mapNTFSCode(access string) string {
	switch strings.ToLower(strings.TrimSpace(access)) {
	case "read":
		return "RX"
	case "modify":
		return "M"
	case "full", "fullcontrol":
		return "F"
	default:
		return "RX"
	}
}
