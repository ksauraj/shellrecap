// internal/analyzer/redact.go
package analyzer

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// ownSubcommands are programs whose "subcommand" is a name of the user's
// own, like a make target, which can say more about their work than
// they'd like to share
var ownSubcommands = toSet("make")

// ForSharing returns a copy of data that's safe to put in a picture: the
// commands of the hidden programs, and of programs whose names could be
// private (see PublicName), are kept out of every list, chart and typo,
// while still counting toward the totals, sudo and pipes. Make targets are
// left out too. Hidden names match regardless of case.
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
			switch {
			case e.Program != "" && (hidden[strings.ToLower(e.Program)] || !PublicName(e.Program)):
				// Counted, but nothing about it is shown
				e = CommandEntry{Command: fingerprint(e.Command), Timestamp: e.Timestamp, Count: e.Count}
			case ownSubcommands[e.Program]:
				// The program is shown, its targets aren't
				e.Command = e.Program + " " + fingerprint(e.Command)
			}
			entries[i] = e
		}
		shared.Histories[shell] = entries
	}
	return Analyze(shared)
}

// fingerprint stands in for a command that mustn't be shown. It keeps
// unique commands unique, so their count is the same as in the app, and
// keeps whether the command used sudo or a pipe, which are counted too.
func fingerprint(command string) string {
	h := fnv.New64a()
	h.Write([]byte(command))
	print := fmt.Sprintf("\x00%x", h.Sum64())
	if fields := strings.Fields(command); len(fields) > 0 && (fields[0] == "sudo" || fields[0] == "doas") {
		print = fields[0] + " " + print
	}
	if strings.Contains(command, "|") {
		print += " |"
	}
	return print
}
