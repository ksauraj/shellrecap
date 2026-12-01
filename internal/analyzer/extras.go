// internal/analyzer/extras.go
package analyzer

import (
	"sort"
	"strings"
	"time"
)

// YearTotals sums up a year, for comparing with the one before
type YearTotals struct {
	Year       int
	Commands   int
	ActiveDays int
	TopProgram string
}

// minLastYear is how many timestamped commands the year before needs for
// a comparison to mean something
const minLastYear = 200

// lastYear sums up the year before year, or returns nil when there isn't
// enough timestamped history from it
func lastYear(all []CommandEntry, year int) *YearTotals {
	totals := YearTotals{Year: year - 1}
	days := make(map[string]bool)
	programs := make(map[string]int)
	for _, e := range all {
		if e.Timestamp.IsZero() || e.Timestamp.Year() != year-1 {
			continue
		}
		totals.Commands++
		days[e.Timestamp.Local().Format("2006-01-02")] = true
		if e.Program != "" {
			programs[e.Program]++
		}
	}
	if totals.Commands < minLastYear {
		return nil
	}
	totals.ActiveDays = len(days)
	if top := SortedCounts(programs); len(top) > 0 {
		totals.TopProgram = top[0].Name
	}
	return &totals
}

// AliasIdea is a command typed often enough that an alias would pay off
type AliasIdea struct {
	Command string // like "git status", never with arguments
	Alias   string // the alias to type instead
	Count   int    // times it was typed out
	Saved   int    // keystrokes the alias would have saved
	// Existing is set when the alias already exists and just isn't used
	Existing bool
}

// minAliasUses is how often a command is typed before it's worth an alias
const minAliasUses = 25

// suggestAliases finds the commands typed out most, a program and its
// subcommand like "git status", that an alias would shorten. Commands
// that already have an alias are suggested with it, as a reminder.
func suggestAliases(entries []CommandEntry, data ShellData) []AliasIdea {
	existing := make(map[string]string) // command -> alias
	taken := make(map[string]bool)
	for _, config := range data.ShellConfigs {
		for alias, command := range config.Aliases {
			taken[alias] = true
			command = strings.TrimSpace(command)
			if prev, ok := existing[command]; !ok || alias < prev {
				existing[command] = alias
			}
		}
	}

	typed := make(map[string]int)
	for _, e := range entries {
		sub := Subcommand(e)
		if sub == "" || !PublicName(e.Program) || !PublicName(sub) || ownSubcommands[e.Program] {
			continue
		}
		// Only commands typed with the program first, since an alias
		// can't stand in for "sudo git" or "FOO=1 git"
		fields := strings.Fields(e.Command)
		if len(fields) < 2 || fields[0] != e.Program || fields[1] != sub {
			continue
		}
		typed[e.Program+" "+sub]++
	}

	var ideas []AliasIdea
	used := make(map[string]bool)
	for _, c := range SortedCounts(typed) {
		if c.Count < minAliasUses {
			break
		}
		idea := AliasIdea{Command: c.Name, Count: c.Count}
		if alias, ok := existing[c.Name]; ok {
			// An alias of your own is only shown when its name is safe to
			if !PublicName(alias) {
				continue
			}
			idea.Alias, idea.Existing = alias, true
		} else {
			idea.Alias = aliasFor(c.Name, func(name string) bool {
				return taken[name] || used[name] || shellBuiltins[name] || data.isReal(name)
			})
		}
		if idea.Alias == "" || len(idea.Alias) >= len(c.Name) {
			continue
		}
		used[idea.Alias] = true
		idea.Saved = c.Count * (len(c.Name) - len(idea.Alias))
		ideas = append(ideas, idea)
	}
	sort.SliceStable(ideas, func(i, j int) bool { return ideas[i].Saved > ideas[j].Saved })
	if len(ideas) > 3 {
		ideas = ideas[:3]
	}
	return ideas
}

// aliasFor makes up a short alias for a command, like gs for git status,
// that isn't already a program or alias
func aliasFor(command string, taken func(string) bool) string {
	words := strings.Fields(command)
	if len(words) != 2 {
		return ""
	}
	program, sub := words[0], words[1]
	candidates := []string{
		program[:1] + sub[:1],
		program[:1] + sub[:minInt(2, len(sub))],
		program[:minInt(2, len(program))] + sub[:1],
		program[:1] + sub[:minInt(3, len(sub))],
	}
	for _, c := range candidates {
		if len(c) >= 2 && !taken(c) {
			return c
		}
	}
	return ""
}

// Badge is something the year earned, with why
type Badge struct {
	Name string
	Why  string
}

// badges are the badges the stats earn, the rarest first
func badges(s WrappedStats) []Badge {
	if s.TotalCommands == 0 {
		return nil
	}
	share := func(n int) float64 { return float64(n) / float64(s.TotalCommands) }
	var earned []Badge
	earn := func(ok bool, name, why string) {
		if ok {
			earned = append(earned, Badge{name, why})
		}
	}

	night, morning := 0, 0
	for h, c := range s.HourCounts {
		if h >= 22 || h < 4 {
			night += c
		}
		if h >= 5 && h < 9 {
			morning += c
		}
	}
	weekend := s.WeekdayCounts[time.Saturday] + s.WeekdayCounts[time.Sunday]
	languages := 0
	for _, l := range s.Languages {
		if l.Count >= 10 {
			languages++
		}
	}

	if s.HasTimes {
		earn(s.LongestStreak >= 30, "Unbreakable", "a streak of 30+ days")
		earn(s.ActiveDays >= 200, "Centurion", "200+ active days")
		earn(s.BusiestDayCount >= 300, "Marathoner", "300+ commands in a day")
		earn(share(night) >= 0.2, "Night Owl", "a fifth of it after 10pm")
		earn(share(morning) >= 0.15, "Early Bird", "typing before 9am")
		earn(share(weekend) >= 0.25, "Weekend Warrior", "a quarter on weekends")
	}
	earn(languages >= 4, "Polyglot", "4+ languages")
	earn(s.GitCommands >= 1000, "Git Gud", "1,000+ git commands")
	earn(share(s.PipeCommands) >= 0.1, "Plumber", "1 in 10 commands piped")
	earn(share(s.SudoCommands) >= 0.05, "Root Access", "sudo on 1 in 20")
	earn(s.ClearCommands >= 300, "Clean Slate", "300+ clears")
	earn(s.TotalTypos >= 50, "Fat Fingers", "50+ typos")
	earn(len(s.NewPrograms) >= 5, "Explorer", "5+ new tools")
	if len(earned) > 6 {
		earned = earned[:6]
	}
	return earned
}
