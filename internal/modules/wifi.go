package modules

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"strings"

	"github.com/informatica/zeroclic/internal/config"
	"github.com/informatica/zeroclic/internal/engine"
)

// WiFiStep injects a wireless network profile via netsh wlan for notebooks/laptops.
type WiFiStep struct {
	Index int
	Cfg   config.WiFiProfileConfig
}

func (s *WiFiStep) ID() string     { return fmt.Sprintf("wifi.%d", s.Index) }
func (s *WiFiStep) Module() string { return "wifi" }
func (s *WiFiStep) Title() string  { return fmt.Sprintf("Perfil Wi-Fi %q", s.Cfg.SSID) }

func (s *WiFiStep) autoConnect() bool {
	return config.BoolOrDefault(s.Cfg.AutoConnect, true)
}

func (s *WiFiStep) securityMode() string {
	sec := strings.ToUpper(strings.TrimSpace(s.Cfg.Security))
	if sec == "" {
		return "WPA2PSK"
	}
	return sec
}

func (s *WiFiStep) resolvePassword(env *engine.Env) (string, error) {
	if strings.EqualFold(strings.TrimSpace(s.Cfg.Password), "@prompt") {
		if !env.Interactive || env.PromptFn == nil {
			return "", fmt.Errorf("contraseña Wi-Fi %q configurada como @prompt en modo no interactivo", s.Cfg.SSID)
		}
		pw, err := env.PromptFn(fmt.Sprintf("Ingresa la clave Wi-Fi para %q", s.Cfg.SSID), true)
		if err != nil {
			return "", err
		}
		if env.Logger != nil && pw != "" {
			env.Logger.AddSecrets(pw)
		}
		return pw, nil
	}
	return s.Cfg.Password, nil
}

func (s *WiFiStep) Plan(ctx context.Context, env *engine.Env) (engine.PlanResult, error) {
	res, err := env.Sys.RunCommand(ctx, "netsh.exe", "wlan", "show", "profiles")
	if err == nil {
		for _, line := range strings.Split(res.Stdout, "\n") {
			if idx := strings.Index(line, ":"); idx >= 0 {
				name := strings.TrimSpace(line[idx+1:])
				if strings.EqualFold(name, strings.TrimSpace(s.Cfg.SSID)) {
					return engine.PlanResult{
						Action:  engine.ActionSkip,
						Summary: fmt.Sprintf("Perfil Wi-Fi %q ya existe en el equipo", s.Cfg.SSID),
					}, nil
				}
			}
		}
	}
	return engine.PlanResult{
		Action:  engine.ActionCreate,
		Summary: fmt.Sprintf("Registrar red Wi-Fi %q (%s)", s.Cfg.SSID, s.securityMode()),
		Details: []string{fmt.Sprintf("Auto-conectar: %v | Oculta: %v", s.autoConnect(), s.Cfg.Hidden)},
	}, nil
}

func (s *WiFiStep) Apply(ctx context.Context, env *engine.Env, _ engine.PlanResult) (engine.StepResult, error) {
	pw, err := s.resolvePassword(env)
	if err != nil {
		return engine.StepResult{}, err
	}

	xmlBytes, err := buildWLANXML(strings.TrimSpace(s.Cfg.SSID), s.securityMode(), pw, s.autoConnect(), s.Cfg.Hidden)
	if err != nil {
		return engine.StepResult{}, err
	}

	tmpFile, err := os.CreateTemp("", "profilecreate_wlan_*.xml")
	if err != nil {
		return engine.StepResult{}, fmt.Errorf("creando XML temporal Wi-Fi: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(xmlBytes); err != nil {
		_ = tmpFile.Close()
		return engine.StepResult{}, err
	}
	_ = tmpFile.Close()

	if _, err := env.Sys.RunCommand(ctx, "netsh.exe", "wlan", "add", "profile", "filename="+tmpPath, "user=all"); err != nil {
		return engine.StepResult{}, fmt.Errorf("agregando perfil Wi-Fi %q: %w", s.Cfg.SSID, err)
	}
	if s.autoConnect() {
		_, _ = env.Sys.RunCommand(ctx, "netsh.exe", "wlan", "connect", "name="+strings.TrimSpace(s.Cfg.SSID))
	}

	return engine.StepResult{
		Action:  engine.ActionCreate,
		Status:  "OK",
		Message: fmt.Sprintf("Red Wi-Fi %q configurada (%s)", s.Cfg.SSID, s.securityMode()),
		Changed: true,
	}, nil
}

func buildWLANXML(ssid, security, password string, autoConnect, hidden bool) ([]byte, error) {
	var ssidEsc, pwEsc bytes.Buffer
	if err := xml.EscapeText(&ssidEsc, []byte(ssid)); err != nil {
		return nil, err
	}
	if err := xml.EscapeText(&pwEsc, []byte(password)); err != nil {
		return nil, err
	}

	connMode := "manual"
	if autoConnect {
		connMode = "auto"
	}
	nonBroadcast := "false"
	if hidden {
		nonBroadcast = "true"
	}

	var securityBlock string
	switch security {
	case "OPEN":
		securityBlock = `<authEncryption>
        <authentication>open</authentication>
        <encryption>none</encryption>
        <useOneX>false</useOneX>
      </authEncryption>`
	case "WPA3SAE":
		securityBlock = fmt.Sprintf(`<authEncryption>
        <authentication>WPA3SAE</authentication>
        <encryption>AES</encryption>
        <useOneX>false</useOneX>
      </authEncryption>
      <sharedKey>
        <keyType>passPhrase</keyType>
        <protected>false</protected>
        <keyMaterial>%s</keyMaterial>
      </sharedKey>`, pwEsc.String())
	default:
		securityBlock = fmt.Sprintf(`<authEncryption>
        <authentication>WPA2PSK</authentication>
        <encryption>AES</encryption>
        <useOneX>false</useOneX>
      </authEncryption>
      <sharedKey>
        <keyType>passPhrase</keyType>
        <protected>false</protected>
        <keyMaterial>%s</keyMaterial>
      </sharedKey>`, pwEsc.String())
	}

	xmlStr := fmt.Sprintf(`<?xml version="1.0"?>
<WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1">
  <name>%s</name>
  <SSIDConfig>
    <SSID>
      <name>%s</name>
    </SSID>
    <nonBroadcast>%s</nonBroadcast>
  </SSIDConfig>
  <connectionType>ESS</connectionType>
  <connectionMode>%s</connectionMode>
  <MSM>
    <security>
      %s
    </security>
  </MSM>
</WLANProfile>`, ssidEsc.String(), ssidEsc.String(), nonBroadcast, connMode, securityBlock)

	return []byte(xmlStr), nil
}
