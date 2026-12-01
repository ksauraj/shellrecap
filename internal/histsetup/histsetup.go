// internal/histsetup/histsetup.go

// Package histsetup turns on what the Recap needs from a shell's history:
// the time each command was run, and enough history kept to cover a year.
// It only ever appends a few clearly marked lines to a shell's own
// startup file, and only once the user has seen them and said yes.
package histsetup

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ksauraj/shellrecap/internal/analyzer"
)

// Marker starts every block of lines shellrecap adds, so it's clear where
// they came from and they're never added twice
const Marker = "# Added by shellrecap"

// Change is what setting up one shell takes
type Change struct {
	Shell string
	// File is the startup file the lines are appended to, and Lines what's
	// appended; both are empty when there's nothing shellrecap can do
	File  string
	Lines []string
	// Manual says what to do by hand instead, when shellrecap can't do it
	// or there's nothing to do
	Manual string
}

// System is what planning needs to know about this machine
type System struct {
	GOOS   string
	Home   string
	Getenv func(string) string
}

// ThisSystem describes the machine shellrecap runs on
func ThisSystem(goos string) System {
	home, _ := os.UserHomeDir()
	return System{GOOS: goos, Home: home, Getenv: os.Getenv}
}

// historySize is how many commands bash and zsh are told to keep, enough
// for a busy year. Their defaults, 500 for bash and 1,000 on macOS for
// zsh, last a few weeks.
const historySize = "50000"

// setting is a variable or option a block may need, with the line that
// sets it and how to tell it's set already
type setting struct {
	line    string
	present *regexp.Regexp
}

// assigns matches a line setting a variable, however it's declared
func assigns(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^\s*((export|declare|typeset|readonly|local|integer)\s+(-\w+\s+)*)?` + name + `=`)
}

// The sizes only ever go up: they're raised to historySize when they're
// lower, and left alone when they're larger or unlimited, wherever else
// they were set. Lowering one would cut the history file short and lose
// the oldest commands for good.
var (
	bashSettings = []setting{
		{"export HISTTIMEFORMAT='%F %T '", assigns("HISTTIMEFORMAT")},
		// Negative or non-numeric sizes mean unlimited to bash, and fail
		// the test, so they're kept
		{`[ "${HISTSIZE:-0}" -ge 0 ] 2>/dev/null && [ "${HISTSIZE:-0}" -lt ` + historySize + ` ] && HISTSIZE=` + historySize,
			assigns("HISTSIZE")},
		{`[ "${HISTFILESIZE:-0}" -ge 0 ] 2>/dev/null && [ "${HISTFILESIZE:-0}" -lt ` + historySize + ` ] && HISTFILESIZE=` + historySize,
			assigns("HISTFILESIZE")},
	}
	// zsh ignores case and underscores in option names
	zshSettings = []setting{
		{"setopt EXTENDED_HISTORY", regexp.MustCompile(`(?im)^\s*setopt\s.*\bextended_?history\b`)},
		{"(( HISTSIZE < " + historySize + " )) && HISTSIZE=" + historySize, assigns("HISTSIZE")},
		{"(( SAVEHIST < " + historySize + " )) && SAVEHIST=" + historySize, assigns("SAVEHIST")},
	}
)

// Plan works out what setting up each of the shells takes. shells are
// shell labels, like the Recap's UntimedShells; ones from another system,
// like "bash (WSL)", are left out.
func Plan(sys System, shells []string) []Change {
	var changes []Change
	for _, shell := range shells {
		switch shell {
		case "bash":
			// Terminal on macOS starts login shells, which read only the
			// first of .bash_profile, .bash_login and .profile: creating
			// .bash_profile next to a .profile would hide the .profile.
			// Elsewhere terminals read .bashrc.
			file := filepath.Join(sys.Home, ".bashrc")
			if sys.GOOS == "darwin" {
				file = filepath.Join(sys.Home, ".bash_profile")
				for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
					if _, err := os.Stat(filepath.Join(sys.Home, name)); err == nil {
						file = filepath.Join(sys.Home, name)
						break
					}
				}
			}
			changes = append(changes, plan(shell, file, bashSettings))
		case "zsh":
			dir := analyzer.ZshDir(sys.Home, sys.Getenv)
			if dir == "" {
				dir = sys.Home
			}
			changes = append(changes, plan(shell, filepath.Join(dir, ".zshrc"), zshSettings))
		case "cmd":
			changes = append(changes, Change{Shell: shell,
				Manual: "Run clink set history.time_stamp save in cmd. Clink then saves the time of each command."})
		case "powershell":
			changes = append(changes, Change{Shell: shell,
				Manual: "PowerShell's history doesn't save times, so it counts toward everything but the Recap's year."})
		case "nu":
			changes = append(changes, Change{Shell: shell,
				Manual: "Nushell's text history doesn't save times. Its sqlite history does, but shellrecap can't read it yet."})
		}
	}
	return changes
}

// plan is the lines to append to file for the settings it lacks
func plan(shell, file string, settings []setting) Change {
	change := Change{Shell: shell, File: file}
	content, _ := os.ReadFile(file)
	if strings.Contains(string(content), Marker) {
		change.File = ""
		change.Manual = fmt.Sprintf("shellrecap already set up %s. Open a new terminal for it to take effect.", file)
		return change
	}
	for _, s := range settings {
		if !s.present.Match(content) {
			change.Lines = append(change.Lines, s.line)
		}
	}
	if len(change.Lines) == 0 {
		change.File = ""
		change.Manual = fmt.Sprintf("%s already sets all of it. Open a new terminal for it to take effect.", file)
	}
	return change
}

// Block is the text Apply appends for a change
func (c Change) Block() string {
	return Marker + ": save when each command ran, for the yearly Recap\n" + strings.Join(c.Lines, "\n") + "\n"
}

// Apply appends a change's lines to its file. The file is only ever
// appended to, never rewritten, and created if it doesn't exist yet.
func Apply(c Change) error {
	if c.File == "" || len(c.Lines) == 0 {
		return nil
	}
	existing, err := os.ReadFile(c.File)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if strings.Contains(string(existing), Marker) {
		return nil
	}
	f, err := os.OpenFile(c.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	block := c.Block()
	switch {
	case len(existing) == 0:
	case strings.HasSuffix(string(existing), "\n"):
		block = "\n" + block
	default:
		block = "\n\n" + block
	}
	if _, err := f.WriteString(block); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Pending reports whether any change has lines to add
func Pending(changes []Change) bool {
	for _, c := range changes {
		if len(c.Lines) > 0 {
			return true
		}
	}
	return false
}
