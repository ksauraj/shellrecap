// internal/models/times.go
package models

import (
	"runtime"

	"github.com/ksauraj/shellrecap/internal/histsetup"
	"github.com/ksauraj/shellrecap/internal/render"
	"github.com/ksauraj/shellrecap/internal/share"
)

// timesState is the panel opened with T, which turns on command times in
// the shells whose history doesn't have them
type timesState struct {
	open    bool
	changes []histsetup.Change
	done    bool
	message string
	failed  bool
}

// Planning and applying the changes, swapped out in tests
var (
	planTimes = func(shells []string) []histsetup.Change {
		return histsetup.Plan(histsetup.ThisSystem(runtime.GOOS), shells)
	}
	applyTimes = histsetup.Apply
)

func (m *Model) openTimes() {
	m.times = timesState{open: true, changes: planTimes(m.wrappedStats.UntimedShells)}
	m.syncContent()
	m.viewport.GotoTop()
}

// handleTimesKey handles keys while the times panel is open. Nothing is
// written until y is pressed.
func (m Model) handleTimesKey(key string) Model {
	switch key {
	case "esc", "T":
		m.times.open = false
	case "y", "enter":
		if m.times.done || !histsetup.Pending(m.times.changes) {
			break
		}
		for _, c := range m.times.changes {
			if err := applyTimes(c); err != nil {
				m.logger.Printf("Error adding history settings to %s: %v", c.File, err)
				m.times.message, m.times.failed = "Couldn't add them to "+share.HomePath(c.File)+". "+logHint(), true
				m.syncContent()
				return m
			}
		}
		m.times.done = true
		m.times.message, m.times.failed = "Added. Open a new terminal: from now on each command is saved with its "+
			"time, and next year's Recap will have your hours, heatmap and streaks.", false
	}
	m.syncContent()
	return m
}

// timesPanel describes the times panel for rendering
func (m Model) timesPanel() render.TimesPanel {
	panel := render.TimesPanel{Pending: histsetup.Pending(m.times.changes), Done: m.times.done,
		Message: m.times.message, Failed: m.times.failed}
	for _, c := range m.times.changes {
		panel.Changes = append(panel.Changes, render.TimesChange{Shell: c.Shell, File: share.HomePath(c.File),
			Lines: c.Lines, Manual: c.Manual})
	}
	return panel
}
