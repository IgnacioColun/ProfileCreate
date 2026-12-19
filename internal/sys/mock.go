package sys

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// CommandCall records an invocation made against MockSystem.
type CommandCall struct {
	Kind   string // "cmd" or "powershell"
	Name   string
	Args   []string
	Script string
}

// MockSystem implements System in-memory for unit testing provisioning modules.
type MockSystem struct {
	mu           sync.Mutex
	Hostname     string
	Workgroup    string
	BIOSSerial   string
	PrimaryMAC   string
	OSInfo       string
	Elevated     bool
	Strings      map[string]string
	Dwords       map[string]uint32
	Files        map[string]bool
	Dirs         map[string]bool
	Env          map[string]string
	GroupAliases map[string]string
	Calls        []CommandCall

	OnCommand    func(name string, args ...string) (ExecResult, error)
	OnPowerShell func(script string) (ExecResult, error)
}

// NewMockSystem creates a ready-to-use MockSystem with sensible defaults.
func NewMockSystem() *MockSystem {
	return &MockSystem{
		Hostname:   "WIN-NEWPC",
		Workgroup:  "WORKGROUP",
		BIOSSerial: "SN123456",
		PrimaryMAC: "AA11BB22CC33",
		OSInfo:     "Windows 10 Pro (Build 19045)",
		Elevated:   true,
		Strings:    make(map[string]string),
		Dwords:     make(map[string]uint32),
		Files:      make(map[string]bool),
		Dirs:       make(map[string]bool),
		Env: map[string]string{
			"USERPROFILE":  `C:\Users\Setup`,
			"SystemRoot":   `C:\Windows`,
			"ProgramFiles": `C:\Program Files`,
		},
		GroupAliases: map[string]string{
			"S-1-5-32-544": "Administradores",
			"S-1-5-32-545": "Usuarios",
			"S-1-5-32-555": "Usuarios de escritorio remoto",
			"S-1-1-0":      "Todos",
		},
	}
}

func regKey(root RootKey, path, name string) string {
	return strings.ToUpper(string(root)) + `\` + strings.ToLower(path) + `|` + strings.ToLower(name)
}

func (m *MockSystem) RunCommand(_ context.Context, name string, args ...string) (ExecResult, error) {
	m.mu.Lock()
	m.Calls = append(m.Calls, CommandCall{Kind: "cmd", Name: name, Args: append([]string(nil), args...)})
	fn := m.OnCommand
	m.mu.Unlock()
	if fn != nil {
		return fn(name, args...)
	}
	return ExecResult{ExitCode: 0}, nil
}

func (m *MockSystem) RunPowerShell(_ context.Context, script string) (ExecResult, error) {
	m.mu.Lock()
	m.Calls = append(m.Calls, CommandCall{Kind: "powershell", Script: script})
	fn := m.OnPowerShell
	m.mu.Unlock()
	if fn != nil {
		return fn(script)
	}
	return ExecResult{ExitCode: 0}, nil
}

func (m *MockSystem) RegGetString(root RootKey, path, name string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.Strings[regKey(root, path, name)]
	return v, ok, nil
}

func (m *MockSystem) RegGetDword(root RootKey, path, name string) (uint32, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.Dwords[regKey(root, path, name)]
	return v, ok, nil
}

func (m *MockSystem) RegSetString(root RootKey, path, name, value string, _ bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Strings[regKey(root, path, name)] = value
	return nil
}

func (m *MockSystem) RegSetDword(root RootKey, path, name string, value uint32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Dwords[regKey(root, path, name)] = value
	return nil
}

func (m *MockSystem) RegDeleteValue(root RootKey, path, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := regKey(root, path, name)
	delete(m.Strings, k)
	delete(m.Dwords, k)
	return nil
}

func (m *MockSystem) FileExists(path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Files[strings.ToLower(path)]
}

func (m *MockSystem) DirExists(path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Dirs[strings.ToLower(path)]
}

func (m *MockSystem) MkdirAll(path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Dirs[strings.ToLower(path)] = true
	return nil
}

func (m *MockSystem) ExpandEnvVars(s string) string {
	return ExpandPercentEnv(s, func(k string) string {
		m.mu.Lock()
		defer m.mu.Unlock()
		for ek, ev := range m.Env {
			if strings.EqualFold(ek, k) {
				return ev
			}
		}
		return ""
	})
}

// ExpandPercentEnv expands Windows-style %VAR% placeholders using the provided lookup function.
func ExpandPercentEnv(s string, lookup func(string) string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '%' {
			end := strings.IndexByte(s[i+1:], '%')
			if end > 0 {
				key := s[i+1 : i+1+end]
				if val := lookup(key); val != "" {
					b.WriteString(val)
				} else {
					b.WriteString(s[i : i+end+2])
				}
				i += end + 2
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func (m *MockSystem) GetHostname() (string, error) { return m.Hostname, nil }
func (m *MockSystem) GetWorkgroup() (string, error) { return m.Workgroup, nil }
func (m *MockSystem) GetBIOSSerial() string         { return m.BIOSSerial }
func (m *MockSystem) GetPrimaryMAC() string         { return m.PrimaryMAC }
func (m *MockSystem) GetOSInfo() string             { return m.OSInfo }
func (m *MockSystem) IsElevated() bool              { return m.Elevated }

func (m *MockSystem) ResolveGroupName(nameOrAlias string) (string, error) {
	if sid, ok := WellKnownSIDAlias(nameOrAlias); ok {
		if resolved, ok := m.GroupAliases[sid]; ok {
			return resolved, nil
		}
		return fmt.Sprintf("*%s", sid), nil
	}
	return strings.TrimSpace(nameOrAlias), nil
}
