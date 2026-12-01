// internal/share/stats.go
package share

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ksauraj/shellrecap/internal/analyzer"
	"github.com/ksauraj/shellrecap/internal/config"
)

// Count is a name and how often it came up, in the stats JSON
type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Stats is the Recap as data, for `shellrecap stats --json`. It holds
// what the images show and no more: names that could be private and
// hidden programs are left out, the same as in the images.
type Stats struct {
	Year           int     `json:"year"`
	AllTime        bool    `json:"all_time"`
	Commands       int     `json:"commands"`
	UniqueCommands int     `json:"unique_commands"`
	Programs       int     `json:"programs"`
	Shells         []Count `json:"shells"`
	TopPrograms    []Count `json:"top_programs"`
	GitCommands    int     `json:"git_commands"`
	GitSubcommands []Count `json:"git_subcommands"`
	Languages      []Count `json:"languages"`
	DevOps         []Count `json:"devops"`
	Editors        []Count `json:"editors"`
	NewPrograms    []Count `json:"new_programs"`
	// The rest need timestamps, and are left out without them
	ActiveDays     int       `json:"active_days,omitempty"`
	LongestStreak  int       `json:"longest_streak,omitempty"`
	BusiestDay     *DayCount `json:"busiest_day,omitempty"`
	BusiestHour    *int      `json:"busiest_hour,omitempty"`
	BusiestWeekday string    `json:"busiest_weekday,omitempty"`
	Hours          []int     `json:"hours,omitempty"`
	Weekdays       []int     `json:"weekdays,omitempty"` // from Sunday
	Months         []int     `json:"months,omitempty"`
	Sudo           int       `json:"sudo"`
	Pipes          int       `json:"pipes"`
	Clears         int       `json:"clears"`
	Typos          []Typo    `json:"typos"`
	TotalTypos     int       `json:"total_typos"`
	Persona        string    `json:"persona"`
	Badges         []Badge   `json:"badges"`
	AliasIdeas     []Alias   `json:"alias_ideas"`
	LastYear       *LastYear `json:"last_year,omitempty"`
}

// DayCount is a day and its commands
type DayCount struct {
	Date     string `json:"date"`
	Commands int    `json:"commands"`
}

// Typo is a mistyped program and what was meant
type Typo struct {
	Typed string `json:"typed"`
	Meant string `json:"meant"`
	Count int    `json:"count"`
}

// Badge is a badge the year earned
type Badge struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

// Alias is an alias that would save keystrokes
type Alias struct {
	Alias    string `json:"alias"`
	Command  string `json:"command"`
	Count    int    `json:"count"`
	Saved    int    `json:"keystrokes_saved"`
	Existing bool   `json:"existing"`
}

// LastYear sums up the year before
type LastYear struct {
	Year       int    `json:"year"`
	Commands   int    `json:"commands"`
	ActiveDays int    `json:"active_days"`
	TopProgram string `json:"top_program"`
}

func counts(in []analyzer.UsageCount) []Count {
	out := make([]Count, 0, len(in))
	for _, c := range in {
		out = append(out, Count{c.Name, c.Count})
	}
	return out
}

// NewStats turns the Recap's numbers into Stats
func NewStats(s analyzer.WrappedStats) Stats {
	persona, _ := s.Persona()
	out := Stats{
		Year: s.Year, AllTime: s.AllTime, Commands: s.TotalCommands, UniqueCommands: s.UniqueCommands,
		Programs: s.UniquePrograms, Shells: counts(s.Shells), TopPrograms: counts(s.TopPrograms),
		GitCommands: s.GitCommands, GitSubcommands: counts(s.TopGitSubcommands), Languages: counts(s.Languages),
		DevOps: counts(s.DevOps), Editors: counts(s.Editors), NewPrograms: counts(s.NewPrograms),
		Sudo: s.SudoCommands, Pipes: s.PipeCommands, Clears: s.ClearCommands, TotalTypos: s.TotalTypos,
		Persona: persona, Typos: []Typo{}, Badges: []Badge{}, AliasIdeas: []Alias{},
	}
	if s.HasTimes {
		hour := s.BusiestHour()
		out.ActiveDays, out.LongestStreak, out.BusiestHour = s.ActiveDays, s.LongestStreak, &hour
		out.BusiestWeekday = s.BusiestWeekday().String()
		out.BusiestDay = &DayCount{s.BusiestDay.Format("2006-01-02"), s.BusiestDayCount}
		out.Hours, out.Weekdays, out.Months = s.HourCounts[:], s.WeekdayCounts[:], s.MonthCounts[:]
	}
	for _, t := range s.Typos {
		out.Typos = append(out.Typos, Typo{t.Typed, t.Meant, t.Count})
	}
	for _, b := range s.Badges {
		out.Badges = append(out.Badges, Badge{b.Name, b.Why})
	}
	for _, a := range s.AliasIdeas {
		out.AliasIdeas = append(out.AliasIdeas, Alias{a.Alias, a.Command, a.Count, a.Saved, a.Existing})
	}
	if l := s.LastYear; l != nil {
		out.LastYear = &LastYear{l.Year, l.Commands, l.ActiveDays, l.TopProgram}
	}
	return out
}

// statsFlags are the flags of `shellrecap stats`
func statsFlags() (*flag.FlagSet, *bool, *int, *string, *bool) {
	flags := flag.NewFlagSet("stats", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print the stats as JSON")
	year := flags.Int("year", analyzer.RecapYear(time.Now()), "the year to recap")
	hide := flags.String("hide", strings.Join(config.Load().Share.Hide, ","),
		"programs to leave out, separated by commas, like kubectl,az")
	demo := flags.Bool("demo", false, "the stats of a made-up year instead of yours")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: shellrecap stats [flags]\n\n"+
			"Prints your Recap's numbers, as text or JSON. Like the images, they leave out\n"+
			"names that could be private and any programs you hide.\n\nFlags:\n")
		flags.PrintDefaults()
	}
	return flags, asJSON, year, hide, demo
}

// StatsFlags are the flags of `shellrecap stats`, for completions
func StatsFlags() *flag.FlagSet {
	flags, _, _, _, _ := statsFlags()
	return flags
}

// StatsCommand runs `shellrecap stats` and returns its exit code
func StatsCommand(args []string) int {
	flags, asJSON, year, hide, demo := statsFlags()
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if err := analyzer.ValidYear(*year, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "shellrecap stats:", err)
		return 2
	}
	var data analyzer.ShellData
	if *demo {
		data = analyzer.Demo(time.Now())
	} else {
		data = analyzer.AnalyzeShells().(analyzer.ShellData)
	}
	stats := NewStats(analyzer.ComputeWrapped(analyzer.ForSharing(data, config.ParseHide(*hide)), *year))
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(stats); err != nil {
			fmt.Fprintln(os.Stderr, "shellrecap stats:", err)
			return 1
		}
		return 0
	}
	stats.WriteText(os.Stdout)
	return 0
}

// WriteText prints the stats for reading
func (s Stats) WriteText(w io.Writer) {
	title := fmt.Sprintf("shellrecap %d", s.Year)
	if s.AllTime {
		title = "shellrecap, all of your history"
	}
	fmt.Fprintf(w, "%s\n\n", title)
	row := func(label, value string) { fmt.Fprintf(w, "  %-16s %s\n", label, value) }
	list := func(cs []Count) string {
		parts := make([]string, len(cs))
		for i, c := range cs {
			parts[i] = fmt.Sprintf("%s %s", c.Name, commas(c.Count))
		}
		return strings.Join(parts, ", ")
	}
	row("Commands", fmt.Sprintf("%s (%s unique, %s programs)", commas(s.Commands), commas(s.UniqueCommands), commas(s.Programs)))
	if s.BusiestHour != nil {
		row("Active days", fmt.Sprintf("%d, longest streak %d", s.ActiveDays, s.LongestStreak))
		row("Busiest", fmt.Sprintf("%02d:00, %ss, and %s with %s commands", *s.BusiestHour, s.BusiestWeekday,
			s.BusiestDay.Date, commas(s.BusiestDay.Commands)))
	}
	row("Shells", list(s.Shells))
	row("Top commands", list(s.TopPrograms))
	if s.GitCommands > 0 {
		row("Git", fmt.Sprintf("%s commands: %s", commas(s.GitCommands), list(s.GitSubcommands)))
	}
	for _, l := range []struct {
		label string
		cs    []Count
	}{{"Languages", s.Languages}, {"DevOps & cloud", s.DevOps}, {"Editors", s.Editors}, {"New this year", s.NewPrograms}} {
		if len(l.cs) > 0 {
			row(l.label, list(l.cs))
		}
	}
	if len(s.Typos) > 0 {
		var typos []string
		for _, t := range s.Typos {
			typos = append(typos, fmt.Sprintf("%s → %s (%d×)", t.Typed, t.Meant, t.Count))
		}
		row("Typos", fmt.Sprintf("%d: %s", s.TotalTypos, strings.Join(typos, ", ")))
	}
	if l := s.LastYear; l != nil {
		row(fmt.Sprint(l.Year), fmt.Sprintf("%s commands on %d days, #1 %s", commas(l.Commands), l.ActiveDays, l.TopProgram))
	}
	row("Persona", s.Persona)
	for i, b := range s.Badges {
		label := ""
		if i == 0 {
			label = "Badges"
		}
		row(label, fmt.Sprintf("%s: %s", b.Name, b.Why))
	}
	for i, a := range s.AliasIdeas {
		label := ""
		if i == 0 {
			label = "Alias ideas"
		}
		note := fmt.Sprintf("typed out %s×", commas(a.Count))
		if a.Existing {
			note = "you have it already, " + note
		}
		row(label, fmt.Sprintf("alias %s='%s'  (%s)", a.Alias, a.Command, note))
	}
}
