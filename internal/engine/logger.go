package engine

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// AuditLogger writes structured, secret-redacted logs to a file (and optionally stderr/buffer).
type AuditLogger struct {
	mu      sync.Mutex
	file    *os.File
	path    string
	secrets []string
}

// NewAuditLogger creates an audit log file in the given path (creating parent directories if needed).
func NewAuditLogger(logPath string, secrets ...string) (*AuditLogger, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, fmt.Errorf("creando directorio de logs: %w", err)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("abriendo archivo de log %q: %w", logPath, err)
	}
	if info, statErr := f.Stat(); statErr == nil && info.Size() == 0 {
		_, _ = f.Write([]byte{0xEF, 0xBB, 0xBF})
	}
	al := &AuditLogger{
		file: f,
		path: logPath,
	}
	al.AddSecrets(secrets...)
	return al, nil
}

// NewMemoryLogger creates an in-memory/discard logger (useful for unit tests or dry-run without file output).
func NewMemoryLogger(w io.Writer, secrets ...string) *AuditLogger {
	al := &AuditLogger{}
	al.AddSecrets(secrets...)
	_ = w
	return al
}

// AddSecrets registers sensitive strings (passwords) that must always be redacted from logs.
func (l *AuditLogger) AddSecrets(secrets ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range secrets {
		if len(s) > 0 {
			l.secrets = append(l.secrets, s)
		}
	}
}

// Path returns the log file path on disk, or empty string if logging in memory.
func (l *AuditLogger) Path() string {
	return l.path
}

// Redact replaces any registered secret in text with ********.
func (l *AuditLogger) Redact(text string) string {
	if l == nil || text == "" {
		return text
	}
	l.mu.Lock()
	secrets := make([]string, len(l.secrets))
	copy(secrets, l.secrets)
	l.mu.Unlock()

	out := text
	for _, sec := range secrets {
		if sec != "" {
			out = strings.ReplaceAll(out, sec, "********")
		}
	}
	return out
}

// Logf writes a timestamped, redacted line to the audit log.
func (l *AuditLogger) Logf(level, module, format string, args ...any) {
	if l == nil {
		return
	}
	msg := fmt.Sprintf(format, args...)
	msg = l.Redact(msg)
	line := fmt.Sprintf("%s [%-5s] [%-14s] %s\r\n",
		time.Now().Format("2006-01-02 15:04:05"),
		strings.ToUpper(level),
		module,
		msg,
	)

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_, _ = l.file.WriteString(line)
	}
}

// Close flushes and closes the underlying log file.
func (l *AuditLogger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}
