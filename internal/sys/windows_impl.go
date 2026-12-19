//go:build windows

package sys

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	netapi32             = windows.NewLazySystemDLL("netapi32.dll")
	procNetGetJoinInfo   = netapi32.NewProc("NetGetJoinInformation")
	procNetApiBufferFree = netapi32.NewProc("NetApiBufferFree")
)

// WindowsSystem implements System using native Windows APIs, registry, and PowerShell/Win32 commands.
type WindowsSystem struct{}

// NewWindowsSystem returns the production Windows System implementation.
func NewWindowsSystem() *WindowsSystem {
	return &WindowsSystem{}
}

func (w *WindowsSystem) RunCommand(ctx context.Context, name string, args ...string) (ExecResult, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	res := ExecResult{
		Stdout: strings.TrimSpace(stdout.String()),
		Stderr: strings.TrimSpace(stderr.String()),
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
		return res, fmt.Errorf("comando %q falló (exit=%d): %w (%s)", name, res.ExitCode, err, firstNonEmpty(res.Stderr, res.Stdout))
	}
	return res, nil
}

func (w *WindowsSystem) RunPowerShell(ctx context.Context, script string) (ExecResult, error) {
	fullScript := strings.Join([]string{
		"$ErrorActionPreference = 'Stop'",
		"$ProgressPreference = 'SilentlyContinue'",
		"[Console]::OutputEncoding = [System.Text.Encoding]::UTF8",
		"$OutputEncoding = [System.Text.Encoding]::UTF8",
		script,
	}, "\n")

	encoded := encodeUTF16LEBase64(fullScript)
	return w.RunCommand(ctx, "powershell.exe",
		"-NoLogo",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encoded,
	)
}

func encodeUTF16LEBase64(s string) string {
	u16 := utf16.Encode([]rune(s))
	buf := make([]byte, len(u16)*2)
	for i, v := range u16 {
		buf[i*2] = byte(v)
		buf[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func mapRootKey(root RootKey) (registry.Key, error) {
	switch root {
	case HKLM:
		return registry.LOCAL_MACHINE, nil
	case HKCU:
		return registry.CURRENT_USER, nil
	case HKU:
		return registry.USERS, nil
	case HKCR:
		return registry.CLASSES_ROOT, nil
	default:
		return 0, fmt.Errorf("hive de registro desconocido: %s", root)
	}
}

func (w *WindowsSystem) RegGetString(root RootKey, path, name string) (string, bool, error) {
	rk, err := mapRootKey(root)
	if err != nil {
		return "", false, err
	}
	k, err := registry.OpenKey(rk, path, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	defer k.Close()

	val, _, err := k.GetStringValue(name)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	return val, true, nil
}

func (w *WindowsSystem) RegGetDword(root RootKey, path, name string) (uint32, bool, error) {
	rk, err := mapRootKey(root)
	if err != nil {
		return 0, false, err
	}
	k, err := registry.OpenKey(rk, path, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, err
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue(name)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return uint32(val), true, nil
}

func (w *WindowsSystem) RegSetString(root RootKey, path, name, value string, expand bool) error {
	rk, err := mapRootKey(root)
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(rk, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if expand {
		return k.SetExpandStringValue(name, value)
	}
	return k.SetStringValue(name, value)
}

func (w *WindowsSystem) RegSetDword(root RootKey, path, name string, value uint32) error {
	rk, err := mapRootKey(root)
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(rk, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, value)
}

func (w *WindowsSystem) RegDeleteValue(root RootKey, path, name string) error {
	rk, err := mapRootKey(root)
	if err != nil {
		return err
	}
	k, err := registry.OpenKey(rk, path, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer k.Close()
	err = k.DeleteValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

func (w *WindowsSystem) FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (w *WindowsSystem) DirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (w *WindowsSystem) MkdirAll(path string) error {
	return os.MkdirAll(path, 0o755)
}

func (w *WindowsSystem) ExpandEnvVars(s string) string {
	return ExpandPercentEnv(s, os.Getenv)
}

func (w *WindowsSystem) GetHostname() (string, error) {
	return os.Hostname()
}

func (w *WindowsSystem) GetWorkgroup() (string, error) {
	var namePtr *uint16
	var status uint32
	r1, _, callErr := procNetGetJoinInfo.Call(0, uintptr(unsafe.Pointer(&namePtr)), uintptr(unsafe.Pointer(&status)))
	if r1 != 0 {
		return "", fmt.Errorf("NetGetJoinInformation error %d: %w", r1, callErr)
	}
	if namePtr != nil {
		defer procNetApiBufferFree.Call(uintptr(unsafe.Pointer(namePtr)))
		return windows.UTF16PtrToString(namePtr), nil
	}
	return "WORKGROUP", nil
}

func (w *WindowsSystem) GetBIOSSerial() string {
	if s, ok, err := w.RegGetString(HKLM, `HARDWARE\DESCRIPTION\System\BIOS`, "SystemSerialNumber"); err == nil && ok {
		cleaned := sanitizeToken(s)
		if cleaned != "" && !strings.EqualFold(cleaned, "Defaultstring") && !strings.EqualFold(cleaned, "ToBeFilledByOEM") {
			return cleaned
		}
	}
	res, err := w.RunPowerShell(context.Background(), "(Get-CimInstance -ClassName Win32_BIOS).SerialNumber")
	if err == nil {
		cleaned := sanitizeToken(res.Stdout)
		if cleaned != "" && !strings.EqualFold(cleaned, "Defaultstring") && !strings.EqualFold(cleaned, "ToBeFilledByOEM") {
			return cleaned
		}
	}
	return sanitizeToken(w.GetPrimaryMAC())
}

func (w *WindowsSystem) GetPrimaryMAC() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "0000"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if len(iface.HardwareAddr) == 6 {
			return strings.ToUpper(strings.ReplaceAll(iface.HardwareAddr.String(), ":", ""))
		}
	}
	return "0000"
}

func (w *WindowsSystem) GetOSInfo() string {
	const cvPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	product, _, _ := w.RegGetString(HKLM, cvPath, "ProductName")
	displayVer, _, _ := w.RegGetString(HKLM, cvPath, "DisplayVersion")
	buildStr, _, _ := w.RegGetString(HKLM, cvPath, "CurrentBuildNumber")
	if buildNum, err := strconv.Atoi(buildStr); err == nil && buildNum >= 22000 {
		product = strings.Replace(product, "Windows 10", "Windows 11", 1)
	}
	if product == "" {
		product = "Windows"
	}
	if displayVer != "" {
		return fmt.Sprintf("%s %s (Build %s)", product, displayVer, buildStr)
	}
	if buildStr != "" {
		return fmt.Sprintf("%s (Build %s)", product, buildStr)
	}
	return product
}

func (w *WindowsSystem) IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func (w *WindowsSystem) ResolveGroupName(nameOrAlias string) (string, error) {
	if sidStr, ok := WellKnownSIDAlias(nameOrAlias); ok {
		sid, err := windows.StringToSid(sidStr)
		if err != nil {
			return "", fmt.Errorf("SID inválido %s: %w", sidStr, err)
		}
		account, _, _, err := sid.LookupAccount("")
		if err != nil {
			return "", fmt.Errorf("resolviendo SID %s: %w", sidStr, err)
		}
		return account, nil
	}
	return strings.TrimSpace(nameOrAlias), nil
}

// RelaunchElevated starts a new copy of the current executable with UAC elevation ("runas").
func RelaunchElevated(args []string) error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("obteniendo ruta del ejecutable: %w", err)
	}
	verbPtr, _ := windows.UTF16PtrFromString("runas")
	exePtr, _ := windows.UTF16PtrFromString(exePath)
	argLine := joinWindowsArgs(args)
	var argPtr *uint16
	if argLine != "" {
		argPtr, _ = windows.UTF16PtrFromString(argLine)
	}
	cwdPtr, _ := windows.UTF16PtrFromString(filepath.Dir(exePath))
	return windows.ShellExecute(0, verbPtr, exePtr, argPtr, cwdPtr, windows.SW_SHOWNORMAL)
}

func joinWindowsArgs(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, a := range args {
		if strings.ContainsAny(a, " \t\"") || a == "" {
			escaped := strings.ReplaceAll(a, `"`, `\"`)
			quoted = append(quoted, `"`+escaped+`"`)
		} else {
			quoted = append(quoted, a)
		}
	}
	return strings.Join(quoted, " ")
}

// EnableVTProcessing enables ANSI escape color codes on Windows 10/11 consoles.
func EnableVTProcessing() bool {
	h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	if err != nil {
		return false
	}
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return false
	}
	if err := windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return false
	}
	return true
}

func sanitizeToken(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(s)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
