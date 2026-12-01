// internal/render/poster.go
package render

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ksauraj/shellrecap/internal/analyzer"
	"github.com/ksauraj/shellrecap/internal/theme"
)

// bigDigits spell numbers in the figlet "small" font, like the splash banner
var bigDigits = map[rune][]string{
	'0': {`  __  `, ` /  \ `, `| () |`, ` \__/ `, `      `},
	'1': {` _ `, `/ |`, `| |`, `|_|`, `   `},
	'2': {` ___ `, `|_  )`, ` / / `, `/___|`, `     `},
	'3': {` ____`, `|__ /`, ` |_ \`, `|___/`, `     `},
	'4': {` _ _  `, `| | | `, `|_  _|`, `  |_| `, `      `},
	'5': {` ___ `, `| __|`, `|__ \`, `|___/`, `     `},
	'6': {`  __ `, ` / / `, `/ _ \`, `\___/`, `     `},
	'7': {` ____ `, `|__  |`, `  / / `, ` /_/  `, `      `},
	'8': {` ___ `, `( _ )`, `/ _ \`, `\___/`, `     `},
	'9': {` ___ `, `/ _ \`, `\_, /`, ` /_/ `, `     `},
	',': {`   `, `   `, ` _ `, `( )`, `|/ `},
}

// bigNumber renders n as big ASCII art digits
func bigNumber(n int) []string {
	rows := make([]string, 5)
	for _, ch := range formatInt(n) {
		glyph, ok := bigDigits[ch]
		if !ok {
			continue
		}
		for i := range rows {
			rows[i] += glyph[i]
		}
	}
	return rows
}

// PosterCols is the width of the summary poster, in terminal columns, and
// PosterWideCols the width of the one for landscape pictures
const (
	PosterCols     = 60
	PosterWideCols = 100
	// posterHeroCols is the width of the wide poster's left column, which
	// holds the big number and the persona
	posterHeroCols = 40
)

// RenderPoster renders a one-image summary of the year for sharing.
// persona is the AI-written persona title, or "" to use the built-in one.
func RenderPoster(s analyzer.WrappedStats, persona string) string {
	p := newPoster(s, persona, (PosterCols-2)/2)
	lines := append(p.header(PosterCols), "")
	lines = append(lines, p.number...)
	lines = append(lines, theme.Dim.Render(strings.Join(p.period, " · ")), "")
	lines = append(lines, theme.Dim.Render("Persona  ")+p.persona, "")
	lines = append(lines, p.cards...)
	lines = append(lines, "", posterCredit())
	return strings.Join(lines, "\n")
}

// RenderPosterWide is the poster for landscape pictures: the big number
// and the persona on the left, the cards on the right
func RenderPosterWide(s analyzer.WrappedStats, persona string) string {
	p := newPoster(s, persona, (PosterWideCols-posterHeroCols-4)/2)
	hero := append([]string{}, p.number...)
	for _, part := range p.period {
		hero = append(hero, theme.Dim.Render(part))
	}
	hero = append(hero, "", theme.Dim.Render("Persona"),
		lipgloss.NewStyle().Width(posterHeroCols).Render(p.persona))
	left := lipgloss.Place(posterHeroCols, len(p.cards), lipgloss.Left, lipgloss.Center, strings.Join(hero, "\n"))
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", strings.Join(p.cards, "\n"))

	lines := append(p.header(PosterWideCols), "", body, "", posterCredit())
	return strings.Join(lines, "\n")
}

func posterCredit() string {
	return theme.Faint.Render("github.com/ksauraj/shellrecap · #shellrecap")
}

// poster holds the parts both poster layouts are made of
type poster struct {
	year    string
	number  []string // the command count in big digits
	period  []string // what the number counts, then the active days
	persona string
	cards   []string // the four cards, two a row
}

// header is the brand on the left and the year on the right
func (p poster) header(cols int) []string {
	brand := lipgloss.NewStyle().Bold(true).Foreground(theme.MauveAccent.Color).Render(">_ shellrecap")
	gap := cols - lipgloss.Width(brand) - lipgloss.Width(p.year)
	return []string{brand + strings.Repeat(" ", maxInt(gap, 1)) + p.year}
}

// newPoster works out the poster's parts, with cards half columns wide
func newPoster(s analyzer.WrappedStats, persona string, half int) poster {
	accent := theme.MauveAccent
	strong := lipgloss.NewStyle().Bold(true).Foreground(accent.Color)
	full := Anim{Progress: 1}

	p := poster{year: strong.Render(fmt.Sprint(s.Year))}
	if s.AllTime {
		p.year = strong.Render("all time")
	}

	for i, row := range bigNumber(s.TotalCommands) {
		// Lighter towards the top, like the bars
		p.number = append(p.number, lipgloss.NewStyle().Bold(true).Foreground(accent.Tone.Color(1-float64(i)*0.12)).Render(row))
	}
	p.period = []string{fmt.Sprintf("commands in %d", s.Year)}
	if s.AllTime {
		p.period = []string{"commands in my shell history"}
	}
	if s.HasTimes {
		p.period = append(p.period, fmt.Sprintf("%d active days", s.ActiveDays))
	}

	if persona == "" {
		persona, _ = s.Persona()
	}
	p.persona = lipgloss.NewStyle().Bold(true).Foreground(theme.Text).Render(persona)

	inner := cardInner(half)

	// Top commands next to the time of day
	top := analyzer.TopN(s.TopPrograms, 5)
	topLines := countRows(top, newBarLayout(inner, top), theme.RoseAccent.Tone, full)
	var whenTitle string
	var whenLines []string
	if s.HasTimes {
		whenTitle = "When I code"
		whenLines = append(hourChart(s.HourCounts, inner, 4, theme.SandAccent.Tone, full),
			theme.Dim.Render(fmt.Sprintf("peak %02d:00 · %ss", s.BusiestHour(), s.BusiestWeekday())))
	} else {
		whenTitle = "My stack"
		langs := analyzer.TopN(s.Languages, 5)
		whenLines = countRows(langs, newBarLayout(inner, langs), theme.SandAccent.Tone, full)
	}
	p.cards = append(p.cards, posterRow(half,
		posterCard{"Top commands", theme.RoseAccent, topLines},
		posterCard{whenTitle, theme.SandAccent, whenLines},
	)...)

	// A typo to laugh at next to what's new
	typoLines := []string{theme.Normal.Render("Zero typos."), theme.Dim.Render("Suspiciously perfect.")}
	if len(s.Typos) > 0 {
		t := s.Typos[0]
		typoLines = []string{
			lipgloss.NewStyle().Bold(true).Foreground(theme.Clay).Render(fmt.Sprintf("%q", t.Typed)) +
				theme.Faint.Render(" → ") + theme.Normal.Render(t.Meant),
			theme.Dim.Render(fmt.Sprintf("%d typos caught all year", s.TotalTypos)),
		}
	}
	newTitle, newLines := "New this year", []string{}
	for _, prog := range analyzer.TopN(s.NewPrograms, 3) {
		newLines = append(newLines, theme.Normal.Render(prog.Name)+theme.Faint.Render(fmt.Sprintf(" · %d runs", prog.Count)))
	}
	if len(newLines) == 0 {
		newTitle = "Power moves"
		newLines = []string{
			theme.Normal.Render(fmt.Sprintf("%d sudo", s.SudoCommands)),
			theme.Normal.Render(fmt.Sprintf("%d pipes", s.PipeCommands)),
		}
	}
	p.cards = append(p.cards, posterRow(half,
		posterCard{"Typo of the year", theme.ClayAccent, typoLines},
		posterCard{newTitle, theme.SageAccent, newLines},
	)...)
	return p
}

type posterCard struct {
	title  string
	accent theme.Accent
	lines  []string
}

// posterRow puts two cards, each half columns wide, side by side at the
// same height
func posterRow(half int, left, right posterCard) []string {
	height := maxInt(len(left.lines), len(right.lines))
	row := lipgloss.JoinHorizontal(lipgloss.Top,
		card(left.title, left.accent, left.lines, half, height), "  ",
		card(right.title, right.accent, right.lines, half, height))
	return strings.Split(row, "\n")
}
