//go:build windows

package sys

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// HardwareDiag holds a fast live diagnostic snapshot of the target PC or notebook.
type HardwareDiag struct {
	Manufacturer string        `json:"manufacturer"`
	Model        string        `json:"model"`
	PCSystemType int           `json:"pc_system_type"` // 2 = Mobile/Notebook, 1 = Desktop
	Serial       string        `json:"serial"`
	CPU          string        `json:"cpu"`
	RAMGB        float64       `json:"ram_gb"`
	DiskTotalGB  float64       `json:"disk_total_gb"`
	DiskFreeGB   float64       `json:"disk_free_gb"`
	Adapters     []AdapterDiag `json:"adapters"`
}

// AdapterDiag summarizes one physical network adapter and its current IPv4/MAC state.
type AdapterDiag struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	MAC    string `json:"mac"`
	IPv4   string `json:"ipv4"`
}

// CollectHardwareDiag queries WMI/CIM for hardware model, serial, RAM, disk, and network interfaces.
func CollectHardwareDiag(ctx context.Context, s System) (HardwareDiag, error) {
	script := `
$cs = Get-CimInstance -ClassName Win32_ComputerSystem -ErrorAction SilentlyContinue | Select-Object -First 1
$bios = Get-CimInstance -ClassName Win32_BIOS -ErrorAction SilentlyContinue | Select-Object -First 1
$cpu = Get-CimInstance -ClassName Win32_Processor -ErrorAction SilentlyContinue | Select-Object -First 1
$disk = Get-CimInstance -ClassName Win32_LogicalDisk -Filter "DeviceID='C:'" -ErrorAction SilentlyContinue | Select-Object -First 1
$nets = @(Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object { $_.Virtual -eq $false } | ForEach-Object {
    $ipObj = Get-NetIPAddress -InterfaceAlias $_.Name -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.IPAddress -notlike '169.254.*' } | Select-Object -First 1
    [PSCustomObject]@{
        name = [string]$_.Name
        status = [string]$_.Status
        mac = [string]$_.MacAddress
        ipv4 = if ($null -ne $ipObj) { "$($ipObj.IPAddress)/$($ipObj.PrefixLength)" } else { '-' }
    }
})
[PSCustomObject]@{
    manufacturer = if ($null -ne $cs) { [string]$cs.Manufacturer } else { '' }
    model = if ($null -ne $cs) { [string]$cs.Model } else { '' }
    pc_system_type = if ($null -ne $cs -and $null -ne $cs.PCSystemType) { [int]$cs.PCSystemType } else { 0 }
    serial = if ($null -ne $bios) { [string]$bios.SerialNumber } else { '' }
    cpu = if ($null -ne $cpu) { [string]$cpu.Name } else { '' }
    ram_gb = if ($null -ne $cs -and $cs.TotalPhysicalMemory) { [math]::Round($cs.TotalPhysicalMemory / 1GB, 1) } else { 0 }
    disk_total_gb = if ($null -ne $disk -and $disk.Size) { [math]::Round($disk.Size / 1GB, 1) } else { 0 }
    disk_free_gb = if ($null -ne $disk -and $disk.FreeSpace) { [math]::Round($disk.FreeSpace / 1GB, 1) } else { 0 }
    adapters = $nets
} | ConvertTo-Json -Depth 3 -Compress
`
	res, err := s.RunPowerShell(ctx, script)
	if err != nil {
		return HardwareDiag{}, fmt.Errorf("consultando hardware: %w", err)
	}
	var diag HardwareDiag
	if strings.TrimSpace(res.Stdout) != "" {
		if err := json.Unmarshal([]byte(res.Stdout), &diag); err != nil {
			return HardwareDiag{}, fmt.Errorf("leyendo diagnóstico hardware: %w", err)
		}
	}
	return diag, nil
}
