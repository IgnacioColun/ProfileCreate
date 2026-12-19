package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
)

// PrintProfileDetail renders a full human-readable breakdown of users, permissions, network,
// printers, cloud/bloatware policies, and tweaks for a saved profile.
func (c *Console) PrintProfileDetail(p *config.Profile) {
	if p == nil {
		return
	}
	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, c.boxTop())
	title := fmt.Sprintf("  FICHA: %s", truncateRunes(p.Metadata.Name, 58))
	fmt.Fprintln(c.Out, c.boxRow(title, c.Bold(c.Cyan(title))))
	if p.SourcePath != "" {
		srcLine := fmt.Sprintf("  ARCHIVO: %s", truncateRunes(filepath.Base(p.SourcePath), 56))
		fmt.Fprintln(c.Out, c.boxRow(srcLine, c.Dim(srcLine)))
	}
	fmt.Fprintln(c.Out, c.boxBot())

	if p.Metadata.Description != "" {
		fmt.Fprintf(c.Out, "  %s %s\n", c.Dim("Descripción:"), p.Metadata.Description)
	}

	// 1. Sistema
	fmt.Fprintf(c.Out, "\n%s %s\n", c.Matrix("[SISTEMA]"), c.DarkGreen(strings.Repeat("─", 59)))
	if p.System == nil {
		fmt.Fprintf(c.Out, "  %s\n", c.Dim("Sin cambios de sistema configurados"))
	} else {
		fmt.Fprintf(c.Out, "  Hostname    : %s\n", fallbackDash(p.System.Hostname))
		fmt.Fprintf(c.Out, "  Workgroup   : %s\n", fallbackDash(p.System.Workgroup))
		fmt.Fprintf(c.Out, "  Zona horaria: %s\n", fallbackDash(p.System.Timezone))
		fmt.Fprintf(c.Out, "  Energía     : %s  |  Auto-reinicio: %s\n", fallbackDash(p.System.PowerPlan), yesNo(p.System.RebootAtEnd))
	}

	// 2. Usuarios y permisos
	fmt.Fprintf(c.Out, "\n%s %s\n", c.Matrix(fmt.Sprintf("[USUARIOS LOCALES Y PERMISOS (%d)]", len(p.Users))), c.DarkGreen(strings.Repeat("─", 34)))
	if len(p.Users) == 0 {
		fmt.Fprintf(c.Out, "  %s\n", c.Dim("Sin usuarios locales configurados"))
	} else {
		for i, u := range p.Users {
			groupsStr := "Sin grupos extra"
			if len(u.Groups) > 0 {
				groupsStr = strings.Join(u.Groups, ", ")
			}
			pwStatus := c.Matrix("Configurada (oculta)")
			if strings.EqualFold(strings.TrimSpace(u.Password), "@prompt") {
				pwStatus = c.Yellow("Se solicitará en consola (@prompt)")
			} else if u.Password == "" {
				pwStatus = c.Dim("Sin contraseña")
			}
			neverExp := config.BoolOrDefault(u.PasswordNeverExpires, true)

			fmt.Fprintf(c.Out, "  %s %s", c.Cyan(fmt.Sprintf("[%02d]", i+1)), c.Bold(u.Username))
			if u.FullName != "" {
				fmt.Fprintf(c.Out, " (%s)", u.FullName)
			}
			fmt.Fprintln(c.Out)
			fmt.Fprintf(c.Out, "       Grupos/Rol : %s\n", c.Cyan(groupsStr))
			fmt.Fprintf(c.Out, "       Contraseña : %s  |  No expira: %s  |  AutoLogon: %s\n",
				pwStatus, yesNo(neverExp), yesNo(u.AutoLogon))
			if u.UserCannotChangePassword || u.AccountDisabled {
				fmt.Fprintf(c.Out, "       Políticas  : Bloquear cambio clave=%s | Deshabilitada=%s\n",
					yesNo(u.UserCannotChangePassword), yesNo(u.AccountDisabled))
			}
			if len(u.FolderPermissions) > 0 {
				for _, fp := range u.FolderPermissions {
					fmt.Fprintf(c.Out, "       PermisoDir : %s -> %s (crear si falta: %s)\n",
						fp.Path, c.Matrix(fp.Access), yesNo(fp.CreateIfMissing))
				}
			}
		}
	}

	// 3. Nube & Bloatware
	fmt.Fprintf(c.Out, "\n%s %s\n", c.Matrix("[NUBE / BLOATWARE]"), c.DarkGreen(strings.Repeat("─", 50)))
	if p.CloudUnlink == nil {
		fmt.Fprintf(c.Out, "  OneDrive    : %s\n", c.Dim("No configurado"))
	} else {
		fmt.Fprintf(c.Out, "  OneDrive    : Deshabilitar=%s | Desinstalar=%s | RutasLocales=%s | DefaultUser=%s\n",
			yesNo(p.CloudUnlink.DisableOneDrive),
			yesNo(p.CloudUnlink.UninstallOneDrive),
			yesNo(p.CloudUnlink.RestoreLocalFolders),
			yesNo(config.BoolOrDefault(p.CloudUnlink.ApplyToDefaultUser, true)),
		)
	}
	if p.Bloatware == nil || len(p.Bloatware.RemoveApps) == 0 {
		fmt.Fprintf(c.Out, "  Bloatware   : %s\n", c.Dim("Sin apps a eliminar"))
	} else {
		preview := strings.Join(p.Bloatware.RemoveApps, ", ")
		fmt.Fprintf(c.Out, "  Bloatware   : %d paquetes/patrones (%s)\n",
			len(p.Bloatware.RemoveApps), truncateRunes(preview, 54))
	}

	// 4. Tweaks
	fmt.Fprintf(c.Out, "\n%s %s\n", c.Matrix("[AJUSTES WINDOWS]"), c.DarkGreen(strings.Repeat("─", 51)))
	tweakList := activeTweakNames(p.Tweaks)
	if len(tweakList) == 0 {
		fmt.Fprintf(c.Out, "  %s\n", c.Dim("Sin ajustes adicionales"))
	} else {
		fmt.Fprintf(c.Out, "  Activos     : %s\n", strings.Join(tweakList, ", "))
	}

	// 5. Red, Compartidas, Unidades
	fmt.Fprintf(c.Out, "\n%s %s\n", c.Matrix("[RED, COMPARTIDAS Y UNIDADES]"), c.DarkGreen(strings.Repeat("─", 39)))
	if (p.Network == nil || len(p.Network.Interfaces) == 0) && len(p.WiFiProfiles) == 0 {
		fmt.Fprintf(c.Out, "  Red IPv4    : %s\n", c.Dim("Sin cambios de red"))
	} else {
		if p.Network != nil {
			for _, ic := range p.Network.Interfaces {
				if ic.Mode == "dhcp" {
					fmt.Fprintf(c.Out, "  Interfaz    : %s -> DHCP\n", ic.Adapter)
				} else {
					fmt.Fprintf(c.Out, "  Interfaz    : %s -> %s/%d | GW: %s | DNS: %s\n",
						ic.Adapter, ic.IPAddress, ic.PrefixLength, fallbackDash(ic.Gateway), fallbackDash(strings.Join(ic.DNSServers, ", ")))
				}
			}
		}
		for _, wp := range p.WiFiProfiles {
			sec := wp.Security
			if sec == "" {
				sec = "WPA2PSK"
			}
			fmt.Fprintf(c.Out, "  Red Wi-Fi   : %s (%s, Auto=%s)\n", wp.SSID, sec, yesNo(config.BoolOrDefault(wp.AutoConnect, true)))
		}
	}
	for _, sh := range p.SharedFolders {
		var perms []string
		for _, pr := range sh.Permissions {
			perms = append(perms, fmt.Sprintf("%s:%s", pr.Account, pr.Access))
		}
		fmt.Fprintf(c.Out, "  Compartida  : \\\\%s <- %s [%s]\n", sh.Name, sh.Path, fallbackDash(strings.Join(perms, ", ")))
	}
	for _, nd := range p.NetworkDrives {
		fmt.Fprintf(c.Out, "  Unidad Red  : %s -> %s (NuevoUsuario=%s)\n", nd.Letter, nd.UNCPath, yesNo(nd.RegisterForNewUser))
	}

	// 6. Drivers, Impresoras, Software
	fmt.Fprintf(c.Out, "\n%s %s\n", c.Matrix("[DRIVERS, IMPRESORAS Y SOFTWARE]"), c.DarkGreen(strings.Repeat("─", 36)))
	if p.Drivers != nil && len(p.Drivers.Paths) > 0 {
		fmt.Fprintf(c.Out, "  Drivers USB : %s\n", strings.Join(p.Drivers.Paths, ", "))
	}
	if len(p.Printers) == 0 {
		fmt.Fprintf(c.Out, "  Impresoras  : %s\n", c.Dim("Ninguna"))
	} else {
		for _, pr := range p.Printers {
			defTag := ""
			if pr.SetDefault {
				defTag = " [PREDETERMINADA]"
			}
			fmt.Fprintf(c.Out, "  Impresora   : %s -> %s:%d | Driver: %s%s\n", pr.Name, pr.IPAddress, pr.PortNumber, pr.DriverName, defTag)
		}
	}
	if p.Software != nil {
		if len(p.Software.LocalInstallers) > 0 {
			var names []string
			for _, li := range p.Software.LocalInstallers {
				names = append(names, li.Name)
			}
			fmt.Fprintf(c.Out, "  Inst. USB   : %s\n", strings.Join(names, ", "))
		}
		if len(p.Software.WingetPackages) > 0 {
			fmt.Fprintf(c.Out, "  Winget      : %s\n", strings.Join(p.Software.WingetPackages, ", "))
		}
	}
	if len(p.PostCommands) > 0 {
		fmt.Fprintf(c.Out, "  Comandos    : %d comando(s) personalizado(s)\n", len(p.PostCommands))
	}
	fmt.Fprintln(c.Out, c.hline())
}

func activeTweakNames(t *config.TweaksConfig) []string {
	if t == nil {
		return nil
	}
	var names []string
	if t.ShowFileExtensions {
		names = append(names, "Ver extensiones")
	}
	if t.ShowHiddenFiles {
		names = append(names, "Ver ocultos")
	}
	if t.ShowDesktopThisPC {
		names = append(names, "Icono Este equipo")
	}
	if t.ClassicContextMenu {
		names = append(names, "Menú clásico Win11")
	}
	if t.DisableConsumerFeatures {
		names = append(names, "Bloqueo apps promo")
	}
	if t.DisableTelemetry {
		names = append(names, "Baja telemetría")
	}
	if t.DisableSleepAC {
		names = append(names, "Sin suspensión AC")
	}
	if t.DisableFastStartup {
		names = append(names, "Sin Inicio Rápido")
	}
	if t.NumLockOnBoot {
		names = append(names, "NumLock al iniciar")
	}
	if t.DarkMode != nil {
		if *t.DarkMode {
			names = append(names, "Tema Oscuro")
		} else {
			names = append(names, "Tema Claro")
		}
	}
	if t.SyncClockNTP {
		names = append(names, "Reloj NTP")
	}
	if t.EnableRDP {
		names = append(names, "RDP habilitado")
	}
	if t.AllowFirewallPing {
		names = append(names, "Ping ICMPv4")
	}
	return names
}

func yesNo(v bool) string {
	if v {
		return "Sí"
	}
	return "No"
}

func fallbackDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
