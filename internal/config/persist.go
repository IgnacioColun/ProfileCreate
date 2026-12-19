package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// CloneProfile creates a deep copy of p safe for interactive editing before saving.
func CloneProfile(p *Profile) (*Profile, error) {
	if p == nil {
		return nil, fmt.Errorf("perfil nulo")
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("clonando perfil: %w", err)
	}
	var copyProf Profile
	if err := json.Unmarshal(raw, &copyProf); err != nil {
		return nil, fmt.Errorf("restaurando clon de perfil: %w", err)
	}
	copyProf.SourcePath = p.SourcePath
	copyProf.BaseDir = p.BaseDir
	return &copyProf, nil
}

// SaveProfile normalizes, validates, and writes a Profile to disk in YAML or JSON format.
func SaveProfile(p *Profile, targetPath string) error {
	if p == nil {
		return fmt.Errorf("perfil nulo")
	}
	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		return fmt.Errorf("resolviendo ruta %q: %w", targetPath, err)
	}

	copyProf, err := CloneProfile(p)
	if err != nil {
		return err
	}
	copyProf.SourcePath = absPath
	copyProf.BaseDir = filepath.Dir(absPath)
	normalizeProfile(copyProf, absPath)

	if err := Validate(copyProf); err != nil {
		return fmt.Errorf("validación fallida antes de guardar: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return fmt.Errorf("creando directorio destino: %w", err)
	}

	var data []byte
	ext := strings.ToLower(filepath.Ext(absPath))
	switch ext {
	case ".json":
		data, err = json.MarshalIndent(copyProf, "", "  ")
		if err == nil {
			data = append(data, '\n')
		}
	case ".yaml", ".yml":
		data, err = yaml.Marshal(copyProf)
	default:
		return fmt.Errorf("extensión no soportada %q (usa .yaml, .yml o .json)", ext)
	}
	if err != nil {
		return fmt.Errorf("serializando perfil: %w", err)
	}

	if err := os.WriteFile(absPath, data, 0o600); err != nil {
		return fmt.Errorf("escribiendo archivo %q: %w", absPath, err)
	}

	// Verify round-trip parsing cleanly.
	if _, err := LoadProfile(absPath); err != nil {
		return fmt.Errorf("verificando archivo guardado: %w", err)
	}

	p.SourcePath = absPath
	p.BaseDir = filepath.Dir(absPath)
	return nil
}
