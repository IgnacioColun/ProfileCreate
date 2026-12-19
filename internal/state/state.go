package state

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var seqTokenRegex = regexp.MustCompile(`\{SEQ(?::(\d+))?\}`)

// Store persists incremental hostname sequence counters and provisioned hardware history on the USB drive.
type Store struct {
	Path      string          `json:"-"`
	Sequences map[string]int  `json:"sequences"`
	Machines  []MachineRecord `json:"machines,omitempty"`
}

// MachineRecord captures one provisioned PC/notebook for inventory and sequence idempotency.
type MachineRecord struct {
	Timestamp   string `json:"timestamp"`
	ProfileName string `json:"profile_name"`
	Model       string `json:"model,omitempty"`
	Serial      string `json:"serial,omitempty"`
	MAC         string `json:"mac,omitempty"`
	OldHost     string `json:"old_hostname,omitempty"`
	NewHost     string `json:"new_hostname"`
	PrefixKey   string `json:"prefix_key,omitempty"`
	Users       string `json:"users,omitempty"`
	Status      string `json:"status"`
}

// HasSeqToken reports whether pattern contains {SEQ} or {SEQ:N}.
func HasSeqToken(pattern string) bool {
	return seqTokenRegex.MatchString(pattern)
}

// ParseSeqPattern extracts prefix key and zero-pad width from a hostname pattern like "NOT-{SEQ:5}".
func ParseSeqPattern(pattern string) (found bool, prefixKey string, width int, err error) {
	loc := seqTokenRegex.FindStringSubmatchIndex(pattern)
	if loc == nil {
		return false, "", 0, nil
	}
	width = 4
	if loc[2] != -1 && loc[3] != -1 {
		w, convErr := strconv.Atoi(pattern[loc[2]:loc[3]])
		if convErr != nil || w < 1 || w > 10 {
			return true, "", 0, fmt.Errorf("ancho de secuencia {SEQ:N} inválido (usa 1..10)")
		}
		width = w
	}
	prefix := strings.ToUpper(strings.TrimSpace(pattern[:loc[0]]))
	if prefix == "" {
		prefix = "__DEFAULT__"
	}
	return true, prefix, width, nil
}

// SampleSeqPattern replaces {SEQ} or {SEQ:N} with sample zeros for static validation.
func SampleSeqPattern(pattern string) string {
	return seqTokenRegex.ReplaceAllStringFunc(pattern, func(match string) string {
		_, _, w, err := ParseSeqPattern(match)
		if err != nil || w <= 0 {
			w = 4
		}
		return strings.Repeat("0", w)
	})
}

// LoadStore loads the USB state JSON file from <baseDir>/data/sequences.json (or creates an empty Store).
func LoadStore(baseDir string) (*Store, error) {
	p := filepath.Join(baseDir, "data", "sequences.json")
	st := &Store{
		Path:      p,
		Sequences: make(map[string]int),
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return st, nil
		}
		return st, fmt.Errorf("leyendo estado USB %q: %w", p, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return st, nil
	}
	if err := json.Unmarshal(raw, st); err != nil {
		return st, fmt.Errorf("parseando estado USB %q: %w", p, err)
	}
	if st.Sequences == nil {
		st.Sequences = make(map[string]int)
	}
	st.Path = p
	return st, nil
}

// Save persists the Store atomically to disk.
func (s *Store) Save() error {
	if s.Path == "" {
		return errors.New("ruta de estado vacía")
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return fmt.Errorf("creando carpeta data en USB: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(s.Path, data, 0o600)
	}
	return nil
}

// NextNumber returns the upcoming counter (>= 1) for a prefix key.
func (s *Store) NextNumber(prefixKey string) int {
	if n, ok := s.Sequences[prefixKey]; ok && n >= 1 {
		return n
	}
	return 1
}

// SetNextNumber updates and saves the next sequence number for a prefix key.
func (s *Store) SetNextNumber(prefixKey string, next int) error {
	if next < 1 {
		return fmt.Errorf("el número inicial debe ser >= 1")
	}
	s.Sequences[strings.ToUpper(strings.TrimSpace(prefixKey))] = next
	return s.Save()
}

// ResolveSequence computes the next unique hostname for pattern, reusing a previously assigned
// name if the exact hardware (MAC/Serial) was already registered under the same prefix.
func (s *Store) ResolveSequence(pattern, mac, serial string, commit bool) (hostname, prefixKey string, usedNum int, reused bool, err error) {
	found, pKey, width, parseErr := ParseSeqPattern(pattern)
	if parseErr != nil {
		return "", "", 0, false, parseErr
	}
	if !found {
		return pattern, "", 0, false, nil
	}

	normMAC := strings.ToUpper(strings.TrimSpace(mac))
	normSerial := strings.ToUpper(strings.TrimSpace(serial))
	for _, rec := range s.Machines {
		if !strings.EqualFold(rec.PrefixKey, pKey) || rec.NewHost == "" {
			continue
		}
		if (normMAC != "" && normMAC != "0000" && strings.EqualFold(rec.MAC, normMAC)) ||
			(normSerial != "" && strings.EqualFold(rec.Serial, normSerial)) {
			return rec.NewHost, pKey, 0, true, nil
		}
	}

	next := s.NextNumber(pKey)
	seqStr := fmt.Sprintf("%0*d", width, next)
	resolved := seqTokenRegex.ReplaceAllString(pattern, seqStr)

	if commit {
		s.Sequences[pKey] = next + 1
		if err := s.Save(); err != nil {
			return resolved, pKey, next, false, err
		}
	}
	return resolved, pKey, next, false, nil
}

// RecordDeployment saves a deployment entry to sequences.json and appends a row to inventario_equipos.csv.
func (s *Store) RecordDeployment(baseDir string, rec MachineRecord) error {
	if rec.Timestamp == "" {
		rec.Timestamp = time.Now().Format("2006-01-02 15:04:05")
	}
	if rec.PrefixKey == "" && rec.NewHost != "" {
		// Derive prefix up to trailing digits if not provided
		rec.PrefixKey = inferPrefix(rec.NewHost)
	}

	// Update existing machine entry if same MAC/Serial, otherwise append.
	updated := false
	for i := range s.Machines {
		sameMAC := rec.MAC != "" && rec.MAC != "0000" && strings.EqualFold(s.Machines[i].MAC, rec.MAC)
		sameSer := rec.Serial != "" && strings.EqualFold(s.Machines[i].Serial, rec.Serial)
		if (sameMAC || sameSer) && strings.EqualFold(s.Machines[i].PrefixKey, rec.PrefixKey) {
			s.Machines[i] = rec
			updated = true
			break
		}
	}
	if !updated {
		s.Machines = append(s.Machines, rec)
	}
	if err := s.Save(); err != nil {
		return err
	}

	return appendInventoryCSV(filepath.Join(baseDir, "logs", "inventario_equipos.csv"), rec)
}

func inferPrefix(host string) string {
	idx := strings.IndexByte(host, '-')
	if idx > 0 {
		return strings.ToUpper(host[:idx+1])
	}
	return ""
}

func appendInventoryCSV(csvPath string, rec MachineRecord) error {
	if err := os.MkdirAll(filepath.Dir(csvPath), 0o755); err != nil {
		return err
	}
	isNew := false
	if info, err := os.Stat(csvPath); errors.Is(err, os.ErrNotExist) || (err == nil && info.Size() == 0) {
		isNew = true
	}

	f, err := os.OpenFile(csvPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	if isNew {
		// UTF-8 BOM so Microsoft Excel opens Spanish accents directly.
		_, _ = f.Write([]byte{0xEF, 0xBB, 0xBF})
	}
	w := csv.NewWriter(f)
	if isNew {
		_ = w.Write([]string{"FechaHora", "Perfil", "Modelo", "Serial", "MAC", "HostnameAnterior", "HostnameNuevo", "Usuarios", "Estado"})
	}
	_ = w.Write([]string{
		rec.Timestamp,
		rec.ProfileName,
		rec.Model,
		rec.Serial,
		rec.MAC,
		rec.OldHost,
		rec.NewHost,
		rec.Users,
		rec.Status,
	})
	w.Flush()
	return w.Error()
}
