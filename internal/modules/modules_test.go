package modules

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
	"github.com/informatica/zeroclic/internal/state"
	"github.com/informatica/zeroclic/internal/sys"
)

func TestBuildStepsDeterministicOrder(t *testing.T) {
	p := &config.Profile{
		System:      &config.SystemConfig{Hostname: "PC-01", Workgroup: "WG"},
		CloudUnlink: &config.CloudUnlinkConfig{DisableOneDrive: true},
		Bloatware:   &config.BloatwareConfig{RemoveApps: []string{"Microsoft.Xbox*"}},
		Users:       []config.UserConfig{{Username: "Oficina"}},
		Network: &config.NetworkConfig{
			Interfaces: []config.InterfaceConfig{{Adapter: "auto", Mode: "dhcp"}},
		},
		SharedFolders: []config.SharedFolderConfig{{Name: "Escaner", Path: `C:\Escaner`}},
		NetworkDrives: []config.NetworkDriveConfig{{Letter: "Z:", UNCPath: `\\srv\share`}},
		Drivers:       &config.DriversConfig{Paths: []string{`.\drivers`}},
		Printers:      []config.PrinterConfig{{Name: "HP", IPAddress: "192.168.1.50", PortNumber: 9100, PortName: "IP_192.168.1.50", DriverName: "HP"}},
	}

	steps := BuildSteps(p)
	wantOrder := []string{
		"system.hostname",
		"system.workgroup",
		"cloud.unlink",
		"bloatware.remove",
		"users.oficina",
		"network.interface.0",
		"shares.escaner",
		"network_drives.z",
		"drivers.install",
		"printers.0",
	}
	if len(steps) != len(wantOrder) {
		t.Fatalf("got %d steps, want %d", len(steps), len(wantOrder))
	}
	for i, id := range wantOrder {
		if steps[i].ID() != id {
			t.Fatalf("step[%d] = %s, want %s", i, steps[i].ID(), id)
		}
	}
}

func TestHostnameTemplatesAndPendingIdempotency(t *testing.T) {
	m := sys.NewMockSystem()
	m.Hostname = "WIN-OLD"
	m.BIOSSerial = "SN987654321"
	m.PrimaryMAC = "AABBCCDDEEFF"

	env := &engine.Env{
		Profile: &config.Profile{},
		Sys:     m,
		Logger:  engine.NewMemoryLogger(nil),
	}

	st := &HostnameStep{Pattern: "PC-{MAC4}"}
	plan, err := st.Plan(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Action != engine.ActionUpdate || !strings.Contains(plan.Summary, "PC-EEFF") || !plan.NeedsReboot {
		t.Fatalf("unexpected plan: %+v", plan)
	}

	// Simulate pending computer name already written before reboot
	_ = m.RegSetString(sys.HKLM, `SYSTEM\CurrentControlSet\Control\ComputerName\ComputerName`, "ComputerName", "PC-EEFF", false)
	plan2, err := st.Plan(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if plan2.Action != engine.ActionSkip {
		t.Fatalf("expected ActionSkip when pending reboot name matches, got %s", plan2.Action)
	}
}

func TestCloudUnlinkPlanAndApply(t *testing.T) {
	m := sys.NewMockSystem()
	_ = m.RegSetString(sys.HKCU, userShellFoldersPath, "Desktop", `C:\Users\Setup\OneDrive\Desktop`, true)
	_ = m.RegSetString(sys.HKCU, runKeyPath, "OneDrive", `C:\Program Files\OneDrive\OneDrive.exe`, false)

	env := &engine.Env{
		Profile: &config.Profile{},
		Sys:     m,
		Logger:  engine.NewMemoryLogger(nil),
	}
	step := &CloudUnlinkStep{
		Cfg: config.CloudUnlinkConfig{
			DisableOneDrive:         true,
			RestoreLocalFolders:     true,
			RemoveOneDriveShortcuts: true,
			ApplyToDefaultUser:      config.BoolPtr(false),
		},
	}

	plan, err := step.Plan(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Action != engine.ActionUpdate {
		t.Fatalf("expected ActionUpdate, got %s", plan.Action)
	}

	res, err := step.Apply(context.Background(), env, plan)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed || res.Status != "OK" {
		t.Fatalf("unexpected apply result: %+v", res)
	}

	// Re-planning should now skip everything
	planAfter, err := step.Plan(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if planAfter.Action != engine.ActionSkip {
		t.Fatalf("expected ActionSkip after apply, got %s (%v)", planAfter.Action, planAfter.Details)
	}
}

func TestEngineDryRunDoesNotInvokeApplyCommandsAndRedactsSecrets(t *testing.T) {
	m := sys.NewMockSystem()
	m.OnPowerShell = func(script string) (sys.ExecResult, error) {
		if strings.Contains(script, "Get-LocalUser") {
			return sys.ExecResult{Stdout: `{"exists":false}`}, nil
		}
		return sys.ExecResult{}, nil
	}

	prof := &config.Profile{
		Metadata: config.ProfileMeta{Name: "Test DryRun"},
		Users: []config.UserConfig{
			{
				Username: "Clinica",
				Password: "SuperSecretPassword!",
				Groups:   []string{"Administrators"},
			},
		},
	}
	logger := engine.NewMemoryLogger(nil, engine.CollectProfileSecrets(prof)...)
	if redacted := logger.Redact("pw=SuperSecretPassword!"); redacted != "pw=********" {
		t.Fatalf("expected redacted secret, got %q", redacted)
	}

	env := &engine.Env{
		Profile: prof,
		Sys:     m,
		DryRun:  true,
		Logger:  logger,
	}

	steps := BuildSteps(prof)
	planned := engine.BuildPlan(context.Background(), env, steps)
	report := engine.Execute(context.Background(), env, planned, nil)

	if report.DryRunCount != 1 || report.Succeeded != 0 || report.Failed != 0 {
		t.Fatalf("unexpected dry-run report: %+v", report)
	}
	// Only the read-only Plan call should have run; New-LocalUser must NOT have been called.
	for _, call := range m.Calls {
		if strings.Contains(call.Script, "New-LocalUser") {
			t.Fatalf("New-LocalUser must not execute during dry-run")
		}
	}
}

func TestPrinterAndDriversResolveRelativeUSBPaths(t *testing.T) {
	dir := t.TempDir()
	infPath := filepath.Join(dir, "drivers", "epson.inf")
	m := sys.NewMockSystem()
	m.Files[strings.ToLower(infPath)] = true
	m.Dirs[strings.ToLower(filepath.Join(dir, "drivers"))] = true
	m.OnPowerShell = func(script string) (sys.ExecResult, error) {
		if strings.Contains(script, "Get-PrinterPort") {
			return sys.ExecResult{Stdout: `{"port_exists":false,"driver_exists":false,"printer_exists":false}`}, nil
		}
		return sys.ExecResult{}, nil
	}

	prof := &config.Profile{
		BaseDir: dir,
		Drivers: &config.DriversConfig{Paths: []string{`.\drivers`}},
		Printers: []config.PrinterConfig{
			{
				Name:       "Epson",
				PortName:   "IP_192.168.1.99",
				IPAddress:  "192.168.1.99",
				PortNumber: 9100,
				DriverName: "EPSON Universal",
				InfPath:    `.\drivers\epson.inf`,
			},
		},
	}

	env := &engine.Env{Profile: prof, Sys: m, Logger: engine.NewMemoryLogger(nil)}
	steps := BuildSteps(prof)
	planned := engine.BuildPlan(context.Background(), env, steps)
	if planned[0].Err != nil || planned[1].Err != nil {
		t.Fatalf("unexpected plan errors: %v / %v", planned[0].Err, planned[1].Err)
	}

	report := engine.Execute(context.Background(), env, planned, nil)
	if report.Failed != 0 || report.Succeeded != 2 {
		t.Fatalf("expected 2 succeeded steps, got %+v", report)
	}
}

func TestBloatwarePlanRespectsElevation(t *testing.T) {
	m := sys.NewMockSystem()
	m.Elevated = false
	var sawAllUsers bool
	m.OnPowerShell = func(script string) (sys.ExecResult, error) {
		if strings.Contains(script, "-AllUsers") {
			sawAllUsers = true
		}
		return sys.ExecResult{Stdout: `{"installed":["Microsoft.XboxApp"],"provisioned":[]}`}, nil
	}

	step := &BloatwareStep{Cfg: config.BloatwareConfig{RemoveApps: []string{"Microsoft.Xbox*"}}}
	env := &engine.Env{Profile: &config.Profile{}, Sys: m, Logger: engine.NewMemoryLogger(nil)}
	plan, err := step.Plan(context.Background(), env)
	if err != nil {
		t.Fatalf("unexpected error when unelevated: %v", err)
	}
	if sawAllUsers {
		t.Fatal("should not pass -AllUsers when unelevated")
	}
	if plan.Action != engine.ActionDelete {
		t.Fatalf("expected ActionDelete, got %s", plan.Action)
	}

	m.Elevated = true
	planElev, err := step.Plan(context.Background(), env)
	if err != nil {
		t.Fatalf("unexpected error when elevated: %v", err)
	}
	if !sawAllUsers {
		t.Fatal("expected -AllUsers when elevated")
	}
	if planElev.Action != engine.ActionDelete {
		t.Fatalf("expected ActionDelete when elevated, got %s", planElev.Action)
	}
}

func TestTweaksSoftwareAndPostCommands(t *testing.T) {
	dir := t.TempDir()
	installer := filepath.Join(dir, "installers", "tool.msi")

	m := sys.NewMockSystem()
	m.Files[strings.ToLower(installer)] = true
	m.OnCommand = func(name string, args ...string) (sys.ExecResult, error) {
		if name == "winget.exe" && len(args) > 0 && args[0] == "--version" {
			return sys.ExecResult{Stdout: "v1.9.0"}, nil
		}
		if name == "winget.exe" && len(args) > 0 && args[0] == "list" {
			return sys.ExecResult{Stdout: "No installed package found"}, nil
		}
		return sys.ExecResult{}, nil
	}

	prof := &config.Profile{
		BaseDir: dir,
		Tweaks: &config.TweaksConfig{
			ShowFileExtensions:      true,
			ShowDesktopThisPC:       true,
			DisableConsumerFeatures: true,
			EnableRDP:               true,
			ApplyToDefaultUser:      config.BoolPtr(false),
		},
		Software: &config.SoftwareConfig{
			LocalInstallers: []config.LocalInstallerSpec{
				{Name: "Tool MSI", Path: `.\installers\tool.msi`},
			},
			WingetPackages: []string{"7zip.7zip"},
		},
		PostCommands: []config.PostCommandConfig{
			{Name: "Flush DNS", Shell: "cmd", Run: "ipconfig /flushdns"},
		},
	}

	env := &engine.Env{Profile: prof, Sys: m, Logger: engine.NewMemoryLogger(nil)}
	steps := BuildSteps(prof)
	if len(steps) != 4 {
		t.Fatalf("expected 4 steps (tweaks, local, winget, cmd), got %d", len(steps))
	}

	planned := engine.BuildPlan(context.Background(), env, steps)
	for i, ps := range planned {
		if ps.Err != nil {
			t.Fatalf("plan[%d] error: %v", i, ps.Err)
		}
	}

	report := engine.Execute(context.Background(), env, planned, nil)
	if report.Failed != 0 || report.Succeeded != 4 {
		t.Fatalf("expected 4 succeeded steps, got %+v", report)
	}

	// Re-planning tweaks now that registry values are set should reflect RDP/Explorer already done.
	planAfter, err := steps[0].Plan(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if planAfter.Action != engine.ActionSkip {
		t.Fatalf("expected TweaksStep ActionSkip after apply, got %s (%v)", planAfter.Action, planAfter.Details)
	}
}

func TestHostnameSequenceStoreDoesNotRepeat(t *testing.T) {
	dir := t.TempDir()
	st, err := state.LoadStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	m := sys.NewMockSystem()
	m.Hostname = "WIN-FRESH"
	m.PrimaryMAC = "112233445566"
	m.BIOSSerial = "NB001"

	env := &engine.Env{
		Profile: &config.Profile{},
		Sys:     m,
		State:   st,
		Logger:  engine.NewMemoryLogger(nil),
	}

	step := &HostnameStep{Pattern: "NOT-{SEQ:5}"}
	plan, err := step.Plan(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Summary, "NOT-00001") {
		t.Fatalf("expected peek NOT-00001, got %q", plan.Summary)
	}
	if st.NextNumber("NOT-") != 1 {
		t.Fatal("Plan must not advance sequence counter")
	}

	res, err := step.Apply(context.Background(), env, plan)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Message, "NOT-00001") || env.AssignedHostname != "NOT-00001" {
		t.Fatalf("unexpected apply result: %+v / assigned=%q", res, env.AssignedHostname)
	}
	if st.NextNumber("NOT-") != 2 {
		t.Fatalf("expected counter=2 after apply, got %d", st.NextNumber("NOT-"))
	}

	// Second notebook gets NOT-00002 automatically
	m2 := sys.NewMockSystem()
	m2.Hostname = "WIN-FRESH2"
	m2.PrimaryMAC = "AABBCCDDEEFF"
	m2.BIOSSerial = "NB002"
	env2 := &engine.Env{Profile: &config.Profile{}, Sys: m2, State: st, Logger: engine.NewMemoryLogger(nil)}
	plan2, err := step.Plan(context.Background(), env2)
	if err != nil || !strings.Contains(plan2.Summary, "NOT-00002") {
		t.Fatalf("expected NOT-00002 on second notebook, got %+v (%v)", plan2, err)
	}
}

func TestWiFiProfileXMLAndTweaks(t *testing.T) {
	xmlData, err := buildWLANXML("Oficina&TI", "WPA2PSK", `Clave<"123">`, true, false)
	if err != nil {
		t.Fatal(err)
	}
	xmlStr := string(xmlData)
	if !strings.Contains(xmlStr, "Oficina&amp;TI") || !strings.Contains(xmlStr, "Clave&lt;&#34;123&#34;&gt;") {
		t.Fatalf("XML escaping failed: %s", xmlStr)
	}

	m := sys.NewMockSystem()
	m.OnCommand = func(name string, args ...string) (sys.ExecResult, error) {
		if name == "netsh.exe" && len(args) >= 3 && args[1] == "show" {
			return sys.ExecResult{Stdout: "    All User Profile     : OtraRed\n"}, nil
		}
		return sys.ExecResult{}, nil
	}
	prof := &config.Profile{
		WiFiProfiles: []config.WiFiProfileConfig{
			{SSID: "Oficina&TI", Password: "Password123!", Security: "WPA2PSK"},
		},
		Tweaks: &config.TweaksConfig{
			DisableFastStartup: true,
			NumLockOnBoot:      true,
			DarkMode:           config.BoolPtr(true),
			SyncClockNTP:       true,
		},
	}
	env := &engine.Env{Profile: prof, Sys: m, Logger: engine.NewMemoryLogger(nil)}
	steps := BuildSteps(prof)
	planned := engine.BuildPlan(context.Background(), env, steps)
	report := engine.Execute(context.Background(), env, planned, nil)
	if report.Failed != 0 || report.Succeeded != 2 {
		t.Fatalf("expected 2 succeeded steps (tweaks+wifi), got %+v", report)
	}
	if v, ok, _ := m.RegGetDword(sys.HKLM, powerSessionPath, "HiberbootEnabled"); !ok || v != 0 {
		t.Fatal("expected HiberbootEnabled=0")
	}
	if v, ok, _ := m.RegGetString(sys.HKU, defaultKeyboardPath, "InitialKeyboardIndicators"); !ok || v != "2" {
		t.Fatal("expected NumLock=2")
	}
}
