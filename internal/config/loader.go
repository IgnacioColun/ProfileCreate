package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/informatica/zeroclic/internal/state"
	"gopkg.in/yaml.v3"
)

var (
	invalidUserChars   = `"/\[]:;|=,+*?<>`
	validHostnameRegex = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,13}[A-Za-z0-9])?$`)
	digitsOnlyRegex    = regexp.MustCompile(`^[0-9]+$`)
	invalidShareChars  = `\/:*?"<>|`
)

// DiscoveredProfile represents a profile file found on disk, along with any parse/validation error.
type DiscoveredProfile struct {
	Path    string
	Profile *Profile
	Err     error
}

// Summary provides quick counts for UI presentation without inspecting every nested field.
type Summary struct {
	Users            int
	BloatwareApps    int
	Interfaces       int
	WiFiProfiles     int
	SharedFolders    int
	NetworkDrives    int
	DriverPaths      int
	Printers         int
	SoftwarePackages int
	PostCommands     int
	HasHostname      bool
	HasCloudFix      bool
	HasTweaks        bool
}

// BoolOrDefault unwraps an optional *bool with a fallback default.
func BoolOrDefault(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

// BoolPtr allocates a bool pointer (useful in tests and defaults).
func BoolPtr(v bool) *bool {
	return &v
}

// ResolvePath resolves a path relative to BaseDir when it is not already absolute or env-prefixed.
func (p *Profile) ResolvePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "%") || strings.HasPrefix(trimmed, `\\`) || filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	if p.BaseDir == "" {
		return filepath.Clean(trimmed)
	}
	return filepath.Clean(filepath.Join(p.BaseDir, trimmed))
}

// Summary returns action counts for UI presentation.
func (p *Profile) Summary() Summary {
	s := Summary{
		Users:         len(p.Users),
		WiFiProfiles:  len(p.WiFiProfiles),
		SharedFolders: len(p.SharedFolders),
		NetworkDrives: len(p.NetworkDrives),
		Printers:      len(p.Printers),
	}
	if p.System != nil && strings.TrimSpace(p.System.Hostname) != "" {
		s.HasHostname = true
	}
	if p.CloudUnlink != nil && (p.CloudUnlink.DisableOneDrive || p.CloudUnlink.UninstallOneDrive || p.CloudUnlink.RestoreLocalFolders) {
		s.HasCloudFix = true
	}
	if p.Bloatware != nil {
		s.BloatwareApps = len(p.Bloatware.RemoveApps)
	}
	if p.Network != nil {
		s.Interfaces = len(p.Network.Interfaces)
	}
	if p.Drivers != nil {
		s.DriverPaths = len(p.Drivers.Paths)
	}
	if p.Tweaks != nil && hasAnyTweak(p.Tweaks) {
		s.HasTweaks = true
	}
	if p.Software != nil {
		s.SoftwarePackages = len(p.Software.WingetPackages) + len(p.Software.LocalInstallers)
	}
	s.PostCommands = len(p.PostCommands)
	return s
}

func hasAnyTweak(t *TweaksConfig) bool {
	if t == nil {
		return false
	}
	return t.ShowFileExtensions || t.ShowHiddenFiles || t.ShowDesktopThisPC ||
		t.ClassicContextMenu || t.DisableConsumerFeatures || t.DisableTelemetry ||
		t.DisableSleepAC || t.DisableFastStartup || t.NumLockOnBoot ||
		t.DarkMode != nil || t.SyncClockNTP || t.EnableRDP || t.AllowFirewallPing
}

// LoadProfile reads, parses (YAML or JSON), normalizes, and validates a profile file.
func LoadProfile(path string) (*Profile, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolviendo ruta %q: %w", path, err)
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("leyendo perfil %q: %w", absPath, err)
	}

	// Strip UTF-8 BOM if present (common when edited on Windows).
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("el archivo de perfil %q está vacío", absPath)
	}

	var p Profile
	ext := strings.ToLower(filepath.Ext(absPath))
	switch ext {
	case ".json":
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("error de sintaxis JSON en %q: %w", filepath.Base(absPath), err)
		}
	case ".yaml", ".yml":
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("error de sintaxis YAML en %q: %w", filepath.Base(absPath), err)
		}
	default:
		return nil, fmt.Errorf("extensión no soportada %q (usa .yaml, .yml o .json)", ext)
	}

	p.SourcePath = absPath
	p.BaseDir = filepath.Dir(absPath)

	normalizeProfile(&p, absPath)
	if err := Validate(&p); err != nil {
		return nil, fmt.Errorf("perfil inválido (%s): %w", filepath.Base(absPath), err)
	}

	return &p, nil
}

func normalizeProfile(p *Profile, absPath string) {
	if strings.TrimSpace(p.Version) == "" {
		p.Version = "1.0"
	}
	if strings.TrimSpace(p.Metadata.Name) == "" {
		base := filepath.Base(absPath)
		p.Metadata.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if p.Network != nil {
		for i := range p.Network.Interfaces {
			iface := &p.Network.Interfaces[i]
			if strings.TrimSpace(iface.Adapter) == "" {
				iface.Adapter = "auto"
			}
			iface.Mode = strings.ToLower(strings.TrimSpace(iface.Mode))
			if iface.Mode == "" {
				if strings.TrimSpace(iface.IPAddress) != "" {
					iface.Mode = "static"
				} else {
					iface.Mode = "dhcp"
				}
			}
			if iface.PrefixLength == 0 && strings.TrimSpace(iface.SubnetMask) != "" {
				if prefix, err := MaskToPrefix(iface.SubnetMask); err == nil {
					iface.PrefixLength = prefix
				}
			}
		}
	}
	for i := range p.NetworkDrives {
		if norm, err := NormalizeDriveLetter(p.NetworkDrives[i].Letter); err == nil {
			p.NetworkDrives[i].Letter = norm
		}
	}
	for i := range p.Printers {
		pr := &p.Printers[i]
		if pr.PortNumber == 0 {
			pr.PortNumber = 9100
		}
		if strings.TrimSpace(pr.PortName) == "" && strings.TrimSpace(pr.IPAddress) != "" {
			pr.PortName = "IP_" + strings.TrimSpace(pr.IPAddress)
		}
		if pr.Shared && strings.TrimSpace(pr.ShareName) == "" {
			pr.ShareName = pr.Name
		}
	}
}

// Validate checks semantic constraints and invariants across all declared sections.
func Validate(p *Profile) error {
	if p == nil {
		return errors.New("perfil nulo")
	}

	var errs []string

	if !hasAnyProvisionAction(p) {
		errs = append(errs, "el perfil no declara ninguna acción de aprovisionamiento (system, users, cloud_unlink, bloatware, tweaks, network, shared_folders, network_drives, drivers, printers, software o post_commands)")
	}

	if p.System != nil {
		if err := validateSystem(p.System); err != nil {
			errs = append(errs, err.Error())
		}
	}

	if err := validateUsers(p.Users); err != nil {
		errs = append(errs, err.Error())
	}

	if p.Network != nil {
		if err := validateNetwork(p.Network); err != nil {
			errs = append(errs, err.Error())
		}
	}

	if err := validateWiFiProfiles(p.WiFiProfiles); err != nil {
		errs = append(errs, err.Error())
	}

	if err := validateSharedFolders(p.SharedFolders); err != nil {
		errs = append(errs, err.Error())
	}

	if err := validateNetworkDrives(p.NetworkDrives); err != nil {
		errs = append(errs, err.Error())
	}

	if p.Drivers != nil {
		for idx, path := range p.Drivers.Paths {
			if strings.TrimSpace(path) == "" {
				errs = append(errs, fmt.Sprintf("drivers.paths[%d]: ruta vacía", idx))
			}
		}
	}

	if err := validatePrinters(p.Printers); err != nil {
		errs = append(errs, err.Error())
	}

	if p.Software != nil {
		for idx, id := range p.Software.WingetPackages {
			if strings.TrimSpace(id) == "" {
				errs = append(errs, fmt.Sprintf("software.winget_packages[%d]: ID vacío", idx))
			}
		}
		for idx, inst := range p.Software.LocalInstallers {
			if strings.TrimSpace(inst.Name) == "" {
				errs = append(errs, fmt.Sprintf("software.local_installers[%d].name es obligatorio", idx))
			}
			if strings.TrimSpace(inst.Path) == "" {
				errs = append(errs, fmt.Sprintf("software.local_installers[%d].path es obligatorio", idx))
			}
		}
	}

	for idx, cmd := range p.PostCommands {
		if strings.TrimSpace(cmd.Name) == "" {
			errs = append(errs, fmt.Sprintf("post_commands[%d].name es obligatorio", idx))
		}
		if strings.TrimSpace(cmd.Run) == "" {
			errs = append(errs, fmt.Sprintf("post_commands[%d].run es obligatorio", idx))
		}
		if sh := strings.ToLower(strings.TrimSpace(cmd.Shell)); sh != "" && sh != "powershell" && sh != "cmd" {
			errs = append(errs, fmt.Sprintf("post_commands[%d].shell %q inválido (usa powershell o cmd)", idx, cmd.Shell))
		}
	}

	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func hasAnyProvisionAction(p *Profile) bool {
	if p.System != nil && (strings.TrimSpace(p.System.Hostname) != "" ||
		strings.TrimSpace(p.System.Workgroup) != "" ||
		strings.TrimSpace(p.System.Timezone) != "" ||
		strings.TrimSpace(p.System.PowerPlan) != "" ||
		p.System.RebootAtEnd) {
		return true
	}
	if p.CloudUnlink != nil && (p.CloudUnlink.DisableOneDrive || p.CloudUnlink.UninstallOneDrive || p.CloudUnlink.RestoreLocalFolders || p.CloudUnlink.RemoveOneDriveShortcuts) {
		return true
	}
	if p.Bloatware != nil && len(p.Bloatware.RemoveApps) > 0 {
		return true
	}
	if len(p.Users) > 0 {
		return true
	}
	if p.Network != nil && len(p.Network.Interfaces) > 0 {
		return true
	}
	if len(p.WiFiProfiles) > 0 {
		return true
	}
	if len(p.SharedFolders) > 0 {
		return true
	}
	if len(p.NetworkDrives) > 0 {
		return true
	}
	if p.Drivers != nil && len(p.Drivers.Paths) > 0 {
		return true
	}
	if len(p.Printers) > 0 {
		return true
	}
	if hasAnyTweak(p.Tweaks) {
		return true
	}
	if p.Software != nil && (len(p.Software.WingetPackages) > 0 || len(p.Software.LocalInstallers) > 0) {
		return true
	}
	if len(p.PostCommands) > 0 {
		return true
	}
	return false
}

func validateSystem(s *SystemConfig) error {
	if h := strings.TrimSpace(s.Hostname); h != "" && !strings.EqualFold(h, "@prompt") {
		if err := ValidateHostnamePattern(h); err != nil {
			return fmt.Errorf("system.hostname: %w", err)
		}
	}
	if pp := strings.TrimSpace(s.PowerPlan); pp != "" {
		switch strings.ToLower(pp) {
		case "balanced", "high_performance", "power_saver":
		default:
			return fmt.Errorf("system.power_plan %q inválido (usa balanced, high_performance o power_saver)", pp)
		}
	}
	return nil
}

// ValidateHostnamePattern checks static hostnames or templates containing {SERIAL}, {MAC4}, or {SEQ[:N]}.
func ValidateHostnamePattern(pattern string) error {
	if _, _, _, err := state.ParseSeqPattern(pattern); err != nil {
		return err
	}
	sample := state.SampleSeqPattern(pattern)
	sample = strings.NewReplacer("{SERIAL}", "ABC123", "{MAC4}", "A1B2").Replace(sample)
	if len(sample) > 15 && !strings.Contains(pattern, "{SERIAL}") {
		return fmt.Errorf("el nombre de equipo %q supera el límite NetBIOS de 15 caracteres", pattern)
	}
	if !validHostnameRegex.MatchString(sample) {
		return fmt.Errorf("nombre de equipo %q inválido (solo letras, números y guiones medios, sin empezar/terminar en guión)", pattern)
	}
	if digitsOnlyRegex.MatchString(sample) {
		return fmt.Errorf("nombre de equipo %q no puede ser puramente numérico", pattern)
	}
	return nil
}

func validateWiFiProfiles(profiles []WiFiProfileConfig) error {
	seen := make(map[string]bool)
	for i, w := range profiles {
		ssid := strings.TrimSpace(w.SSID)
		if ssid == "" {
			return fmt.Errorf("wifi_profiles[%d].ssid es obligatorio", i)
		}
		key := strings.ToLower(ssid)
		if seen[key] {
			return fmt.Errorf("wifi_profiles[%d].ssid %q está duplicado", i, ssid)
		}
		seen[key] = true
		sec := strings.ToUpper(strings.TrimSpace(w.Security))
		if sec == "" {
			sec = "WPA2PSK"
		}
		switch sec {
		case "WPA2PSK", "WPA3SAE":
			if w.Password != "" && !strings.EqualFold(w.Password, "@prompt") && len(w.Password) < 8 {
				return fmt.Errorf("wifi_profiles[%d].password debe tener al menos 8 caracteres para %s", i, sec)
			}
		case "OPEN":
		default:
			return fmt.Errorf("wifi_profiles[%d].security %q inválido (usa WPA2PSK, WPA3SAE u open)", i, w.Security)
		}
	}
	return nil
}

func validateUsers(users []UserConfig) error {
	seen := make(map[string]bool)
	autoLogonCount := 0
	for i, u := range users {
		name := strings.TrimSpace(u.Username)
		if name == "" {
			return fmt.Errorf("users[%d].username es obligatorio", i)
		}
		if len(name) > 20 {
			return fmt.Errorf("users[%d].username %q supera los 20 caracteres permitidos en cuentas locales Windows", i, name)
		}
		if strings.ContainsAny(name, invalidUserChars) || strings.HasSuffix(name, ".") {
			return fmt.Errorf("users[%d].username %q contiene caracteres inválidos para Windows", i, name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("users[%d].username %q está duplicado en el perfil", i, name)
		}
		seen[key] = true

		if u.AutoLogon {
			autoLogonCount++
			if autoLogonCount > 1 {
				return errors.New("solo un usuario puede tener auto_logon: true")
			}
		}

		for j, fp := range u.FolderPermissions {
			if strings.TrimSpace(fp.Path) == "" {
				return fmt.Errorf("users[%d].folder_permissions[%d].path es obligatorio", i, j)
			}
			switch strings.ToLower(strings.TrimSpace(fp.Access)) {
			case "read", "modify", "fullcontrol", "full":
			default:
				return fmt.Errorf("users[%d].folder_permissions[%d].access %q inválido (usa Read, Modify o FullControl)", i, j, fp.Access)
			}
		}
	}
	return nil
}

func validateNetwork(netCfg *NetworkConfig) error {
	for i, iface := range netCfg.Interfaces {
		switch iface.Mode {
		case "dhcp":
			// Optional DNS overrides are valid in DHCP mode too.
		case "static":
			ip := net.ParseIP(strings.TrimSpace(iface.IPAddress))
			if ip == nil || ip.To4() == nil {
				return fmt.Errorf("network.interfaces[%d].ip_address %q no es una IPv4 válida", i, iface.IPAddress)
			}
			if iface.SubnetMask != "" {
				if _, err := MaskToPrefix(iface.SubnetMask); err != nil {
					return fmt.Errorf("network.interfaces[%d].subnet_mask: %w", i, err)
				}
			}
			if iface.PrefixLength < 1 || iface.PrefixLength > 32 {
				return fmt.Errorf("network.interfaces[%d]: especifica prefix_length (1..32) o subnet_mask válida", i)
			}
			if gw := strings.TrimSpace(iface.Gateway); gw != "" {
				gwIP := net.ParseIP(gw)
				if gwIP == nil || gwIP.To4() == nil {
					return fmt.Errorf("network.interfaces[%d].gateway %q no es una IPv4 válida", i, gw)
				}
			}
		default:
			return fmt.Errorf("network.interfaces[%d].mode %q inválido (usa static o dhcp)", i, iface.Mode)
		}

		for j, dns := range iface.DNSServers {
			dnsIP := net.ParseIP(strings.TrimSpace(dns))
			if dnsIP == nil || dnsIP.To4() == nil {
				return fmt.Errorf("network.interfaces[%d].dns_servers[%d] %q no es una IPv4 válida", i, j, dns)
			}
		}
	}
	return nil
}

func validateSharedFolders(shares []SharedFolderConfig) error {
	seen := make(map[string]bool)
	for i, sh := range shares {
		name := strings.TrimSpace(sh.Name)
		if name == "" {
			return fmt.Errorf("shared_folders[%d].name es obligatorio", i)
		}
		if strings.ContainsAny(name, invalidShareChars) {
			return fmt.Errorf("shared_folders[%d].name %q contiene caracteres inválidos", i, name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("shared_folders[%d].name %q está duplicado", i, name)
		}
		seen[key] = true

		if strings.TrimSpace(sh.Path) == "" {
			return fmt.Errorf("shared_folders[%d].path es obligatorio", i)
		}
		for j, perm := range sh.Permissions {
			if strings.TrimSpace(perm.Account) == "" {
				return fmt.Errorf("shared_folders[%d].permissions[%d].account es obligatorio", i, j)
			}
			switch strings.ToLower(strings.TrimSpace(perm.Access)) {
			case "read", "change", "full", "fullcontrol":
			default:
				return fmt.Errorf("shared_folders[%d].permissions[%d].access %q inválido (usa Read, Change o Full)", i, j, perm.Access)
			}
		}
	}
	return nil
}

func validateNetworkDrives(drives []NetworkDriveConfig) error {
	seen := make(map[string]bool)
	for i, d := range drives {
		norm, err := NormalizeDriveLetter(d.Letter)
		if err != nil {
			return fmt.Errorf("network_drives[%d].letter: %w", i, err)
		}
		if seen[norm] {
			return fmt.Errorf("network_drives[%d].letter %q está duplicada", i, norm)
		}
		seen[norm] = true

		unc := strings.TrimSpace(d.UNCPath)
		if !strings.HasPrefix(unc, `\\`) || len(strings.Split(strings.TrimPrefix(unc, `\\`), `\`)) < 2 {
			return fmt.Errorf("network_drives[%d].unc_path %q debe tener formato \\\\servidor\\recurso", i, d.UNCPath)
		}
	}
	return nil
}

func validatePrinters(printers []PrinterConfig) error {
	seen := make(map[string]bool)
	defaultCount := 0
	for i, pr := range printers {
		name := strings.TrimSpace(pr.Name)
		if name == "" {
			return fmt.Errorf("printers[%d].name es obligatorio", i)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("printers[%d].name %q está duplicado", i, name)
		}
		seen[key] = true

		if strings.TrimSpace(pr.IPAddress) == "" {
			return fmt.Errorf("printers[%d].ip_address es obligatorio", i)
		}
		if pr.PortNumber < 1 || pr.PortNumber > 65535 {
			return fmt.Errorf("printers[%d].port_number %d fuera de rango (1..65535)", i, pr.PortNumber)
		}
		if strings.TrimSpace(pr.DriverName) == "" {
			return fmt.Errorf("printers[%d].driver_name es obligatorio", i)
		}
		if pr.SetDefault {
			defaultCount++
			if defaultCount > 1 {
				return errors.New("solo una impresora puede tener set_default: true")
			}
		}
	}
	return nil
}

// NormalizeDriveLetter standardizes "z", "Z", or "Z:" into "Z:".
func NormalizeDriveLetter(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.TrimSuffix(s, `\`)
	s = strings.TrimSuffix(s, ":")
	if len(s) != 1 || s[0] < 'A' || s[0] > 'Z' {
		return "", fmt.Errorf("letra de unidad %q inválida (usa A-Z)", raw)
	}
	return s + ":", nil
}

// MaskToPrefix converts an IPv4 dotted netmask like 255.255.255.0 to CIDR prefix length (24).
func MaskToPrefix(maskStr string) (int, error) {
	ip := net.ParseIP(strings.TrimSpace(maskStr))
	if ip == nil {
		return 0, fmt.Errorf("máscara %q inválida", maskStr)
	}
	v4 := ip.To4()
	if v4 == nil {
		return 0, fmt.Errorf("máscara %q no es IPv4", maskStr)
	}
	m := net.IPv4Mask(v4[0], v4[1], v4[2], v4[3])
	ones, bits := m.Size()
	if bits != 32 || ones == 0 && v4[0] != 0 {
		return 0, fmt.Errorf("máscara %q no es contigua", maskStr)
	}
	// Verify mask is strictly contiguous (m.Size returns 0,0 when non-contiguous unless 0.0.0.0)
	if ones == 0 && !(v4[0] == 0 && v4[1] == 0 && v4[2] == 0 && v4[3] == 0) {
		return 0, fmt.Errorf("máscara %q no es contigua", maskStr)
	}
	return ones, nil
}

// DiscoverProfiles scans the supplied directories (and optional "profiles" subfolder) for YAML/JSON profiles.
func DiscoverProfiles(dirs ...string) []DiscoveredProfile {
	seenDirs := make(map[string]bool)
	var candidateDirs []string

	for _, d := range dirs {
		if strings.TrimSpace(d) == "" {
			continue
		}
		abs, err := filepath.Abs(d)
		if err != nil {
			continue
		}
		addDir := func(target string) {
			key := strings.ToLower(filepath.Clean(target))
			if !seenDirs[key] {
				if info, err := os.Stat(target); err == nil && info.IsDir() {
					seenDirs[key] = true
					candidateDirs = append(candidateDirs, target)
				}
			}
		}
		addDir(abs)
		addDir(filepath.Join(abs, "profiles"))
		addDir(filepath.Join(abs, "perfiles"))
	}

	seenFiles := make(map[string]bool)
	var files []string
	for _, dir := range candidateDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			ext := strings.ToLower(filepath.Ext(name))
			if ext != ".yaml" && ext != ".yml" && ext != ".json" {
				continue
			}
			full := filepath.Join(dir, name)
			key := strings.ToLower(filepath.Clean(full))
			if !seenFiles[key] {
				seenFiles[key] = true
				files = append(files, full)
			}
		}
	}

	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(filepath.Base(files[i])) < strings.ToLower(filepath.Base(files[j]))
	})

	results := make([]DiscoveredProfile, 0, len(files))
	for _, f := range files {
		p, err := LoadProfile(f)
		results = append(results, DiscoveredProfile{
			Path:    f,
			Profile: p,
			Err:     err,
		})
	}
	return results
}
