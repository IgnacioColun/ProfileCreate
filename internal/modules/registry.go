package modules

import (
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
)

// BuildSteps materializes the deterministic, dependency-ordered slice of steps for a profile.
func BuildSteps(p *config.Profile) []engine.Step {
	var steps []engine.Step
	if p == nil {
		return steps
	}

	if p.System != nil {
		if strings.TrimSpace(p.System.Hostname) != "" {
			steps = append(steps, &HostnameStep{Pattern: p.System.Hostname})
		}
		if strings.TrimSpace(p.System.Workgroup) != "" {
			steps = append(steps, &WorkgroupStep{Workgroup: p.System.Workgroup})
		}
		if strings.TrimSpace(p.System.Timezone) != "" {
			steps = append(steps, &TimezoneStep{Timezone: p.System.Timezone})
		}
		if strings.TrimSpace(p.System.PowerPlan) != "" {
			steps = append(steps, &PowerPlanStep{PlanName: p.System.PowerPlan})
		}
	}

	if p.CloudUnlink != nil && (p.CloudUnlink.DisableOneDrive || p.CloudUnlink.UninstallOneDrive || p.CloudUnlink.RestoreLocalFolders || p.CloudUnlink.RemoveOneDriveShortcuts) {
		steps = append(steps, &CloudUnlinkStep{Cfg: *p.CloudUnlink})
	}

	if p.Bloatware != nil && len(p.Bloatware.RemoveApps) > 0 {
		steps = append(steps, &BloatwareStep{Cfg: *p.Bloatware})
	}

	if p.Tweaks != nil && (p.Tweaks.ShowFileExtensions || p.Tweaks.ShowHiddenFiles || p.Tweaks.ShowDesktopThisPC ||
		p.Tweaks.ClassicContextMenu || p.Tweaks.DisableConsumerFeatures || p.Tweaks.DisableTelemetry ||
		p.Tweaks.DisableSleepAC || p.Tweaks.DisableFastStartup || p.Tweaks.NumLockOnBoot ||
		p.Tweaks.DarkMode != nil || p.Tweaks.SyncClockNTP || p.Tweaks.EnableRDP || p.Tweaks.AllowFirewallPing) {
		steps = append(steps, &TweaksStep{Cfg: *p.Tweaks})
	}

	for _, u := range p.Users {
		steps = append(steps, &LocalUserStep{User: u})
	}

	for idx, wp := range p.WiFiProfiles {
		steps = append(steps, &WiFiStep{Index: idx, Cfg: wp})
	}

	if p.Network != nil {
		for idx, iface := range p.Network.Interfaces {
			steps = append(steps, &NetworkInterfaceStep{Index: idx, Cfg: iface})
		}
	}

	for _, sh := range p.SharedFolders {
		steps = append(steps, &SharedFolderStep{Cfg: sh})
	}

	for _, nd := range p.NetworkDrives {
		steps = append(steps, &NetworkDriveStep{Cfg: nd})
	}

	if p.Drivers != nil && len(p.Drivers.Paths) > 0 {
		steps = append(steps, &DriversStep{Cfg: *p.Drivers})
	}

	for idx, pr := range p.Printers {
		steps = append(steps, &PrinterStep{Index: idx, Cfg: pr})
	}

	if p.Software != nil {
		for idx, inst := range p.Software.LocalInstallers {
			steps = append(steps, &LocalInstallerStep{Index: idx, Spec: inst})
		}
		for idx, pkgID := range p.Software.WingetPackages {
			steps = append(steps, &WingetPackageStep{Index: idx, PackageID: pkgID})
		}
	}

	for idx, cmd := range p.PostCommands {
		steps = append(steps, &PostCommandStep{Index: idx, Cfg: cmd})
	}

	return steps
}
