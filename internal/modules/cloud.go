package modules

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
	"github.com/informatica/zeroclic/internal/sys"
)

const (
	oneDrivePolicyPath   = `SOFTWARE\Policies\Microsoft\Windows\OneDrive`
	userShellFoldersPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`
	shellFoldersPath     = `Software\Microsoft\Windows\CurrentVersion\Explorer\Shell Folders`
	runKeyPath           = `Software\Microsoft\Windows\CurrentVersion\Run`
	oneDriveCLSID        = `CLSID\{018D5C66-4533-4307-9B53-224DE2ED1FE6}`
	oneDriveWowCLSID     = `Wow6432Node\CLSID\{018D5C66-4533-4307-9B53-224DE2ED1FE6}`
)

type shellFolderTarget struct {
	RegNames   []string
	RelLocal   string
	Display    string
}

var localFolderTargets = []shellFolderTarget{
	{
		RegNames: []string{"Desktop"},
		RelLocal: "Desktop",
		Display:  "Escritorio",
	},
	{
		RegNames: []string{"Personal", "{F42EE2D3-909F-4907-8871-4C22FC0BF756}"},
		RelLocal: "Documents",
		Display:  "Documentos",
	},
	{
		RegNames: []string{"My Pictures", "{0DDD015D-B06C-45D5-8C4C-F59713854639}"},
		RelLocal: "Pictures",
		Display:  "Imágenes",
	},
	{
		RegNames: []string{"My Music", "{A0C69A99-21C8-4671-8703-7934162FCF1D}"},
		RelLocal: "Music",
		Display:  "Música",
	},
	{
		RegNames: []string{"My Video", "{35286A68-3C57-41A1-BBB1-0EAE73D76C95}"},
		RelLocal: "Videos",
		Display:  "Videos",
	},
}

// CloudUnlinkStep detaches OneDrive sync, policies, Explorer pins, and restores local User Shell Folders.
type CloudUnlinkStep struct {
	Cfg config.CloudUnlinkConfig
}

func (s *CloudUnlinkStep) ID() string     { return "cloud.unlink" }
func (s *CloudUnlinkStep) Module() string { return "cloud_unlink" }
func (s *CloudUnlinkStep) Title() string  { return "Desvinculación de OneDrive y rutas locales" }

func (s *CloudUnlinkStep) applyDefaultUser() bool {
	return config.BoolOrDefault(s.Cfg.ApplyToDefaultUser, true)
}

func (s *CloudUnlinkStep) Plan(_ context.Context, env *engine.Env) (engine.PlanResult, error) {
	var pending []string

	if s.Cfg.DisableOneDrive {
		val, ok, _ := env.Sys.RegGetDword(sys.HKLM, oneDrivePolicyPath, "DisableFileSyncNGSC")
		if !ok || val != 1 {
			pending = append(pending, "Política HKLM DisableFileSyncNGSC=1")
		}
		if _, hasRun, _ := env.Sys.RegGetString(sys.HKCU, runKeyPath, "OneDrive"); hasRun {
			pending = append(pending, "Quitar autoinicio HKCU\\...\\Run\\OneDrive")
		}
	}

	if s.Cfg.UninstallOneDrive {
		if len(s.findOneDriveInstallers(env.Sys)) > 0 {
			pending = append(pending, "Desinstalar OneDriveSetup.exe")
		}
	}

	if s.Cfg.RestoreLocalFolders {
		for _, tf := range localFolderTargets {
			desiredExpand := `%USERPROFILE%\` + tf.RelLocal
			for _, regName := range tf.RegNames {
				cur, ok, _ := env.Sys.RegGetString(sys.HKCU, userShellFoldersPath, regName)
				if !ok || !strings.EqualFold(cur, desiredExpand) {
					pending = append(pending, fmt.Sprintf("Restaurar carpeta %s (%s -> %s)", tf.Display, regName, desiredExpand))
					break
				}
			}
		}
		if s.applyDefaultUser() {
			pending = append(pending, "Aplicar rutas locales y bloqueo OneDrive al perfil Default User")
		}
	}

	if s.Cfg.RemoveOneDriveShortcuts {
		v1, ok1, _ := env.Sys.RegGetDword(sys.HKCR, oneDriveCLSID, "System.IsPinnedToNameSpaceTree")
		if !ok1 || v1 != 0 {
			pending = append(pending, "Ocultar OneDrive del panel del Explorador")
		}
	}

	if len(pending) == 0 {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: "OneDrive ya está desvinculado y las carpetas apuntan localmente",
		}, nil
	}

	return engine.PlanResult{
		Action:  engine.ActionUpdate,
		Summary: fmt.Sprintf("%d ajustes de desvinculación de nube por aplicar", len(pending)),
		Details: pending,
	}, nil
}

func (s *CloudUnlinkStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	var actions []string

	if s.Cfg.DisableOneDrive || s.Cfg.UninstallOneDrive {
		// Best-effort terminate running OneDrive process (ignore exit code if not running).
		_, _ = env.Sys.RunCommand(ctx, "taskkill.exe", "/F", "/IM", "OneDrive.exe")
	}

	if s.Cfg.DisableOneDrive {
		if err := env.Sys.RegSetDword(sys.HKLM, oneDrivePolicyPath, "DisableFileSyncNGSC", 1); err != nil {
			return engine.StepResult{}, fmt.Errorf("configurando política DisableFileSyncNGSC: %w", err)
		}
		_ = env.Sys.RegDeleteValue(sys.HKCU, runKeyPath, "OneDrive")
		actions = append(actions, "OneDrive deshabilitado por política")
	}

	if s.Cfg.UninstallOneDrive {
		installers := s.findOneDriveInstallers(env.Sys)
		for _, exe := range installers {
			if _, err := env.Sys.RunCommand(ctx, exe, "/uninstall"); err == nil {
				actions = append(actions, "OneDrive desinstalado ("+filepath.Base(exe)+")")
			}
		}
	}

	if s.Cfg.RestoreLocalFolders {
		userProfile := env.Sys.ExpandEnvVars("%USERPROFILE%")
		for _, tf := range localFolderTargets {
			expandVal := `%USERPROFILE%\` + tf.RelLocal
			absVal := filepath.Join(userProfile, tf.RelLocal)
			if err := env.Sys.MkdirAll(absVal); err != nil {
				return engine.StepResult{}, fmt.Errorf("creando carpeta local %q: %w", absVal, err)
			}
			for _, regName := range tf.RegNames {
				if err := env.Sys.RegSetString(sys.HKCU, userShellFoldersPath, regName, expandVal, true); err != nil {
					return engine.StepResult{}, fmt.Errorf("actualizando User Shell Folders (%s): %w", regName, err)
				}
			}
			// Shell Folders uses primary non-GUID names with expanded absolute path.
			if err := env.Sys.RegSetString(sys.HKCU, shellFoldersPath, tf.RegNames[0], absVal, false); err != nil {
				return engine.StepResult{}, fmt.Errorf("actualizando Shell Folders (%s): %w", tf.RegNames[0], err)
			}
		}
		actions = append(actions, "Rutas Desktop/Documents/Pictures/Music/Videos restauradas a %USERPROFILE%")

		if s.applyDefaultUser() {
			if err := s.configureDefaultUserHive(ctx, env); err != nil {
				return engine.StepResult{}, err
			}
			actions = append(actions, "Perfil Default User actualizado para futuros usuarios")
		}
	}

	if s.Cfg.RemoveOneDriveShortcuts {
		_ = env.Sys.RegSetDword(sys.HKCR, oneDriveCLSID, "System.IsPinnedToNameSpaceTree", 0)
		_ = env.Sys.RegSetDword(sys.HKCR, oneDriveWowCLSID, "System.IsPinnedToNameSpaceTree", 0)
		actions = append(actions, "Acceso directo de OneDrive ocultado del Explorador")
	}

	return engine.StepResult{
		Action:  engine.ActionUpdate,
		Status:  "OK",
		Message: strings.Join(actions, "; "),
		Changed: true,
	}, nil
}

func (s *CloudUnlinkStep) findOneDriveInstallers(sysObj sys.System) []string {
	candidates := []string{
		sysObj.ExpandEnvVars(`%SystemRoot%\SysWOW64\OneDriveSetup.exe`),
		sysObj.ExpandEnvVars(`%SystemRoot%\System32\OneDriveSetup.exe`),
		sysObj.ExpandEnvVars(`%ProgramFiles%\Microsoft OneDrive\OneDriveSetup.exe`),
	}
	var found []string
	for _, c := range candidates {
		if sysObj.FileExists(c) {
			found = append(found, c)
		}
	}
	return found
}

func (s *CloudUnlinkStep) configureDefaultUserHive(ctx context.Context, env *engine.Env) error {
	defaultHive := `C:\Users\Default\NTUSER.DAT`
	if !env.Sys.FileExists(defaultHive) {
		return nil
	}
	script := fmt.Sprintf(`
$hive = %s
$mount = 'HKU\ZeroClicDefault'
reg.exe load $mount $hive | Out-Null
try {
    $runKey = 'Registry::HKEY_USERS\ZeroClicDefault\Software\Microsoft\Windows\CurrentVersion\Run'
    if (Test-Path $runKey) {
        Remove-ItemProperty -Path $runKey -Name 'OneDriveSetup' -ErrorAction SilentlyContinue
        Remove-ItemProperty -Path $runKey -Name 'OneDrive' -ErrorAction SilentlyContinue
    }
    $usfKey = 'Registry::HKEY_USERS\ZeroClicDefault\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders'
    if (-not (Test-Path $usfKey)) { New-Item -Path $usfKey -Force | Out-Null }
    Set-ItemProperty -Path $usfKey -Name 'Desktop' -Value '%%USERPROFILE%%\Desktop' -Type ExpandString
    Set-ItemProperty -Path $usfKey -Name 'Personal' -Value '%%USERPROFILE%%\Documents' -Type ExpandString
    Set-ItemProperty -Path $usfKey -Name 'My Pictures' -Value '%%USERPROFILE%%\Pictures' -Type ExpandString
    Set-ItemProperty -Path $usfKey -Name 'My Music' -Value '%%USERPROFILE%%\Music' -Type ExpandString
    Set-ItemProperty -Path $usfKey -Name 'My Video' -Value '%%USERPROFILE%%\Videos' -Type ExpandString
} finally {
    [gc]::Collect()
    [gc]::WaitForPendingFinalizers()
    reg.exe unload $mount | Out-Null
}
`, psQuote(defaultHive))

	_, err := env.Sys.RunPowerShell(ctx, script)
	if err != nil {
		return fmt.Errorf("configurando Default User hive (%s): %w", defaultHive, err)
	}
	return nil
}
