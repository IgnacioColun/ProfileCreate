package modules

import (
	"context"
	"fmt"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
	"github.com/informatica/zeroclic/internal/sys"
)

const (
	explorerAdvancedPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
	desktopIconsPath     = `Software\Microsoft\Windows\CurrentVersion\Explorer\HideDesktopIcons\NewStartPanel`
	thisPCGUID           = `{20D04FE0-3AEA-1069-A2D8-08002B30309D}`
	win11MenuPath        = `Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}\InprocServer32`
	cloudContentPath     = `SOFTWARE\Policies\Microsoft\Windows\CloudContent`
	dataCollectionPath   = `SOFTWARE\Policies\Microsoft\Windows\DataCollection`
	advertisingPolicy    = `SOFTWARE\Policies\Microsoft\Windows\AdvertisingInfo`
	terminalServerPath   = `SYSTEM\CurrentControlSet\Control\Terminal Server`
	powerSessionPath     = `SYSTEM\CurrentControlSet\Control\Session Manager\Power`
	defaultKeyboardPath  = `.DEFAULT\Control Panel\Keyboard`
	personalizePath      = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
)

// TweaksStep applies deterministic post-install Windows Explorer, privacy, power, and connectivity tweaks.
type TweaksStep struct {
	Cfg config.TweaksConfig
}

func (s *TweaksStep) ID() string     { return "tweaks.windows" }
func (s *TweaksStep) Module() string { return "tweaks" }
func (s *TweaksStep) Title() string  { return "Ajustes del sistema, Explorador y red (Tweaks)" }

func (s *TweaksStep) applyDefaultUser() bool {
	return config.BoolOrDefault(s.Cfg.ApplyToDefaultUser, true)
}

func (s *TweaksStep) Plan(_ context.Context, env *engine.Env) (engine.PlanResult, error) {
	var pending []string

	if s.Cfg.ShowFileExtensions {
		if v, ok, _ := env.Sys.RegGetDword(sys.HKCU, explorerAdvancedPath, "HideFileExt"); !ok || v != 0 {
			pending = append(pending, "Mostrar extensiones de archivo (HideFileExt=0)")
		}
	}
	if s.Cfg.ShowHiddenFiles {
		if v, ok, _ := env.Sys.RegGetDword(sys.HKCU, explorerAdvancedPath, "Hidden"); !ok || v != 1 {
			pending = append(pending, "Mostrar archivos ocultos (Hidden=1)")
		}
	}
	if s.Cfg.ShowDesktopThisPC {
		if v, ok, _ := env.Sys.RegGetDword(sys.HKCU, desktopIconsPath, thisPCGUID); !ok || v != 0 {
			pending = append(pending, "Mostrar icono 'Este equipo' en el Escritorio")
		}
	}
	if s.Cfg.ClassicContextMenu {
		if _, ok, _ := env.Sys.RegGetString(sys.HKCU, win11MenuPath, ""); !ok {
			pending = append(pending, "Activar menú contextual clásico (Windows 11)")
		}
	}
	if s.Cfg.DisableConsumerFeatures {
		if v, ok, _ := env.Sys.RegGetDword(sys.HKLM, cloudContentPath, "DisableWindowsConsumerFeatures"); !ok || v != 1 {
			pending = append(pending, "Bloquear reinstalación automática de apps promocionales (ConsumerFeatures=1)")
		}
	}
	if s.Cfg.DisableTelemetry {
		v1, ok1, _ := env.Sys.RegGetDword(sys.HKLM, dataCollectionPath, "AllowTelemetry")
		v2, ok2, _ := env.Sys.RegGetDword(sys.HKLM, advertisingPolicy, "DisabledByGroupPolicy")
		if !ok1 || v1 != 0 || !ok2 || v2 != 1 {
			pending = append(pending, "Reducir telemetría e ID de publicidad")
		}
	}
	if s.Cfg.DisableSleepAC {
		pending = append(pending, "Desactivar suspensión/hibernación conectado a corriente (AC)")
	}
	if s.Cfg.DisableFastStartup {
		if v, ok, _ := env.Sys.RegGetDword(sys.HKLM, powerSessionPath, "HiberbootEnabled"); !ok || v != 0 {
			pending = append(pending, "Desactivar Inicio Rápido (HiberbootEnabled=0)")
		}
	}
	if s.Cfg.NumLockOnBoot {
		if v, ok, _ := env.Sys.RegGetString(sys.HKU, defaultKeyboardPath, "InitialKeyboardIndicators"); !ok || v != "2" {
			pending = append(pending, "Activar Bloq Num (NumLock) al iniciar Windows")
		}
	}
	if s.Cfg.DarkMode != nil {
		want := uint32(1)
		label := "Tema Claro"
		if *s.Cfg.DarkMode {
			want = 0
			label = "Tema Oscuro"
		}
		v1, ok1, _ := env.Sys.RegGetDword(sys.HKCU, personalizePath, "AppsUseLightTheme")
		v2, ok2, _ := env.Sys.RegGetDword(sys.HKCU, personalizePath, "SystemUsesLightTheme")
		if !ok1 || v1 != want || !ok2 || v2 != want {
			pending = append(pending, "Aplicar "+label+" en Windows y apps")
		}
	}
	if s.Cfg.SyncClockNTP {
		pending = append(pending, "Sincronizar reloj con servidor NTP")
	}
	if s.Cfg.EnableRDP {
		if v, ok, _ := env.Sys.RegGetDword(sys.HKLM, terminalServerPath, "fDenyTSConnections"); !ok || v != 0 {
			pending = append(pending, "Habilitar Escritorio Remoto (RDP) y regla de Firewall")
		}
	}
	if s.Cfg.AllowFirewallPing {
		pending = append(pending, "Permitir Ping ICMPv4 en Firewall de Windows")
	}

	if len(pending) == 0 {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: "Todos los ajustes de Windows declarados ya están aplicados",
		}, nil
	}

	return engine.PlanResult{
		Action:  engine.ActionUpdate,
		Summary: fmt.Sprintf("%d ajustes de Windows por aplicar", len(pending)),
		Details: pending,
	}, nil
}

func (s *TweaksStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	var applied []string

	if s.Cfg.ShowFileExtensions {
		if err := env.Sys.RegSetDword(sys.HKCU, explorerAdvancedPath, "HideFileExt", 0); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando HideFileExt: %w", err)
		}
		applied = append(applied, "Extensiones visibles")
	}
	if s.Cfg.ShowHiddenFiles {
		if err := env.Sys.RegSetDword(sys.HKCU, explorerAdvancedPath, "Hidden", 1); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando Hidden: %w", err)
		}
		applied = append(applied, "Archivos ocultos visibles")
	}
	if s.Cfg.ShowDesktopThisPC {
		if err := env.Sys.RegSetDword(sys.HKCU, desktopIconsPath, thisPCGUID, 0); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando icono Este equipo: %w", err)
		}
		applied = append(applied, "Icono Este equipo en escritorio")
	}
	if s.Cfg.ClassicContextMenu {
		if err := env.Sys.RegSetString(sys.HKCU, win11MenuPath, "", "", false); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando menú contextual clásico: %w", err)
		}
		applied = append(applied, "Menú clásico Win11")
	}
	if s.Cfg.DisableConsumerFeatures {
		if err := env.Sys.RegSetDword(sys.HKLM, cloudContentPath, "DisableWindowsConsumerFeatures", 1); err != nil {
			return engine.StepResult{}, fmt.Errorf("bloqueando ConsumerFeatures: %w", err)
		}
		applied = append(applied, "ConsumerFeatures deshabilitado")
	}
	if s.Cfg.DisableTelemetry {
		if err := env.Sys.RegSetDword(sys.HKLM, dataCollectionPath, "AllowTelemetry", 0); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando AllowTelemetry: %w", err)
		}
		if err := env.Sys.RegSetDword(sys.HKLM, advertisingPolicy, "DisabledByGroupPolicy", 1); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando AdvertisingInfo: %w", err)
		}
		applied = append(applied, "Telemetría reducida")
	}
	if s.Cfg.DisableSleepAC {
		if _, err := env.Sys.RunCommand(ctx, "powercfg.exe", "/change", "standby-timeout-ac", "0"); err != nil {
			return engine.StepResult{}, fmt.Errorf("desactivando suspensión AC: %w", err)
		}
		_, _ = env.Sys.RunCommand(ctx, "powercfg.exe", "/change", "hibernate-timeout-ac", "0")
		applied = append(applied, "Suspensión AC desactivada")
	}
	if s.Cfg.DisableFastStartup {
		if err := env.Sys.RegSetDword(sys.HKLM, powerSessionPath, "HiberbootEnabled", 0); err != nil {
			return engine.StepResult{}, fmt.Errorf("desactivando Fast Startup: %w", err)
		}
		applied = append(applied, "Inicio rápido desactivado")
	}
	if s.Cfg.NumLockOnBoot {
		if err := env.Sys.RegSetString(sys.HKU, defaultKeyboardPath, "InitialKeyboardIndicators", "2", false); err != nil {
			return engine.StepResult{}, fmt.Errorf("activando NumLock al inicio: %w", err)
		}
		applied = append(applied, "NumLock activo al inicio")
	}
	if s.Cfg.DarkMode != nil {
		val := uint32(1)
		lbl := "Tema Claro"
		if *s.Cfg.DarkMode {
			val = 0
			lbl = "Tema Oscuro"
		}
		_ = env.Sys.RegSetDword(sys.HKCU, personalizePath, "AppsUseLightTheme", val)
		_ = env.Sys.RegSetDword(sys.HKCU, personalizePath, "SystemUsesLightTheme", val)
		applied = append(applied, lbl)
	}
	if s.Cfg.SyncClockNTP {
		_, _ = env.Sys.RunCommand(ctx, "net.exe", "start", "w32time")
		_, _ = env.Sys.RunCommand(ctx, "w32tm.exe", "/resync", "/force")
		applied = append(applied, "Reloj NTP sincronizado")
	}
	if s.Cfg.EnableRDP {
		if err := env.Sys.RegSetDword(sys.HKLM, terminalServerPath, "fDenyTSConnections", 0); err != nil {
			return engine.StepResult{}, fmt.Errorf("habilitando RDP: %w", err)
		}
		_, _ = env.Sys.RunPowerShell(ctx, "Enable-NetFirewallRule -Name 'RemoteDesktop-UserMode-In-TCP','RemoteDesktop-UserMode-In-UDP' -ErrorAction SilentlyContinue")
		applied = append(applied, "RDP habilitado")
	}
	if s.Cfg.AllowFirewallPing {
		pingScript := `
$rule = Get-NetFirewallRule -Name 'FPS-ICMP4-ERQ-In' -ErrorAction SilentlyContinue
if ($null -ne $rule) {
    Enable-NetFirewallRule -Name 'FPS-ICMP4-ERQ-In' -ErrorAction Stop
} else {
    New-NetFirewallRule -Name 'ZeroClic-Allow-ICMPv4' -DisplayName 'Zero-Clic Allow ICMPv4 Ping' -Protocol ICMPv4 -IcmpType 8 -Direction Inbound -Action Allow -Profile Any -ErrorAction Stop | Out-Null
}`
		if _, err := env.Sys.RunPowerShell(ctx, pingScript); err != nil {
			return engine.StepResult{}, fmt.Errorf("habilitando ICMPv4 ping: %w", err)
		}
		applied = append(applied, "Ping ICMPv4 permitido")
	}

	if s.applyDefaultUser() && (s.Cfg.ShowFileExtensions || s.Cfg.ShowHiddenFiles || s.Cfg.ShowDesktopThisPC) {
		if err := s.applyDefaultUserExplorerTweaks(ctx, env); err != nil {
			return engine.StepResult{}, err
		}
		applied = append(applied, "Tweaks aplicados a Default User")
	}

	return engine.StepResult{
		Action:  engine.ActionUpdate,
		Status:  "OK",
		Message: strings.Join(applied, ", "),
		Changed: true,
	}, nil
}

func (s *TweaksStep) applyDefaultUserExplorerTweaks(ctx context.Context, env *engine.Env) error {
	defaultHive := `C:\Users\Default\NTUSER.DAT`
	if !env.Sys.FileExists(defaultHive) {
		return nil
	}
	var ops []string
	if s.Cfg.ShowFileExtensions {
		ops = append(ops, `Set-ItemProperty -Path $adv -Name 'HideFileExt' -Value 0 -Type DWord`)
	}
	if s.Cfg.ShowHiddenFiles {
		ops = append(ops, `Set-ItemProperty -Path $adv -Name 'Hidden' -Value 1 -Type DWord`)
	}
	if s.Cfg.ShowDesktopThisPC {
		ops = append(ops, fmt.Sprintf(`Set-ItemProperty -Path $desk -Name %s -Value 0 -Type DWord`, psQuote(thisPCGUID)))
	}

	script := fmt.Sprintf(`
$hive = %s
$mount = 'HKU\ZeroClicDefault'
reg.exe load $mount $hive | Out-Null
try {
    $adv = 'Registry::HKEY_USERS\ZeroClicDefault\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'
    if (-not (Test-Path $adv)) { New-Item -Path $adv -Force | Out-Null }
    $desk = 'Registry::HKEY_USERS\ZeroClicDefault\Software\Microsoft\Windows\CurrentVersion\Explorer\HideDesktopIcons\NewStartPanel'
    if (-not (Test-Path $desk)) { New-Item -Path $desk -Force | Out-Null }
    %s
} finally {
    [gc]::Collect()
    [gc]::WaitForPendingFinalizers()
    reg.exe unload $mount | Out-Null
}
`, psQuote(defaultHive), strings.Join(ops, "\n    "))

	if _, err := env.Sys.RunPowerShell(ctx, script); err != nil {
		return fmt.Errorf("aplicando tweaks Explorer a Default User: %w", err)
	}
	return nil
}
