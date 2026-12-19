package modules

import (
	"fmt"
	"strings"
)

// psQuote safely quotes a literal string for PowerShell single-quoted contexts.
func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// psStringArray formats a Go string slice as a PowerShell array literal @('a','b').
func psStringArray(items []string) string {
	if len(items) == 0 {
		return "@()"
	}
	quoted := make([]string, len(items))
	for i, it := range items {
		quoted[i] = psQuote(it)
	}
	return "@(" + strings.Join(quoted, ", ") + ")"
}

// truncateAt caps s to maxLen runes/bytes safely for ASCII NetBIOS names.
func truncateAt(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

// firstLines limits multiline command output to concise diagnostic text.
func firstLines(s string, maxChars int) string {
	cleaned := strings.TrimSpace(s)
	if len(cleaned) <= maxChars {
		return cleaned
	}
	return fmt.Sprintf("%s...", cleaned[:maxChars])
}
