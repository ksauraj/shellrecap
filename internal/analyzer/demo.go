// internal/analyzer/demo.go
package analyzer

import (
	"math/rand"
	"sort"
	"time"
)

// demoCommand is a command the demo's made-up developer runs, and how
// often relative to the others
type demoCommand struct {
	command string
	weight  int
	// since is the month (1-12) of the recap year the command is first
	// run, for tools picked up during the year; 0 for the old favourites
	since int
}

var demoCommands = []demoCommand{
	{"git status", 90, 0}, {"git add -A", 45, 0}, {"git commit -m \"wip\"", 40, 0}, {"git push", 30, 0},
	{"git pull --rebase", 22, 0}, {"git checkout -b feature", 12, 0}, {"git log --oneline", 14, 0},
	{"git diff", 25, 0}, {"git rebase -i HEAD~3", 5, 0}, {"git stash", 6, 0},
	{"cd ..", 60, 0}, {"cd api", 35, 0}, {"ls -la", 55, 0}, {"cat README.md", 12, 0}, {"clear", 18, 0},
	{"nvim main.go", 40, 0}, {"code .", 8, 0},
	{"go test ./...", 35, 0}, {"go build ./...", 22, 0}, {"go run .", 15, 0}, {"go mod tidy", 6, 0},
	{"docker compose up -d", 16, 0}, {"docker ps", 14, 0}, {"docker build -t api .", 8, 0},
	{"kubectl get pods", 18, 0}, {"kubectl logs -f api", 9, 0}, {"kubectl apply -f deploy.yaml", 5, 0},
	{"npm install", 10, 0}, {"npm run dev", 14, 0}, {"npm test", 7, 0},
	{"make test", 12, 0}, {"ssh staging", 10, 0}, {"curl -s localhost:8080/health | jq .", 11, 0},
	{"grep -rn TODO .", 8, 0}, {"python3 -m venv .venv", 3, 0}, {"terraform plan", 6, 0},
	{"htop", 4, 0}, {"sudo apt update", 4, 0},
	// Picked up during the year
	{"cargo build", 10, 3}, {"cargo test", 7, 3}, {"bun run dev", 9, 6}, {"gh pr create", 6, 2},
	{"zoxide query api", 3, 9},
	// Typos
	{"gti status", 2, 0}, {"claer", 1, 0}, {"pythoon3 app.py", 1, 0},
}

// demoTypos are the demo's typos, which don't exist as programs
var demoTypos = toSet("gti", "claer", "pythoon3")

// Demo is a made-up year of history for trying shellrecap without one, and
// for screenshots that show nobody's real commands. It's the same every
// time for the same day, with the recap year's history up to now.
func Demo(now time.Time) ShellData {
	r := rand.New(rand.NewSource(2026))
	year := RecapYear(now)
	start := time.Date(year-1, time.January, 1, 0, 0, 0, 0, time.Local)
	end := time.Date(year, time.December, 31, 23, 59, 0, 0, time.Local)
	if now.Before(end) {
		end = now
	}

	// Busy in the late morning and the afternoon, quieter in the evening,
	// with the odd late night
	hourWeights := [24]int{2, 1, 0, 0, 0, 0, 0, 1, 3, 6, 9, 10, 6, 7, 9, 10, 9, 7, 4, 3, 4, 4, 3, 2}
	pickHour := func() int {
		total := 0
		for _, w := range hourWeights {
			total += w
		}
		n := r.Intn(total)
		for h, w := range hourWeights {
			if n < w {
				return h
			}
			n -= w
		}
		return 12
	}

	data := InitShellData()
	known := make(map[string]bool)
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		weekend := day.Weekday() == time.Saturday || day.Weekday() == time.Sunday
		// A holiday break, and weekends mostly off
		if (day.Month() == time.December && day.Day() > 22) || (weekend && r.Intn(10) < 7) || r.Intn(10) == 0 {
			continue
		}
		var available []demoCommand
		total := 0
		for _, c := range demoCommands {
			if c.since == 0 || (day.Year() == year && int(day.Month()) >= c.since) {
				available = append(available, c)
				total += c.weight
			}
		}
		// Busier in the spring and early summer, with a crunch in July
		count := 15 + r.Intn(30)
		switch day.Month() {
		case time.March, time.April, time.May, time.June:
			count += 10
		case time.July:
			count += 25
		}
		if weekend {
			count /= 3
		}
		// A little quieter the year before, for the comparison
		if day.Year() < year {
			count = count * 4 / 5
		}
		for i := 0; i < count; i++ {
			n := r.Intn(total)
			var c demoCommand
			for _, c = range available {
				if n < c.weight {
					break
				}
				n -= c.weight
			}
			at := time.Date(day.Year(), day.Month(), day.Day(), pickHour(), r.Intn(60), r.Intn(60), 0, time.Local)
			if at.After(end) {
				continue
			}
			shell := "zsh"
			if r.Intn(5) == 0 {
				shell = "bash"
			}
			entry := CommandEntry{Command: c.command, Program: ProgramName(c.command), Timestamp: at}
			entry.Categories = categorizeCommand(entry.Program)
			data.Histories[shell] = append(data.Histories[shell], entry)
			if !demoTypos[entry.Program] {
				known[entry.Program] = true
			}
		}
	}
	for shell := range data.Histories {
		history := data.Histories[shell]
		sort.SliceStable(history, func(i, j int) bool { return history[i].Timestamp.Before(history[j].Timestamp) })
	}
	data.KnownPrograms = known
	data.ShellConfigs["zsh"] = ShellConfig{
		ConfigFiles: map[string]ConfigInfo{},
		Aliases:     map[string]string{"gs": "git status", "k": "kubectl"},
		Environment: map[string]string{"EDITOR": "nvim"},
		Plugins:     []PluginInfo{{Name: "git"}, {Name: "zsh-autosuggestions"}},
	}
	return Analyze(data)
}
