// internal/analyzer/redact.go
package analyzer

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// ForSharing returns a copy of data that's safe to put in a picture: the
// commands of the hidden programs, and of programs whose names could be
// private (see PublicName), are kept out of every list, chart and typo,
// while still counting toward the totals. Hidden names match regardless
// of case.
func ForSharing(data ShellData, hide []string) ShellData {
	hidden := make(map[string]bool, len(hide))
	for _, name := range hide {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			hidden[name] = true
		}
	}

	shared := InitShellData()
	shared.ShellConfigs = data.ShellConfigs
	shared.KnownPrograms = data.KnownPrograms
	for shell, history := range data.Histories {
		entries := make([]CommandEntry, len(history))
		for i, e := range history {
			if e.Program != "" && (hidden[strings.ToLower(e.Program)] || !PublicName(e.Program)) {
				// Counted, but nothing about it is shown. The command is
				// swapped for a fingerprint that only keeps the count of
				// unique commands the same.
				h := fnv.New64a()
				h.Write([]byte(e.Command))
				e = CommandEntry{Command: fmt.Sprintf("\x00%x", h.Sum64()), Timestamp: e.Timestamp, Count: e.Count}
			}
			entries[i] = e
		}
		shared.Histories[shell] = entries
	}
	return Analyze(shared)
}
