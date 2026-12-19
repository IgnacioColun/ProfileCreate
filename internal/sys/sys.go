package sys

import (
	"context"
	"strings"
)

// RootKey identifies a Windows Registry hive.
type RootKey string

const (
	HKLM RootKey = "HKLM"
	HKCU RootKey = "HKCU"
	HKU  RootKey = "HKU"
	HKCR RootKey = "HKCR"
)

// ExecResult holds the captured output and exit status of an executed process.
type ExecResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// System abstracts Windows OS operations (commands, PowerShell, registry, filesystem, identity)
// so provisioning modules are deterministic, testable, and safe under dry-run.
type System interface {
	RunCommand(ctx context.Context, name string, args ...string) (ExecResult, error)
	RunPowerShell(ctx context.Context, script string) (ExecResult, error)

	RegGetString(root RootKey, path, name string) (string, bool, error)
	RegGetDword(root RootKey, path, name string) (uint32, bool, error)
	RegSetString(root RootKey, path, name, value string, expand bool) error
	RegSetDword(root RootKey, path, name string, value uint32) error
	RegDeleteValue(root RootKey, path, name string) error

	FileExists(path string) bool
	DirExists(path string) bool
	MkdirAll(path string) error
	ExpandEnvVars(s string) string

	GetHostname() (string, error)
	GetWorkgroup() (string, error)
	GetBIOSSerial() string
	GetPrimaryMAC() string
	GetOSInfo() string
	IsElevated() bool

	// ResolveGroupName translates common English/Spanish aliases (admin, Administrators,
	// Administradores, Users, Usuarios, Everyone, Todos, RDP) into the localized OS account name via SID.
	ResolveGroupName(nameOrAlias string) (string, error)
}

// WellKnownSIDAlias maps normalized English/Spanish aliases to Windows well-known SIDs.
func WellKnownSIDAlias(alias string) (string, bool) {
	norm := strings.ToLower(strings.TrimSpace(alias))
	switch norm {
	case "admin", "admins", "administrator", "administrators", "administrador", "administradores":
		return "S-1-5-32-544", true
	case "user", "users", "usuario", "usuarios":
		return "S-1-5-32-545", true
	case "guest", "guests", "invitado", "invitados":
		return "S-1-5-32-546", true
	case "power users", "usuarios avanzados":
		return "S-1-5-32-547", true
	case "rdp", "remote desktop users", "usuarios de escritorio remoto":
		return "S-1-5-32-555", true
	case "everyone", "todos":
		return "S-1-1-0", true
	case "authenticated users", "usuarios autentificados", "usuarios autenticados":
		return "S-1-5-11", true
	default:
		return "", false
	}
}
