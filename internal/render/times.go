// internal/render/times.go
package render

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ksauraj/shellrecap/internal/theme"
)

// TimesPanel is what the panel that turns on command times shows
type TimesPanel struct {
	Changes []TimesChange
	// Pending is set when there are lines to add, and Done once they are
	Pending, Done bool
	Message       string
	Failed        bool
}

// TimesChange is one shell in the panel
type TimesChange struct {
	Shell  string
	File   string   // the file lines are added to, shortened with ~
	Lines  []string // the lines added, as they'll appear in the file
	Manual string
}

// RenderTimesPanel renders the panel that turns on command times
func RenderTimesPanel(p TimesPanel, width int) string {
	spec := cardSpec{title: "Save command times", accent: theme.SandAccent, wide: true, body: func(inner int) []string {
		var lines []string
		if len(p.Changes) == 0 {
			lines = append(lines, wrapped("Every shell shellrecap found already saves when each command ran.", inner-1)...)
			return append(lines, "", keyHints([2]string{"esc", "close"}))
		}
		lines = append(lines, wrapped("The Recap's year, your hours, the heatmap and your streaks come from when each "+
			"command ran. Some of your history doesn't say, so it only counts toward the totals. "+
			"These shells can start saving it, and keeping a year of history:", inner-1)...)
		code := lipgloss.NewStyle().Foreground(theme.Sand)
		for _, c := range p.Changes {
			lines = append(lines, "", theme.Bold.Render(c.Shell))
			if c.File != "" {
				lines = append(lines, theme.Dim.Render("  add to "+c.File+":"))
				for _, l := range c.Lines {
					lines = append(lines, "    "+code.Render(l))
				}
			}
			if c.Manual != "" {
				for _, l := range wrapped(c.Manual, inner-3) {
					lines = append(lines, "  "+l)
				}
			}
		}
		if p.Message != "" {
			style := lipgloss.NewStyle().Foreground(theme.Sage)
			if p.Failed {
				style = lipgloss.NewStyle().Foreground(theme.Rose)
			}
			lines = append(lines, "")
			for _, l := range strings.Split(lipgloss.NewStyle().Width(inner-1).Render(p.Message), "\n") {
				lines = append(lines, style.Render(l))
			}
		}
		lines = append(lines, "")
		if p.Pending && !p.Done {
			lines = append(lines, theme.Faint.Render("Nothing else in those files is changed. The lines are marked as shellrecap's."), "",
				keyHints([2]string{"y", "add them"}, [2]string{"esc", "not now"}))
		} else {
			lines = append(lines, keyHints([2]string{"esc", "close"}))
		}
		return lines
	}}
	return grid([]cardSpec{spec}, minInt(width, 100))
}
