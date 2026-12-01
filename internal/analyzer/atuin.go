// internal/analyzer/atuin.go
package analyzer

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// AtuinLabel is what commands only Atuin knows about are listed under
const AtuinLabel = "atuin"

// readAtuin asks Atuin (atuin.sh), when it's installed, for the history it
// keeps in its own database, with the time of every command. Set
// SHELLRECAP_NO_ATUIN to leave it out.
func readAtuin() []CommandEntry {
	if os.Getenv("SHELLRECAP_NO_ATUIN") != "" {
		return nil
	}
	exe, err := exec.LookPath("atuin")
	if err != nil {
		return nil
	}
	// --print0 keeps multi-line commands together; the command comes last
	// so tabs in it don't matter. Times are asked for in local time, which
	// releases without --timezone print anyway.
	args := []string{"history", "list", "--print0", "--format", "{host}\t{time}\t{command}"}
	out, err := runAtuin(exe, append(args, "--timezone", "local")...)
	if err != nil {
		if out, err = runAtuin(exe, args...); err != nil {
			return nil
		}
	}
	host, _ := os.Hostname()
	return parseAtuin(out, host)
}

func runAtuin(exe string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, exe, args...).Output()
}

// atuinTimeLayouts are the ways Atuin has written {time}, in local time
// unless it says otherwise
var atuinTimeLayouts = []string{"2006-01-02 15:04:05", time.RFC3339Nano, "2006-01-02 15:04:05.999999999 -07:00:00",
	"2006-01-02 15:04:05 -07:00:00"}

// parseAtuin reads `atuin history list --print0 --format
// "{host}\t{time}\t{command}"`. Atuin syncs history between machines, and
// only this one's is the Recap's: when any command is from this host,
// commands from others are left out. Atuin writes the host as
// "hostname:user".
func parseAtuin(out []byte, thisHost string) []CommandEntry {
	type record struct {
		host string
		e    CommandEntry
	}
	var records []record
	local := false
	for _, raw := range bytes.Split(out, []byte{0}) {
		line := strings.TrimLeft(string(raw), "\r\n")
		hostTab := strings.IndexByte(line, '\t')
		if hostTab < 0 {
			continue
		}
		host := line[:hostTab]
		if i := strings.IndexByte(host, ':'); i >= 0 {
			host = host[:i]
		}
		line = line[hostTab+1:]
		tab := strings.IndexByte(line, '\t')
		if tab < 0 {
			continue
		}
		var at time.Time
		for _, layout := range atuinTimeLayouts {
			if t, err := time.ParseInLocation(layout, strings.TrimSpace(line[:tab]), time.Local); err == nil {
				at = t
				break
			}
		}
		command := strings.TrimSpace(line[tab+1:])
		if at.IsZero() || command == "" {
			continue
		}
		e := CommandEntry{Command: command, Program: ProgramName(command), Timestamp: at}
		e.Categories = categorizeCommand(e.Program)
		isLocal := thisHost != "" && strings.EqualFold(host, thisHost)
		local = local || isLocal
		records = append(records, record{host: host, e: e})
	}
	var entries []CommandEntry
	for _, r := range records {
		if !local || strings.EqualFold(r.host, thisHost) {
			entries = append(entries, r.e)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Timestamp.Before(entries[j].Timestamp) })
	return entries
}

// mergeAtuin adds Atuin's history to data without counting a command
// twice. Atuin records the same commands the shells save, so:
//   - a timed shell command with an Atuin one within two seconds of it is
//     the same command, kept once
//   - untimed shell commands are matched to Atuin's from the latest back,
//     since a shell's history file holds its most recent commands, and
//     take Atuin's times
//   - what's left only Atuin knows about, and is listed as atuin
func mergeAtuin(data *ShellData, atuin []CommandEntry) {
	if len(atuin) == 0 {
		return
	}
	byCommand := make(map[string][]int)
	for i, e := range atuin {
		byCommand[e.Command] = append(byCommand[e.Command], i)
	}
	used := make([]bool, len(atuin))

	// Timed commands first, so they claim their own matches
	for _, shell := range SortedShells(*data) {
		for _, e := range data.Histories[shell] {
			if e.Timestamp.IsZero() {
				continue
			}
			for _, i := range byCommand[e.Command] {
				if d := atuin[i].Timestamp.Sub(e.Timestamp); !used[i] && d <= 2*time.Second && d >= -2*time.Second {
					used[i] = true
					break
				}
			}
		}
	}
	for _, shell := range SortedShells(*data) {
		// Atuin only sees this system's shells, not "bash (WSL)" and the like
		if strings.Contains(shell, " (") {
			continue
		}
		history := data.Histories[shell]
		for j := len(history) - 1; j >= 0; j-- {
			if !history[j].Timestamp.IsZero() {
				continue
			}
			matches := byCommand[history[j].Command]
			for k := len(matches) - 1; k >= 0; k-- {
				if i := matches[k]; !used[i] {
					used[i] = true
					history[j].Timestamp = atuin[i].Timestamp
					break
				}
			}
		}
	}

	var rest []CommandEntry
	for i, e := range atuin {
		if !used[i] {
			rest = append(rest, e)
		}
	}
	if len(rest) > 0 {
		data.Histories[AtuinLabel] = append(data.Histories[AtuinLabel], rest...)
	}
}
