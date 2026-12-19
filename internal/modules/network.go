package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
)

// NetworkInterfaceStep configures static IPv4 or DHCP settings on a physical network adapter.
type NetworkInterfaceStep struct {
	Index int
	Cfg   config.InterfaceConfig
}

func (s *NetworkInterfaceStep) ID() string {
	return fmt.Sprintf("network.interface.%d", s.Index)
}
func (s *NetworkInterfaceStep) Module() string { return "network" }
func (s *NetworkInterfaceStep) Title() string {
	if s.Cfg.Mode == "static" {
		return fmt.Sprintf("Red IP estática (%s -> %s/%d)", s.Cfg.Adapter, s.Cfg.IPAddress, s.Cfg.PrefixLength)
	}
	return fmt.Sprintf("Red DHCP (%s)", s.Cfg.Adapter)
}

type netInspect struct {
	Found        bool     `json:"found"`
	Alias        string   `json:"alias"`
	DhcpEnabled  bool     `json:"dhcp_enabled"`
	IPs          []string `json:"ips"`
	PrefixLength int      `json:"prefix_length"`
	Gateway      string   `json:"gateway"`
	DNS          []string `json:"dns"`
}

func (s *NetworkInterfaceStep) inspectScript() string {
	return fmt.Sprintf(`
$target = %s
$adapter = $null
if ($target -eq 'auto' -or $target -eq '*') {
    $adapter = Get-NetAdapter -ErrorAction SilentlyContinue |
        Where-Object { $_.Status -eq 'Up' -and $_.Virtual -eq $false } |
        Sort-Object -Property @{Expression={ if ($_.Name -like '*Ethernet*') { 0 } else { 1 } }}, InterfaceMetric |
        Select-Object -First 1
    if ($null -eq $adapter) {
        $adapter = Get-NetAdapter -ErrorAction SilentlyContinue |
            Where-Object { $_.Virtual -eq $false } |
            Sort-Object InterfaceMetric |
            Select-Object -First 1
    }
} else {
    $adapter = Get-NetAdapter -Name $target -ErrorAction SilentlyContinue | Select-Object -First 1
}

if ($null -eq $adapter) {
    [PSCustomObject]@{ found = $false } | ConvertTo-Json -Compress
} else {
    $alias = $adapter.Name
    $ipIf = Get-NetIPInterface -InterfaceAlias $alias -AddressFamily IPv4 -ErrorAction SilentlyContinue | Select-Object -First 1
    $addrs = @(Get-NetIPAddress -InterfaceAlias $alias -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.IPAddress -notlike '169.254.*' })
    $route = Get-NetRoute -InterfaceAlias $alias -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue | Select-Object -First 1
    $dnsObj = Get-DnsClientServerAddress -InterfaceAlias $alias -AddressFamily IPv4 -ErrorAction SilentlyContinue | Select-Object -First 1
    $prefix = 0
    if ($addrs.Count -gt 0) { $prefix = [int]$addrs[0].PrefixLength }
    $gw = ''
    if ($null -ne $route) { $gw = [string]$route.NextHop }
    $dnsList = @()
    if ($null -ne $dnsObj -and $null -ne $dnsObj.ServerAddresses) { $dnsList = @($dnsObj.ServerAddresses) }
    [PSCustomObject]@{
        found = $true
        alias = $alias
        dhcp_enabled = ($null -ne $ipIf -and $ipIf.Dhcp -eq 'Enabled')
        ips = @($addrs | ForEach-Object { $_.IPAddress })
        prefix_length = $prefix
        gateway = $gw
        dns = $dnsList
    } | ConvertTo-Json -Compress
}
`, psQuote(s.Cfg.Adapter))
}

func (s *NetworkInterfaceStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	res, err := env.Sys.RunPowerShell(ctx, s.inspectScript())
	if err != nil {
		return engine.PlanResult{}, fmt.Errorf("inspeccionando adaptador %q: %w", s.Cfg.Adapter, err)
	}
	var info netInspect
	if strings.TrimSpace(res.Stdout) != "" {
		if err := json.Unmarshal([]byte(res.Stdout), &info); err != nil {
			return engine.PlanResult{}, fmt.Errorf("leyendo estado de red: %w", err)
		}
	}
	if !info.Found {
		return engine.PlanResult{}, fmt.Errorf("no se encontró adaptador de red compatible para %q", s.Cfg.Adapter)
	}

	if s.Cfg.Mode == "dhcp" {
		if info.DhcpEnabled && (len(s.Cfg.DNSServers) == 0 || slicesEqualIgnoreCase(info.DNS, s.Cfg.DNSServers)) {
			return engine.PlanResult{
				Action:  engine.ActionSkip,
				Summary: fmt.Sprintf("Adaptador %q ya está configurado en DHCP", info.Alias),
			}, nil
		}
		return engine.PlanResult{
			Action:  engine.ActionUpdate,
			Summary: fmt.Sprintf("Configurar adaptador %q en modo DHCP", info.Alias),
			Details: []string{"Adaptador detectado: " + info.Alias},
		}, nil
	}

	// Static mode comparison
	hasIP := len(info.IPs) == 1 && info.IPs[0] == s.Cfg.IPAddress && info.PrefixLength == s.Cfg.PrefixLength
	gwMatch := s.Cfg.Gateway == "" || info.Gateway == s.Cfg.Gateway
	dnsMatch := len(s.Cfg.DNSServers) == 0 || slicesEqualIgnoreCase(info.DNS, s.Cfg.DNSServers)
	if !info.DhcpEnabled && hasIP && gwMatch && dnsMatch {
		return engine.PlanResult{
			Action:  engine.ActionSkip,
			Summary: fmt.Sprintf("Adaptador %q ya tiene IP %s/%d", info.Alias, s.Cfg.IPAddress, s.Cfg.PrefixLength),
		}, nil
	}

	details := []string{
		fmt.Sprintf("Adaptador: %s", info.Alias),
		fmt.Sprintf("IPv4: %s/%d", s.Cfg.IPAddress, s.Cfg.PrefixLength),
	}
	if s.Cfg.Gateway != "" {
		details = append(details, "Gateway: "+s.Cfg.Gateway)
	}
	if len(s.Cfg.DNSServers) > 0 {
		details = append(details, "DNS: "+strings.Join(s.Cfg.DNSServers, ", "))
	}
	return engine.PlanResult{
		Action:  engine.ActionUpdate,
		Summary: fmt.Sprintf("Aplicar IP estática %s/%d en %q", s.Cfg.IPAddress, s.Cfg.PrefixLength, info.Alias),
		Details: details,
	}, nil
}

func (s *NetworkInterfaceStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	// Resolve actual adapter name dynamically at apply time as well.
	res, err := env.Sys.RunPowerShell(ctx, s.inspectScript())
	if err != nil {
		return engine.StepResult{}, err
	}
	var info netInspect
	if err := json.Unmarshal([]byte(res.Stdout), &info); err != nil || !info.Found {
		return engine.StepResult{}, fmt.Errorf("adaptador %q no encontrado al aplicar configuración", s.Cfg.Adapter)
	}

	var script string
	if s.Cfg.Mode == "dhcp" {
		dnsScript := fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias %s -ResetServerAddresses", psQuote(info.Alias))
		if len(s.Cfg.DNSServers) > 0 {
			dnsScript = fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias %s -ServerAddresses %s", psQuote(info.Alias), psStringArray(s.Cfg.DNSServers))
		}
		script = fmt.Sprintf(`
$alias = %s
Remove-NetRoute -InterfaceAlias $alias -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -Confirm:$false -ErrorAction SilentlyContinue
Set-NetIPInterface -InterfaceAlias $alias -Dhcp Enabled -ErrorAction Stop
%s
`, psQuote(info.Alias), dnsScript)
	} else {
		gwArg := ""
		if strings.TrimSpace(s.Cfg.Gateway) != "" {
			gwArg = fmt.Sprintf(" -DefaultGateway %s", psQuote(strings.TrimSpace(s.Cfg.Gateway)))
		}
		dnsScript := fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias %s -ResetServerAddresses", psQuote(info.Alias))
		if len(s.Cfg.DNSServers) > 0 {
			dnsScript = fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias %s -ServerAddresses %s", psQuote(info.Alias), psStringArray(s.Cfg.DNSServers))
		}
		script = fmt.Sprintf(`
$alias = %s
Set-NetIPInterface -InterfaceAlias $alias -Dhcp Disabled -ErrorAction SilentlyContinue
Remove-NetIPAddress -InterfaceAlias $alias -AddressFamily IPv4 -Confirm:$false -ErrorAction SilentlyContinue
Remove-NetRoute -InterfaceAlias $alias -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -Confirm:$false -ErrorAction SilentlyContinue
New-NetIPAddress -InterfaceAlias $alias -IPAddress %s -PrefixLength %d%s -ErrorAction Stop | Out-Null
%s
`, psQuote(info.Alias), psQuote(strings.TrimSpace(s.Cfg.IPAddress)), s.Cfg.PrefixLength, gwArg, dnsScript)
	}

	if _, err := env.Sys.RunPowerShell(ctx, script); err != nil {
		return engine.StepResult{}, fmt.Errorf("configurando red en %q: %w", info.Alias, err)
	}

	msg := fmt.Sprintf("Adaptador %q configurado en DHCP", info.Alias)
	if s.Cfg.Mode == "static" {
		msg = fmt.Sprintf("Adaptador %q configurado con IP %s/%d", info.Alias, s.Cfg.IPAddress, s.Cfg.PrefixLength)
	}
	return engine.StepResult{
		Action:  engine.ActionUpdate,
		Status:  "OK",
		Message: msg,
		Changed: true,
	}, nil
}

func slicesEqualIgnoreCase(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(strings.TrimSpace(a[i]), strings.TrimSpace(b[i])) {
			return false
		}
	}
	return true
}
