package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
)

// RunProfileWizard walks the technician through creating or cloning a profile draft and opens it in the Editor.
func RunProfileWizard(c *Console, targetDir string, existing ...*config.Profile) (*config.Profile, error) {
	c.ClearScreen()
	fmt.Fprintln(c.Out, c.Matrix(">> CREAR NUEVA CONFIGURACIÓN PARA USB <<"))
	fmt.Fprintln(c.Out, c.hline())
	fmt.Fprintf(c.Out, "  %s Asistente rápido + Editor completo %s\n", c.Matrix("[1]"), c.Dim("(recomendado)"))
	fmt.Fprintf(c.Out, "  %s Abrir Editor modular directamente\n", c.Cyan("[2]"))
	if len(existing) > 0 {
		fmt.Fprintf(c.Out, "  %s Clonar un perfil existente (Notebooks / PC / etc.)\n", c.Cyan("[3]"))
	}
	fmt.Fprintf(c.Out, "  %s Volver\n\n", c.Dim("[0]"))

	modeAns, err := c.ReadPrompt("modo [1]")
	if err != nil || strings.TrimSpace(modeAns) == "0" {
		return nil, nil
	}

	if strings.TrimSpace(modeAns) == "3" && len(existing) > 0 {
		for i, ep := range existing {
			fmt.Fprintf(c.Out, "   [%02d] %s (%s)\n", i+1, ep.Metadata.Name, filepath.Base(ep.SourcePath))
		}
		src, ok := c.pickProfile(existing, "clonar")
		if !ok {
			return nil, nil
		}
		cloned, err := config.CloneProfile(src)
		if err != nil {
			return nil, err
		}
		fileStem, _ := c.ReadLine(c.Cyan("Nombre del nuevo archivo (ej. perfil_notebook_ventas): "))
		if strings.TrimSpace(fileStem) == "" {
			fileStem = strings.TrimSuffix(filepath.Base(src.SourcePath), filepath.Ext(src.SourcePath)) + "_copia"
		}
		fileStem = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(fileStem), ".yaml"), ".yml")
		cloned.Metadata.Name = readDefault(c, "Nuevo nombre descriptivo", src.Metadata.Name+" (Copia)")
		outPath := filepath.Join(targetDir, fileStem+".yaml")
		cloned.SourcePath = outPath
		saved, savedOK := RunProfileEditor(c, cloned, outPath)
		if !savedOK {
			return nil, nil
		}
		return saved, nil
	}

	if strings.TrimSpace(modeAns) == "2" {
		fileStem, _ := c.ReadLine(c.Cyan("Nombre de archivo (ej. perfil_bodega): "))
		if strings.TrimSpace(fileStem) == "" {
			fileStem = "perfil_personalizado"
		}
		fileStem = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(fileStem), ".yaml"), ".yml")
		profName, _ := c.ReadLine(c.Cyan("Nombre descriptivo [Nueva Configuración]: "))
		if strings.TrimSpace(profName) == "" {
			profName = "Nueva Configuración"
		}
		outPath := filepath.Join(targetDir, fileStem+".yaml")
		draft := &config.Profile{
			Version: "1.0",
			Metadata: config.ProfileMeta{
				Name:        strings.TrimSpace(profName),
				Description: "Configuración personalizada ProfileCreate",
			},
		}
		saved, ok := RunProfileEditor(c, draft, outPath)
		if !ok {
			return nil, nil
		}
		return saved, nil
	}

	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, c.Dim("  Completa los pasos rápidos (ENTER para valores por defecto). Luego podrás ajustar todo en el Editor."))

	fileStem, err := c.ReadLine(c.Cyan("1. Nombre del archivo (ej. perfil_bodega): "))
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(fileStem) == "" {
		fileStem = "perfil_personalizado"
	}
	fileStem = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(fileStem), ".yaml"), ".yml")
	outPath := filepath.Join(targetDir, fileStem+".yaml")

	profName, _ := c.ReadLine(c.Cyan("2. Nombre descriptivo del perfil [Estación Personalizada]: "))
	if profName == "" {
		profName = "Estación Personalizada"
	}

	hostname, _ := c.ReadLine(c.Cyan("3. Hostname (fijo, NOT-{SEQ:5}, PC-{SEQ:5}, {MAC4}, {SERIAL}) [PC-{SEQ:5}]: "))
	if hostname == "" {
		hostname = "PC-{SEQ:5}"
	}

	workgroup, _ := c.ReadLine(c.Cyan("4. Grupo de trabajo [WORKGROUP]: "))
	if workgroup == "" {
		workgroup = "WORKGROUP"
	}

	var users []config.UserConfig
	for {
		uname, _ := c.ReadLine(c.Cyan("5. Crear usuario local (nombre de usuario o ENTER para terminar): "))
		if strings.TrimSpace(uname) == "" {
			break
		}
		pw, _ := c.ReadLine(c.Cyan(fmt.Sprintf("   Contraseña para %s (o @prompt para pedir al ejecutar): ", uname)))
		roleAns, _ := c.ReadLine(c.Cyan("   ¿Administrador local? [s/N]: "))
		groups := []string{"Users"}
		if strings.EqualFold(roleAns, "s") || strings.EqualFold(roleAns, "si") || strings.EqualFold(roleAns, "y") {
			groups = []string{"Administrators"}
		}
		users = append(users, config.UserConfig{
			Username:             strings.TrimSpace(uname),
			FullName:             strings.TrimSpace(uname),
			Password:             pw,
			Groups:               groups,
			PasswordNeverExpires: config.BoolPtr(true),
		})
		more, _ := c.ReadLine(c.Cyan("   ¿Agregar otro usuario local? [s/N]: "))
		if !strings.EqualFold(more, "s") && !strings.EqualFold(more, "si") && !strings.EqualFold(more, "y") {
			break
		}
	}

	unlinkAns, _ := c.ReadLine(c.Cyan("6. ¿Desvincular OneDrive y restaurar carpetas locales? [S/n]: "))
	var cloudCfg *config.CloudUnlinkConfig
	if !strings.EqualFold(unlinkAns, "n") && !strings.EqualFold(unlinkAns, "no") {
		cloudCfg = &config.CloudUnlinkConfig{
			DisableOneDrive:         true,
			RestoreLocalFolders:     true,
			RemoveOneDriveShortcuts: true,
			ApplyToDefaultUser:      config.BoolPtr(true),
		}
	}

	bloatAns, _ := c.ReadLine(c.Cyan("7. ¿Limpiar bloatware común de Windows (Xbox, Bing, Clipchamp, TikTok)? [S/n]: "))
	var bloatCfg *config.BloatwareConfig
	if !strings.EqualFold(bloatAns, "n") && !strings.EqualFold(bloatAns, "no") {
		bloatCfg = &config.BloatwareConfig{
			RemoveForAllUsers: config.BoolPtr(true),
			RemoveApps: []string{
				"Microsoft.BingNews",
				"Microsoft.BingWeather",
				"Microsoft.GamingApp",
				"Microsoft.Xbox*",
				"Clipchamp.Clipchamp",
				"Microsoft.MicrosoftSolitaireCollection",
				"Microsoft.YourPhone",
				"SpotifyAB.SpotifyMusic",
				"BytedancePte.Ltd.TikTok",
				"king.com.*",
			},
		}
	}

	tweakAns, _ := c.ReadLine(c.Cyan("8. ¿Aplicar ajustes básicos (ver extensiones, Este equipo en escritorio, bloquear apps promo)? [S/n]: "))
	var tweaksCfg *config.TweaksConfig
	if !strings.EqualFold(tweakAns, "n") && !strings.EqualFold(tweakAns, "no") {
		tweaksCfg = &config.TweaksConfig{
			ShowFileExtensions:      true,
			ShowDesktopThisPC:       true,
			DisableConsumerFeatures: true,
			ApplyToDefaultUser:      config.BoolPtr(true),
		}
	}

	netMode, _ := c.ReadLine(c.Cyan("9. Red IPv4 -> [1] DHCP automático  [2] IP estática  [Enter] Omitir: "))
	var netCfg *config.NetworkConfig
	switch netMode {
	case "1":
		netCfg = &config.NetworkConfig{
			Interfaces: []config.InterfaceConfig{{Adapter: "auto", Mode: "dhcp"}},
		}
	case "2":
		ip, _ := c.ReadLine(c.Cyan("   IPv4 (ej. 192.168.10.50): "))
		mask, _ := c.ReadLine(c.Cyan("   Máscara [255.255.255.0]: "))
		if mask == "" {
			mask = "255.255.255.0"
		}
		gw, _ := c.ReadLine(c.Cyan("   Puerta de enlace (ej. 192.168.10.1): "))
		dnsRaw, _ := c.ReadLine(c.Cyan("   DNS separados por coma (ej. 192.168.10.10,1.1.1.1): "))
		var dnsList []string
		for _, item := range strings.Split(dnsRaw, ",") {
			if t := strings.TrimSpace(item); t != "" {
				dnsList = append(dnsList, t)
			}
		}
		netCfg = &config.NetworkConfig{
			Interfaces: []config.InterfaceConfig{{
				Adapter:    "auto",
				Mode:       "static",
				IPAddress:  strings.TrimSpace(ip),
				SubnetMask: strings.TrimSpace(mask),
				Gateway:    strings.TrimSpace(gw),
				DNSServers: dnsList,
			}},
		}
	}

	driveLetter, _ := c.ReadLine(c.Cyan("10. Mapear unidad de red (letra ej. Z o ENTER para omitir): "))
	var drives []config.NetworkDriveConfig
	if strings.TrimSpace(driveLetter) != "" {
		unc, _ := c.ReadLine(c.Cyan("    Ruta UNC (ej. \\\\192.168.10.10\\Compartido): "))
		drives = append(drives, config.NetworkDriveConfig{
			Letter:             strings.TrimSpace(driveLetter),
			UNCPath:            strings.TrimSpace(unc),
			Persistent:         config.BoolPtr(true),
			RegisterForNewUser: true,
		})
	}

	prnName, _ := c.ReadLine(c.Cyan("11. Impresora TCP/IP (nombre o ENTER para omitir): "))
	var printers []config.PrinterConfig
	if strings.TrimSpace(prnName) != "" {
		prnIP, _ := c.ReadLine(c.Cyan("    IP de impresora (ej. 192.168.10.200): "))
		prnDriver, _ := c.ReadLine(c.Cyan("    Nombre exacto del driver [Microsoft IPP Class Driver]: "))
		if prnDriver == "" {
			prnDriver = "Microsoft IPP Class Driver"
		}
		prnInf, _ := c.ReadLine(c.Cyan("    Ruta INF relativa en USB (opcional, ENTER si es driver del sistema): "))
		printers = append(printers, config.PrinterConfig{
			Name:       strings.TrimSpace(prnName),
			IPAddress:  strings.TrimSpace(prnIP),
			PortNumber: 9100,
			DriverName: strings.TrimSpace(prnDriver),
			InfPath:    strings.TrimSpace(prnInf),
			SetDefault: true,
		})
	}

	prof := &config.Profile{
		Version: "1.0",
		Metadata: config.ProfileMeta{
			Name:        profName,
			Description: "Perfil configurado desde ProfileCreate en CMD",
		},
		System: &config.SystemConfig{
			Hostname:  hostname,
			Workgroup: workgroup,
		},
		CloudUnlink:   cloudCfg,
		Bloatware:     bloatCfg,
		Tweaks:        tweaksCfg,
		Users:         users,
		Network:       netCfg,
		NetworkDrives: drives,
		Printers:      printers,
	}

	fmt.Fprintf(c.Out, "\n%s Borrador listo. Abriendo Editor modular para revisar permisos y guardar en USB...\n", c.Matrix("[+]"))
	saved, ok := RunProfileEditor(c, prof, outPath)
	if !ok {
		return nil, nil
	}
	return saved, nil
}
