package ui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
)

var defaultBloatPreset = []string{
	"Microsoft.BingNews",
	"Microsoft.BingWeather",
	"Microsoft.GamingApp",
	"Microsoft.Xbox*",
	"Clipchamp.Clipchamp",
	"Microsoft.Todos",
	"Microsoft.GetHelp",
	"Microsoft.Getstarted",
	"Microsoft.MicrosoftSolitaireCollection",
	"Microsoft.People",
	"Microsoft.PowerAutomateDesktop",
	"Microsoft.YourPhone",
	"Microsoft.549981C3F5F10",
	"SpotifyAB.SpotifyMusic",
	"BytedancePte.Ltd.TikTok",
	"Facebook.*",
	"king.com.*",
}

// RunProfileEditor opens a full interactive CMD menu to configure every section of a profile and save it to USB.
// Returns (savedProfile, savedBool).
func RunProfileEditor(c *Console, initial *config.Profile, defaultTargetPath string) (*config.Profile, bool) {
	draft, err := config.CloneProfile(initial)
	if err != nil {
		fmt.Fprintf(c.Out, "%s Error preparando editor: %v\n", c.Red("[!ERR]"), err)
		return nil, false
	}
	targetPath := draft.SourcePath
	if targetPath == "" {
		targetPath = defaultTargetPath
	}

	dirty := false
	for {
		c.ClearScreen()
		fmt.Fprintln(c.Out, c.boxTop())
		hdr := fmt.Sprintf("  EDITOR: %s", truncateRunes(draft.Metadata.Name, 58))
		fmt.Fprintln(c.Out, c.boxRow(hdr, c.Bold(c.Cyan(hdr))))
		fileLine := fmt.Sprintf("  ARCHIVO: %s", truncateRunes(filepath.Base(targetPath), 56))
		fmt.Fprintln(c.Out, c.boxRow(fileLine, c.Dim(fileLine)))
		fmt.Fprintln(c.Out, c.boxBot())

		sysStatus := "sin cambios"
		if draft.System != nil && (draft.System.Hostname != "" || draft.System.Workgroup != "") {
			sysStatus = fmt.Sprintf("Host=%s WG=%s", fallbackDash(draft.System.Hostname), fallbackDash(draft.System.Workgroup))
		}
		cloudStatus := "OFF"
		if draft.CloudUnlink != nil && (draft.CloudUnlink.DisableOneDrive || draft.CloudUnlink.RestoreLocalFolders) {
			cloudStatus = "OneDrive bloqueado + Rutas locales"
		}
		bloatCount := 0
		if draft.Bloatware != nil {
			bloatCount = len(draft.Bloatware.RemoveApps)
		}
		tweakCount := len(activeTweakNames(draft.Tweaks))
		netCount := 0
		if draft.Network != nil {
			netCount = len(draft.Network.Interfaces)
		}
		drvCount := 0
		if draft.Drivers != nil {
			drvCount = len(draft.Drivers.Paths)
		}
		appCount := 0
		if draft.Software != nil {
			appCount = len(draft.Software.WingetPackages) + len(draft.Software.LocalInstallers)
		}

		fmt.Fprintln(c.Out)
		fmt.Fprintf(c.Out, "  %s Nombre y descripción del perfil  %s\n", c.Cyan("[M]"), c.Dim("("+draft.Metadata.Name+")"))
		fmt.Fprintf(c.Out, "  %s Sistema (Hostname, WG, Zona, Energía)   %s\n", c.Matrix("[1]"), c.Dim("("+sysStatus+")"))
		fmt.Fprintf(c.Out, "  %s Usuarios locales, claves y permisos NTFS %s\n", c.Matrix("[2]"), c.Cyan(fmt.Sprintf("(%d usuario/s)", len(draft.Users))))
		fmt.Fprintf(c.Out, "  %s Desvinculación OneDrive / Carpetas      %s\n", c.Matrix("[3]"), c.Dim("("+cloudStatus+")"))
		fmt.Fprintf(c.Out, "  %s Bloatware (Apps a eliminar)             %s\n", c.Matrix("[4]"), c.Dim(fmt.Sprintf("(%d apps)", bloatCount)))
		fmt.Fprintf(c.Out, "  %s Ajustes Windows (Tweaks, RDP, Ping)     %s\n", c.Matrix("[5]"), c.Dim(fmt.Sprintf("(%d activos)", tweakCount)))
		fmt.Fprintf(c.Out, "  %s Red IPv4 y Wi-Fi (IP estática / DHCP / WLAN) %s\n", c.Matrix("[6]"), c.Dim(fmt.Sprintf("(%d LAN / %d WiFi)", netCount, len(draft.WiFiProfiles))))
		fmt.Fprintf(c.Out, "  %s Carpetas compartidas y Unidades de red  %s\n", c.Matrix("[7]"), c.Dim(fmt.Sprintf("(%d SMB / %d unidades)", len(draft.SharedFolders), len(draft.NetworkDrives))))
		fmt.Fprintf(c.Out, "  %s Impresoras TCP/IP y Drivers USB         %s\n", c.Matrix("[8]"), c.Dim(fmt.Sprintf("(%d impresoras / %d drivers)", len(draft.Printers), drvCount)))
		fmt.Fprintf(c.Out, "  %s Software (Winget / USB) y Comandos      %s\n", c.Matrix("[9]"), c.Dim(fmt.Sprintf("(%d apps / %d cmds)", appCount, len(draft.PostCommands))))
		fmt.Fprintln(c.Out, c.hline())
		saveBadge := c.Matrix("[G] Guardar en USB")
		if dirty {
			saveBadge = c.Yellow("[G] GUARDAR CAMBIOS EN USB (pendiente)")
		}
		fmt.Fprintf(c.Out, "  %s   %s Ver ficha completa   %s Volver\n\n",
			saveBadge, c.Cyan("[V]"), c.Dim("[0]"),
		)

		ans, err := c.ReadPrompt("editor")
		if err != nil {
			return nil, false
		}
		switch strings.ToLower(strings.TrimSpace(ans)) {
		case "0", "q":
			if dirty {
				conf, _ := c.ReadLine(c.Yellow("Tienes cambios sin guardar. ¿Salir sin guardar? [s/N]: "))
				if !isYes(conf) {
					continue
				}
			}
			return nil, false
		case "m":
			editMetadata(c, draft)
			dirty = true
		case "1":
			editSystem(c, draft)
			dirty = true
		case "2":
			editUsersMenu(c, draft)
			dirty = true
		case "3":
			editCloudMenu(c, draft)
			dirty = true
		case "4":
			editBloatwareMenu(c, draft)
			dirty = true
		case "5":
			editTweaksMenu(c, draft)
			dirty = true
		case "6":
			editNetworkMenu(c, draft)
			dirty = true
		case "7":
			editSharesDrivesMenu(c, draft)
			dirty = true
		case "8":
			editPrintersDriversMenu(c, draft)
			dirty = true
		case "9":
			editSoftwareCommandsMenu(c, draft)
			dirty = true
		case "v":
			c.PrintProfileDetail(draft)
			c.WaitForExit()
		case "g":
			outInput, _ := c.ReadLine(c.Cyan(fmt.Sprintf("Ruta de guardado [%s]: ", targetPath)))
			if strings.TrimSpace(outInput) != "" {
				p := strings.TrimSpace(outInput)
				if !strings.HasSuffix(strings.ToLower(p), ".yaml") && !strings.HasSuffix(strings.ToLower(p), ".yml") && !strings.HasSuffix(strings.ToLower(p), ".json") {
					p += ".yaml"
				}
				if !filepath.IsAbs(p) {
					p = filepath.Join(filepath.Dir(targetPath), p)
				}
				targetPath = p
			}
			if err := config.SaveProfile(draft, targetPath); err != nil {
				fmt.Fprintf(c.Out, "%s %v\n", c.Red("[!ERR]"), err)
				c.WaitForExit()
				continue
			}
			loaded, err := config.LoadProfile(targetPath)
			if err != nil {
				fmt.Fprintf(c.Out, "%s Guardado, pero error recargando: %v\n", c.Yellow("[!]"), err)
				c.WaitForExit()
				continue
			}
			fmt.Fprintf(c.Out, "%s Configuración guardada en %s\n", c.Matrix("[+OK]"), c.Cyan(targetPath))
			c.WaitForExit()
			return loaded, true
		default:
			fmt.Fprintln(c.Out, c.Yellow("[!] Opción no reconocida."))
		}
	}
}

func editMetadata(c *Console, p *config.Profile) {
	name := readDefault(c, "Nombre del perfil", p.Metadata.Name)
	desc := readDefault(c, "Descripción", p.Metadata.Description)
	p.Metadata.Name = name
	p.Metadata.Description = desc
}

func editSystem(c *Console, p *config.Profile) {
	if p.System == nil {
		p.System = &config.SystemConfig{}
	}
	fmt.Fprintln(c.Out, c.Dim("  Tip: Admite nombre fijo, NOT-{SEQ:5}, PC-{SEQ:5}, PC-{MAC4}, {SERIAL} o @prompt ('-' limpia)."))
	p.System.Hostname = readOptionalClear(c, "Hostname", p.System.Hostname)
	p.System.Workgroup = readOptionalClear(c, "Grupo de trabajo (Workgroup)", p.System.Workgroup)
	p.System.Timezone = readOptionalClear(c, "Zona horaria (ej. Pacific SA Standard Time)", p.System.Timezone)
	ppAns, _ := c.ReadLine(c.Cyan("Plan de energía [1] Equilibrado  [2] Alto rendimiento  [3] Economizador  [Enter=mantener]: "))
	switch strings.TrimSpace(ppAns) {
	case "1":
		p.System.PowerPlan = "balanced"
	case "2":
		p.System.PowerPlan = "high_performance"
	case "3":
		p.System.PowerPlan = "power_saver"
	}
	reb, _ := c.ReadLine(c.Cyan(fmt.Sprintf("¿Reiniciar automáticamente al terminar? [%s] (s/n/Enter): ", yesNo(p.System.RebootAtEnd))))
	if strings.TrimSpace(reb) != "" {
		p.System.RebootAtEnd = isYes(reb)
	}
}

func editUsersMenu(c *Console, p *config.Profile) {
	for {
		c.ClearScreen()
		fmt.Fprintln(c.Out, c.Matrix(">> EDITOR DE USUARIOS LOCALES Y PERMISOS <<"))
		fmt.Fprintln(c.Out, c.hline())
		if len(p.Users) == 0 {
			fmt.Fprintln(c.Out, c.Dim("  (No hay usuarios definidos todavía)"))
		} else {
			for i, u := range p.Users {
				pwTxt := "sin clave"
				if strings.EqualFold(u.Password, "@prompt") {
					pwTxt = "@prompt"
				} else if u.Password != "" {
					pwTxt = "clave OK"
				}
				fmt.Fprintf(c.Out, "  %s %-15s | Grupos: %-20s | %s | Permisos: %d\n",
					c.Matrix(fmt.Sprintf("[%d]", i+1)),
					u.Username,
					truncateRunes(strings.Join(u.Groups, ","), 20),
					pwTxt,
					len(u.FolderPermissions),
				)
			}
		}
		fmt.Fprintln(c.Out, c.hline())
		fmt.Fprintf(c.Out, "  %s Agregar usuario   %s Editar usuario   %s Eliminar usuario   %s Volver\n\n",
			c.Matrix("[A]"), c.Cyan("[E]"), c.Red("[D]"), c.Dim("[0]"),
		)
		cmd, err := c.ReadPrompt("usuarios")
		if err != nil {
			return
		}
		switch strings.ToLower(strings.TrimSpace(cmd)) {
		case "0", "q":
			return
		case "a":
			if u, ok := promptNewUser(c); ok {
				p.Users = append(p.Users, u)
			}
		case "e":
			if len(p.Users) == 0 {
				continue
			}
			idxStr, _ := c.ReadLine(c.Cyan("Número de usuario a editar: "))
			idx, err := strconv.Atoi(strings.TrimSpace(idxStr))
			if err == nil && idx >= 1 && idx <= len(p.Users) {
				editSingleUser(c, &p.Users[idx-1])
			}
		case "d":
			if len(p.Users) == 0 {
				continue
			}
			idxStr, _ := c.ReadLine(c.Cyan("Número de usuario a eliminar: "))
			idx, err := strconv.Atoi(strings.TrimSpace(idxStr))
			if err == nil && idx >= 1 && idx <= len(p.Users) {
				p.Users = append(p.Users[:idx-1], p.Users[idx:]...)
			}
		}
	}
}

func promptNewUser(c *Console) (config.UserConfig, bool) {
	uname, _ := c.ReadLine(c.Cyan("Nombre de usuario local (ej. Oficina): "))
	uname = strings.TrimSpace(uname)
	if uname == "" {
		return config.UserConfig{}, false
	}
	fullName, _ := c.ReadLine(c.Cyan(fmt.Sprintf("Nombre completo [%s]: ", uname)))
	if strings.TrimSpace(fullName) == "" {
		fullName = uname
	}
	pw, _ := c.ReadLine(c.Cyan("Contraseña (deja vacío sin clave, o @prompt para pedir al instalar): "))
	groups := promptGroupsSelection(c, []string{"Users"})
	neverExpAns, _ := c.ReadLine(c.Cyan("¿La contraseña nunca expira? [S/n]: "))
	neverExp := !strings.EqualFold(neverExpAns, "n") && !strings.EqualFold(neverExpAns, "no")
	cantChangeAns, _ := c.ReadLine(c.Cyan("¿Impedir que el usuario cambie su contraseña? [s/N]: "))
	autoAns, _ := c.ReadLine(c.Cyan("¿Activar inicio de sesión automático (AutoLogon)? [s/N]: "))

	u := config.UserConfig{
		Username:                 uname,
		FullName:                 strings.TrimSpace(fullName),
		Password:                 pw,
		Groups:                   groups,
		PasswordNeverExpires:     config.BoolPtr(neverExp),
		UserCannotChangePassword: isYes(cantChangeAns),
		AutoLogon:                isYes(autoAns),
	}
	for {
		addPerm, _ := c.ReadLine(c.Cyan("¿Agregar permiso NTFS sobre alguna carpeta local? [s/N]: "))
		if !isYes(addPerm) {
			break
		}
		if fp, ok := promptFolderPermission(c); ok {
			u.FolderPermissions = append(u.FolderPermissions, fp)
		}
	}
	return u, true
}

func editSingleUser(c *Console, u *config.UserConfig) {
	for {
		fmt.Fprintf(c.Out, "\n  Editando usuario: %s\n", c.Bold(c.Cyan(u.Username)))
		fmt.Fprintf(c.Out, "  [1] Nombre completo (%s)\n", u.FullName)
		fmt.Fprintf(c.Out, "  [2] Cambiar contraseña\n")
		fmt.Fprintf(c.Out, "  [3] Grupos/Rol (%s)\n", strings.Join(u.Groups, ", "))
		fmt.Fprintf(c.Out, "  [4] Clave nunca expira (%s)\n", yesNo(config.BoolOrDefault(u.PasswordNeverExpires, true)))
		fmt.Fprintf(c.Out, "  [5] Bloquear cambio de clave (%s)\n", yesNo(u.UserCannotChangePassword))
		fmt.Fprintf(c.Out, "  [6] AutoLogon (%s)\n", yesNo(u.AutoLogon))
		fmt.Fprintf(c.Out, "  [7] Agregar permiso NTFS a carpeta (%d actuales)\n", len(u.FolderPermissions))
		fmt.Fprintf(c.Out, "  [8] Limpiar permisos NTFS\n")
		fmt.Fprintf(c.Out, "  [0] Listo\n")
		ch, _ := c.ReadPrompt("usuario")
		switch strings.TrimSpace(ch) {
		case "0", "":
			return
		case "1":
			u.FullName = readDefault(c, "Nombre completo", u.FullName)
		case "2":
			pw, _ := c.ReadLine(c.Cyan("Nueva contraseña (vacío=sin clave, @prompt=pedir al ejecutar): "))
			u.Password = pw
		case "3":
			u.Groups = promptGroupsSelection(c, u.Groups)
		case "4":
			cur := config.BoolOrDefault(u.PasswordNeverExpires, true)
			u.PasswordNeverExpires = config.BoolPtr(!cur)
		case "5":
			u.UserCannotChangePassword = !u.UserCannotChangePassword
		case "6":
			u.AutoLogon = !u.AutoLogon
		case "7":
			if fp, ok := promptFolderPermission(c); ok {
				u.FolderPermissions = append(u.FolderPermissions, fp)
			}
		case "8":
			u.FolderPermissions = nil
		}
	}
}

func promptGroupsSelection(c *Console, current []string) []string {
	fmt.Fprintln(c.Out, "   Rol/Grupos -> [1] Administrador (Administrators)  [2] Usuario estándar (Users)  [3] Usuario + Escritorio Remoto  [4] Manual")
	ch, _ := c.ReadLine(c.Cyan(fmt.Sprintf("   Elige opción [%s]: ", strings.Join(current, ","))))
	switch strings.TrimSpace(ch) {
	case "1":
		return []string{"Administrators"}
	case "2":
		return []string{"Users"}
	case "3":
		return []string{"Users", "Remote Desktop Users"}
	case "4":
		raw, _ := c.ReadLine(c.Cyan("   Grupos separados por coma: "))
		var out []string
		for _, g := range strings.Split(raw, ",") {
			if t := strings.TrimSpace(g); t != "" {
				out = append(out, t)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return current
}

func promptFolderPermission(c *Console) (config.FolderPermissionSpec, bool) {
	path, _ := c.ReadLine(c.Cyan("   Ruta de carpeta (ej. C:\\TrabajoLocal): "))
	path = strings.TrimSpace(path)
	if path == "" {
		return config.FolderPermissionSpec{}, false
	}
	accAns, _ := c.ReadLine(c.Cyan("   Nivel -> [1] Read  [2] Modify  [3] FullControl [2]: "))
	access := "Modify"
	switch strings.TrimSpace(accAns) {
	case "1":
		access = "Read"
	case "3":
		access = "FullControl"
	}
	createAns, _ := c.ReadLine(c.Cyan("   ¿Crear carpeta si no existe? [S/n]: "))
	return config.FolderPermissionSpec{
		Path:            path,
		Access:          access,
		CreateIfMissing: !strings.EqualFold(createAns, "n") && !strings.EqualFold(createAns, "no"),
	}, true
}

func editCloudMenu(c *Console, p *config.Profile) {
	if p.CloudUnlink == nil {
		p.CloudUnlink = &config.CloudUnlinkConfig{ApplyToDefaultUser: config.BoolPtr(true)}
	}
	for {
		cu := p.CloudUnlink
		fmt.Fprintf(c.Out, "\n  [1] Deshabilitar OneDrive por política : %s\n", onOff(cu.DisableOneDrive))
		fmt.Fprintf(c.Out, "  [2] Desinstalar OneDriveSetup.exe      : %s\n", onOff(cu.UninstallOneDrive))
		fmt.Fprintf(c.Out, "  [3] Restaurar carpetas locales         : %s\n", onOff(cu.RestoreLocalFolders))
		fmt.Fprintf(c.Out, "  [4] Ocultar OneDrive del Explorador    : %s\n", onOff(cu.RemoveOneDriveShortcuts))
		fmt.Fprintf(c.Out, "  [5] Aplicar también a Default User     : %s\n", onOff(config.BoolOrDefault(cu.ApplyToDefaultUser, true)))
		fmt.Fprintln(c.Out, "  [0] Volver")
		ch, _ := c.ReadPrompt("onedrive")
		switch strings.TrimSpace(ch) {
		case "0", "":
			return
		case "1":
			cu.DisableOneDrive = !cu.DisableOneDrive
		case "2":
			cu.UninstallOneDrive = !cu.UninstallOneDrive
		case "3":
			cu.RestoreLocalFolders = !cu.RestoreLocalFolders
		case "4":
			cu.RemoveOneDriveShortcuts = !cu.RemoveOneDriveShortcuts
		case "5":
			cur := config.BoolOrDefault(cu.ApplyToDefaultUser, true)
			cu.ApplyToDefaultUser = config.BoolPtr(!cur)
		}
	}
}

func editBloatwareMenu(c *Console, p *config.Profile) {
	if p.Bloatware == nil {
		p.Bloatware = &config.BloatwareConfig{RemoveForAllUsers: config.BoolPtr(true)}
	}
	for {
		fmt.Fprintf(c.Out, "\n  Paquetes configurados (%d):\n", len(p.Bloatware.RemoveApps))
		for i, app := range p.Bloatware.RemoveApps {
			fmt.Fprintf(c.Out, "   %2d. %s\n", i+1, app)
		}
		fmt.Fprintln(c.Out, "  [P] Cargar lista recomendada  [+] Agregar patrón  [-] Quitar #  [C] Limpiar  [0] Volver")
		ch, _ := c.ReadPrompt("bloatware")
		switch strings.ToLower(strings.TrimSpace(ch)) {
		case "0", "":
			return
		case "p":
			p.Bloatware.RemoveApps = append([]string(nil), defaultBloatPreset...)
		case "+":
			pat, _ := c.ReadLine(c.Cyan("  Nombre o comodín Appx (ej. Microsoft.Xbox*): "))
			if strings.TrimSpace(pat) != "" {
				p.Bloatware.RemoveApps = append(p.Bloatware.RemoveApps, strings.TrimSpace(pat))
			}
		case "-":
			idxStr, _ := c.ReadLine(c.Cyan("  Número a quitar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.Bloatware.RemoveApps) {
				p.Bloatware.RemoveApps = append(p.Bloatware.RemoveApps[:idx-1], p.Bloatware.RemoveApps[idx:]...)
			}
		case "c":
			p.Bloatware.RemoveApps = nil
		}
	}
}

func editTweaksMenu(c *Console, p *config.Profile) {
	if p.Tweaks == nil {
		p.Tweaks = &config.TweaksConfig{ApplyToDefaultUser: config.BoolPtr(true)}
	}
	for {
		t := p.Tweaks
		darkStr := "[SIN CAMBIO]"
		if t.DarkMode != nil {
			if *t.DarkMode {
				darkStr = "[OSCURO]"
			} else {
				darkStr = "[CLARO ]"
			}
		}
		fmt.Fprintf(c.Out, "\n  [1] Mostrar extensiones de archivo : %s\n", onOff(t.ShowFileExtensions))
		fmt.Fprintf(c.Out, "  [2] Mostrar archivos ocultos       : %s\n", onOff(t.ShowHiddenFiles))
		fmt.Fprintf(c.Out, "  [3] Icono 'Este equipo' Escritorio : %s\n", onOff(t.ShowDesktopThisPC))
		fmt.Fprintf(c.Out, "  [4] Menú contextual clásico Win11  : %s\n", onOff(t.ClassicContextMenu))
		fmt.Fprintf(c.Out, "  [5] Bloquear apps promocionales    : %s\n", onOff(t.DisableConsumerFeatures))
		fmt.Fprintf(c.Out, "  [6] Reducir telemetría             : %s\n", onOff(t.DisableTelemetry))
		fmt.Fprintf(c.Out, "  [7] Desactivar suspensión (AC)     : %s\n", onOff(t.DisableSleepAC))
		fmt.Fprintf(c.Out, "  [8] Habilitar Escritorio Remoto    : %s\n", onOff(t.EnableRDP))
		fmt.Fprintf(c.Out, "  [9] Permitir Ping ICMPv4 Firewall  : %s\n", onOff(t.AllowFirewallPing))
		fmt.Fprintf(c.Out, "  [A] Desactivar Inicio Rápido       : %s\n", onOff(t.DisableFastStartup))
		fmt.Fprintf(c.Out, "  [B] NumLock activo al iniciar      : %s\n", onOff(t.NumLockOnBoot))
		fmt.Fprintf(c.Out, "  [C] Sincronizar reloj NTP          : %s\n", onOff(t.SyncClockNTP))
		fmt.Fprintf(c.Out, "  [D] Tema Windows (Oscuro/Claro)    : %s\n", darkStr)
		fmt.Fprintln(c.Out, "  [0] Volver")
		ch, _ := c.ReadPrompt("tweaks")
		switch strings.ToLower(strings.TrimSpace(ch)) {
		case "0", "":
			return
		case "1":
			t.ShowFileExtensions = !t.ShowFileExtensions
		case "2":
			t.ShowHiddenFiles = !t.ShowHiddenFiles
		case "3":
			t.ShowDesktopThisPC = !t.ShowDesktopThisPC
		case "4":
			t.ClassicContextMenu = !t.ClassicContextMenu
		case "5":
			t.DisableConsumerFeatures = !t.DisableConsumerFeatures
		case "6":
			t.DisableTelemetry = !t.DisableTelemetry
		case "7":
			t.DisableSleepAC = !t.DisableSleepAC
		case "8":
			t.EnableRDP = !t.EnableRDP
		case "9":
			t.AllowFirewallPing = !t.AllowFirewallPing
		case "a":
			t.DisableFastStartup = !t.DisableFastStartup
		case "b":
			t.NumLockOnBoot = !t.NumLockOnBoot
		case "c":
			t.SyncClockNTP = !t.SyncClockNTP
		case "d":
			if t.DarkMode == nil {
				t.DarkMode = config.BoolPtr(true)
			} else if *t.DarkMode {
				t.DarkMode = config.BoolPtr(false)
			} else {
				t.DarkMode = nil
			}
		}
	}
}

func editNetworkMenu(c *Console, p *config.Profile) {
	if p.Network == nil {
		p.Network = &config.NetworkConfig{}
	}
	for {
		fmt.Fprintf(c.Out, "\n  Interfaces IPv4 (%d):\n", len(p.Network.Interfaces))
		for i, ic := range p.Network.Interfaces {
			if ic.Mode == "dhcp" {
				fmt.Fprintf(c.Out, "   [%d] %s -> DHCP\n", i+1, ic.Adapter)
			} else {
				fmt.Fprintf(c.Out, "   [%d] %s -> %s/%d GW:%s DNS:%s\n", i+1, ic.Adapter, ic.IPAddress, ic.PrefixLength, ic.Gateway, strings.Join(ic.DNSServers, ","))
			}
		}
		fmt.Fprintf(c.Out, "  Redes Wi-Fi (%d):\n", len(p.WiFiProfiles))
		for i, wp := range p.WiFiProfiles {
			fmt.Fprintf(c.Out, "   [W%d] %s (%s)\n", i+1, wp.SSID, wp.Security)
		}
		fmt.Fprintln(c.Out, "  [A] +Interfaz IP  [D] -Interfaz #  [W] +Wi-Fi  [Q] -Wi-Fi #  [0] Volver")
		ch, _ := c.ReadPrompt("red")
		switch strings.ToLower(strings.TrimSpace(ch)) {
		case "0", "":
			return
		case "a":
			adapter := readDefault(c, "Adaptador (ej. Ethernet, Wi-Fi o auto)", "auto")
			modeAns, _ := c.ReadLine(c.Cyan("  Modo -> [1] DHCP  [2] IP Estática: "))
			if strings.TrimSpace(modeAns) == "1" {
				p.Network.Interfaces = append(p.Network.Interfaces, config.InterfaceConfig{Adapter: adapter, Mode: "dhcp"})
			} else if strings.TrimSpace(modeAns) == "2" {
				ip, _ := c.ReadLine(c.Cyan("  IPv4 (ej. 192.168.10.50): "))
				mask := readDefault(c, "Máscara", "255.255.255.0")
				gw, _ := c.ReadLine(c.Cyan("  Gateway (ej. 192.168.10.1): "))
				dnsRaw, _ := c.ReadLine(c.Cyan("  DNS separados por coma (ej. 192.168.10.10,1.1.1.1): "))
				var dns []string
				for _, d := range strings.Split(dnsRaw, ",") {
					if t := strings.TrimSpace(d); t != "" {
						dns = append(dns, t)
					}
				}
				prefix, _ := config.MaskToPrefix(mask)
				p.Network.Interfaces = append(p.Network.Interfaces, config.InterfaceConfig{
					Adapter:      adapter,
					Mode:         "static",
					IPAddress:    strings.TrimSpace(ip),
					SubnetMask:   mask,
					PrefixLength: prefix,
					Gateway:      strings.TrimSpace(gw),
					DNSServers:   dns,
				})
			}
		case "d":
			idxStr, _ := c.ReadLine(c.Cyan("  Número de interfaz a eliminar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.Network.Interfaces) {
				p.Network.Interfaces = append(p.Network.Interfaces[:idx-1], p.Network.Interfaces[idx:]...)
			}
		case "w":
			ssid, _ := c.ReadLine(c.Cyan("  Nombre de red Wi-Fi (SSID): "))
			ssid = strings.TrimSpace(ssid)
			if ssid == "" {
				continue
			}
			secAns, _ := c.ReadLine(c.Cyan("  Seguridad -> [1] WPA2PSK  [2] WPA3SAE  [3] Abierta [1]: "))
			sec := "WPA2PSK"
			switch strings.TrimSpace(secAns) {
			case "2":
				sec = "WPA3SAE"
			case "3":
				sec = "open"
			}
			pw := ""
			if sec != "open" {
				pw, _ = c.ReadLine(c.Cyan("  Clave Wi-Fi (o @prompt): "))
			}
			hidAns, _ := c.ReadLine(c.Cyan("  ¿Red oculta? [s/N]: "))
			p.WiFiProfiles = append(p.WiFiProfiles, config.WiFiProfileConfig{
				SSID:        ssid,
				Password:    pw,
				Security:    sec,
				AutoConnect: config.BoolPtr(true),
				Hidden:      isYes(hidAns),
			})
		case "q":
			idxStr, _ := c.ReadLine(c.Cyan("  Número de Wi-Fi a eliminar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.WiFiProfiles) {
				p.WiFiProfiles = append(p.WiFiProfiles[:idx-1], p.WiFiProfiles[idx:]...)
			}
		}
	}
}

func editSharesDrivesMenu(c *Console, p *config.Profile) {
	for {
		fmt.Fprintf(c.Out, "\n  Carpetas compartidas (%d):\n", len(p.SharedFolders))
		for i, sh := range p.SharedFolders {
			fmt.Fprintf(c.Out, "   [S%d] %s -> %s\n", i+1, sh.Name, sh.Path)
		}
		fmt.Fprintf(c.Out, "  Unidades de red (%d):\n", len(p.NetworkDrives))
		for i, nd := range p.NetworkDrives {
			fmt.Fprintf(c.Out, "   [M%d] %s -> %s\n", i+1, nd.Letter, nd.UNCPath)
		}
		fmt.Fprintln(c.Out, "  [1] +Carpeta compartida  [2] -Carpeta #  [3] +Unidad red  [4] -Unidad #  [0] Volver")
		ch, _ := c.ReadPrompt("recursos")
		switch strings.TrimSpace(ch) {
		case "0", "":
			return
		case "1":
			name, _ := c.ReadLine(c.Cyan("  Nombre del recurso (ej. Escaner): "))
			path, _ := c.ReadLine(c.Cyan("  Ruta local (ej. C:\\Escaner): "))
			acc := readDefault(c, "Cuenta/Grupo (ej. Users, Everyone o usuario)", "Users")
			permAns, _ := c.ReadLine(c.Cyan("  Permiso -> [1] Read  [2] Change  [3] Full [2]: "))
			accLevel := "Change"
			if strings.TrimSpace(permAns) == "1" {
				accLevel = "Read"
			} else if strings.TrimSpace(permAns) == "3" {
				accLevel = "Full"
			}
			if strings.TrimSpace(name) != "" && strings.TrimSpace(path) != "" {
				p.SharedFolders = append(p.SharedFolders, config.SharedFolderConfig{
					Name:            strings.TrimSpace(name),
					Path:            strings.TrimSpace(path),
					CreateIfMissing: config.BoolPtr(true),
					Permissions:     []config.SharePermissionSpec{{Account: acc, Access: accLevel}},
				})
			}
		case "2":
			idxStr, _ := c.ReadLine(c.Cyan("  Número de carpeta compartida a eliminar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.SharedFolders) {
				p.SharedFolders = append(p.SharedFolders[:idx-1], p.SharedFolders[idx:]...)
			}
		case "3":
			letter, _ := c.ReadLine(c.Cyan("  Letra de unidad (ej. Z): "))
			unc, _ := c.ReadLine(c.Cyan("  Ruta UNC (ej. \\\\192.168.10.10\\Compartido): "))
			label, _ := c.ReadLine(c.Cyan("  Etiqueta en Explorador (opcional): "))
			if norm, err := config.NormalizeDriveLetter(letter); err == nil && strings.TrimSpace(unc) != "" {
				p.NetworkDrives = append(p.NetworkDrives, config.NetworkDriveConfig{
					Letter:             norm,
					UNCPath:            strings.TrimSpace(unc),
					Label:              strings.TrimSpace(label),
					Persistent:         config.BoolPtr(true),
					RegisterForNewUser: true,
				})
			}
		case "4":
			idxStr, _ := c.ReadLine(c.Cyan("  Número de unidad a eliminar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.NetworkDrives) {
				p.NetworkDrives = append(p.NetworkDrives[:idx-1], p.NetworkDrives[idx:]...)
			}
		}
	}
}

func editPrintersDriversMenu(c *Console, p *config.Profile) {
	if p.Drivers == nil {
		p.Drivers = &config.DriversConfig{Recursive: config.BoolPtr(true)}
	}
	for {
		fmt.Fprintf(c.Out, "\n  Impresoras TCP/IP (%d):\n", len(p.Printers))
		for i, pr := range p.Printers {
			fmt.Fprintf(c.Out, "   [P%d] %s (%s:%d) | %s\n", i+1, pr.Name, pr.IPAddress, pr.PortNumber, pr.DriverName)
		}
		fmt.Fprintf(c.Out, "  Rutas Drivers USB (%d):\n", len(p.Drivers.Paths))
		for i, dp := range p.Drivers.Paths {
			fmt.Fprintf(c.Out, "   [D%d] %s\n", i+1, dp)
		}
		fmt.Fprintln(c.Out, "  [1] +Impresora TCP/IP  [2] -Impresora #  [3] +Ruta Driver USB  [4] -Driver #  [0] Volver")
		ch, _ := c.ReadPrompt("impresoras")
		switch strings.TrimSpace(ch) {
		case "0", "":
			return
		case "1":
			name, _ := c.ReadLine(c.Cyan("  Nombre de impresora: "))
			ip, _ := c.ReadLine(c.Cyan("  IP de impresora (ej. 192.168.10.200): "))
			drv := readDefault(c, "Nombre exacto del driver", "Microsoft IPP Class Driver")
			inf, _ := c.ReadLine(c.Cyan("  Ruta .inf relativa en USB (opcional): "))
			defAns, _ := c.ReadLine(c.Cyan("  ¿Establecer como predeterminada? [s/N]: "))
			if strings.TrimSpace(name) != "" && strings.TrimSpace(ip) != "" {
				p.Printers = append(p.Printers, config.PrinterConfig{
					Name:       strings.TrimSpace(name),
					IPAddress:  strings.TrimSpace(ip),
					PortName:   "IP_" + strings.TrimSpace(ip),
					PortNumber: 9100,
					DriverName: drv,
					InfPath:    strings.TrimSpace(inf),
					SetDefault: isYes(defAns),
				})
			}
		case "2":
			idxStr, _ := c.ReadLine(c.Cyan("  Número de impresora a eliminar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.Printers) {
				p.Printers = append(p.Printers[:idx-1], p.Printers[idx:]...)
			}
		case "3":
			dp, _ := c.ReadLine(c.Cyan("  Ruta relativa en USB (ej. .\\drivers\\chipset): "))
			if strings.TrimSpace(dp) != "" {
				p.Drivers.Paths = append(p.Drivers.Paths, strings.TrimSpace(dp))
			}
		case "4":
			idxStr, _ := c.ReadLine(c.Cyan("  Número de ruta driver a eliminar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.Drivers.Paths) {
				p.Drivers.Paths = append(p.Drivers.Paths[:idx-1], p.Drivers.Paths[idx:]...)
			}
		}
	}
}

func editSoftwareCommandsMenu(c *Console, p *config.Profile) {
	if p.Software == nil {
		p.Software = &config.SoftwareConfig{}
	}
	for {
		fmt.Fprintf(c.Out, "\n  Paquetes Winget (%d): %s\n", len(p.Software.WingetPackages), strings.Join(p.Software.WingetPackages, ", "))
		fmt.Fprintf(c.Out, "  Instaladores USB (%d):\n", len(p.Software.LocalInstallers))
		for i, li := range p.Software.LocalInstallers {
			fmt.Fprintf(c.Out, "   [I%d] %s -> %s (%s)\n", i+1, li.Name, li.Path, li.Args)
		}
		fmt.Fprintf(c.Out, "  Comandos posteriores (%d):\n", len(p.PostCommands))
		for i, cmd := range p.PostCommands {
			fmt.Fprintf(c.Out, "   [C%d] %s [%s]: %s\n", i+1, cmd.Name, fallbackDash(cmd.Shell), cmd.Run)
		}
		fmt.Fprintln(c.Out, "  [1] +Winget ID  [2] -Winget #  [3] +Instalador USB  [4] -Inst #  [5] +Comando  [6] -Cmd #  [0] Volver")
		ch, _ := c.ReadPrompt("software")
		switch strings.TrimSpace(ch) {
		case "0", "":
			return
		case "1":
			id, _ := c.ReadLine(c.Cyan("  ID de Winget (ej. 7zip.7zip, Google.Chrome): "))
			if strings.TrimSpace(id) != "" {
				p.Software.WingetPackages = append(p.Software.WingetPackages, strings.TrimSpace(id))
			}
		case "2":
			idxStr, _ := c.ReadLine(c.Cyan("  Índice Winget a eliminar (1..N): "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.Software.WingetPackages) {
				p.Software.WingetPackages = append(p.Software.WingetPackages[:idx-1], p.Software.WingetPackages[idx:]...)
			}
		case "3":
			name, _ := c.ReadLine(c.Cyan("  Nombre descriptivo: "))
			path, _ := c.ReadLine(c.Cyan("  Ruta relativa en USB (ej. .\\installers\\7z.msi): "))
			args, _ := c.ReadLine(c.Cyan("  Argumentos silenciosos (ej. /S o /qn): "))
			if strings.TrimSpace(name) != "" && strings.TrimSpace(path) != "" {
				p.Software.LocalInstallers = append(p.Software.LocalInstallers, config.LocalInstallerSpec{
					Name: strings.TrimSpace(name),
					Path: strings.TrimSpace(path),
					Args: strings.TrimSpace(args),
				})
			}
		case "4":
			idxStr, _ := c.ReadLine(c.Cyan("  Número de instalador a eliminar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.Software.LocalInstallers) {
				p.Software.LocalInstallers = append(p.Software.LocalInstallers[:idx-1], p.Software.LocalInstallers[idx:]...)
			}
		case "5":
			name, _ := c.ReadLine(c.Cyan("  Nombre del comando: "))
			sh := readDefault(c, "Shell (powershell/cmd)", "powershell")
			runStr, _ := c.ReadLine(c.Cyan("  Comando a ejecutar: "))
			if strings.TrimSpace(name) != "" && strings.TrimSpace(runStr) != "" {
				p.PostCommands = append(p.PostCommands, config.PostCommandConfig{
					Name:  strings.TrimSpace(name),
					Shell: strings.ToLower(sh),
					Run:   strings.TrimSpace(runStr),
				})
			}
		case "6":
			idxStr, _ := c.ReadLine(c.Cyan("  Número de comando a eliminar: "))
			if idx, err := strconv.Atoi(strings.TrimSpace(idxStr)); err == nil && idx >= 1 && idx <= len(p.PostCommands) {
				p.PostCommands = append(p.PostCommands[:idx-1], p.PostCommands[idx:]...)
			}
		}
	}
}

func readDefault(c *Console, label, current string) string {
	ans, _ := c.ReadLine(c.Cyan(fmt.Sprintf("  %s [%s]: ", label, current)))
	if strings.TrimSpace(ans) == "" {
		return current
	}
	return strings.TrimSpace(ans)
}

func readOptionalClear(c *Console, label, current string) string {
	ans, _ := c.ReadLine(c.Cyan(fmt.Sprintf("  %s [%s]: ", label, fallbackDash(current))))
	t := strings.TrimSpace(ans)
	if t == "" {
		return current
	}
	if t == "-" {
		return ""
	}
	return t
}

func onOff(v bool) string {
	if v {
		return "[ON ]"
	}
	return "[OFF]"
}

func isYes(s string) bool {
	t := strings.ToLower(strings.TrimSpace(s))
	return t == "s" || t == "si" || t == "sí" || t == "y" || t == "yes"
}
