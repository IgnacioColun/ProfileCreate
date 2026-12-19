package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadProfileYAMLAndBOM(t *testing.T) {
	dir := t.TempDir()
	yamlContent := "\xEF\xBB\xBF" + `
version: "1.0"
profile:
  name: "Oficina Test"
system:
  hostname: "PC-TEST-01"
users:
  - username: "Oficina"
    password: "Secret123!"
    groups: ["Users"]
network:
  interfaces:
    - adapter: "Ethernet"
      mode: "static"
      ip_address: "192.168.1.50"
      subnet_mask: "255.255.255.0"
network_drives:
  - letter: "z"
    unc_path: "\\\\srv\\datos"
printers:
  - name: "HP1"
    ip_address: "192.168.1.200"
    driver_name: "HP Universal"
    inf_path: ".\\drivers\\hp.inf"
`
	pPath := filepath.Join(dir, "oficina.yaml")
	if err := os.WriteFile(pPath, []byte(yamlContent), 0o600); err != nil {
		t.Fatal(err)
	}

	p, err := LoadProfile(pPath)
	if err != nil {
		t.Fatalf("LoadProfile failed: %v", err)
	}
	if p.Metadata.Name != "Oficina Test" {
		t.Fatalf("unexpected profile name: %q", p.Metadata.Name)
	}
	if p.Network.Interfaces[0].PrefixLength != 24 {
		t.Fatalf("expected prefix 24 from mask 255.255.255.0, got %d", p.Network.Interfaces[0].PrefixLength)
	}
	if p.NetworkDrives[0].Letter != "Z:" {
		t.Fatalf("expected normalized Z:, got %q", p.NetworkDrives[0].Letter)
	}
	if p.Printers[0].PortName != "IP_192.168.1.200" || p.Printers[0].PortNumber != 9100 {
		t.Fatalf("unexpected printer defaults: %+v", p.Printers[0])
	}
	expectedInf := filepath.Join(dir, "drivers", "hp.inf")
	if p.ResolvePath(p.Printers[0].InfPath) != expectedInf {
		t.Fatalf("ResolvePath mismatch: got %q, want %q", p.ResolvePath(p.Printers[0].InfPath), expectedInf)
	}
}

func TestLoadProfileJSONAndValidationErrors(t *testing.T) {
	dir := t.TempDir()
	badJSON := `{
  "profile": { "name": "Bad" },
  "network": {
    "interfaces": [
      { "adapter": "auto", "mode": "static", "ip_address": "999.1.1.1", "subnet_mask": "255.0.255.0" }
    ]
  },
  "users": [
    { "username": "dup" },
    { "username": "DUP" }
  ]
}`
	pPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(pPath, []byte(badJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := LoadProfile(pPath)
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "duplicado") || !strings.Contains(msg, "IPv4 válida") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestDiscoverProfilesIncludesSubfolderAndReportsInvalid(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "profiles")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	good := "profile:\n  name: Valid\nbloatware:\n  remove_apps: [\"Microsoft.Xbox*\"]\n"
	bad := "unknown_field: 123\n"
	if err := os.WriteFile(filepath.Join(root, "a.yaml"), []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.yaml"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}

	found := DiscoverProfiles(root)
	if len(found) != 2 {
		t.Fatalf("expected 2 discovered profiles, got %d", len(found))
	}
	if found[0].Err != nil || found[0].Profile.Metadata.Name != "Valid" {
		t.Fatalf("expected valid first profile, got %+v", found[0])
	}
	if found[1].Err == nil {
		t.Fatalf("expected validation error on second profile")
	}
}

func TestMaskToPrefixRejectsNonContiguous(t *testing.T) {
	cases := []struct {
		mask string
		want int
		ok   bool
	}{
		{"255.255.255.0", 24, true},
		{"255.255.0.0", 16, true},
		{"255.255.255.128", 25, true},
		{"255.0.255.0", 0, false},
		{"not-an-ip", 0, false},
	}
	for _, tc := range cases {
		got, err := MaskToPrefix(tc.mask)
		if tc.ok && (err != nil || got != tc.want) {
			t.Fatalf("MaskToPrefix(%q) = (%d, %v), want (%d, nil)", tc.mask, got, err, tc.want)
		}
		if !tc.ok && err == nil {
			t.Fatalf("MaskToPrefix(%q) expected error", tc.mask)
		}
	}
}
