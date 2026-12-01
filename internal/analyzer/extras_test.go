package analyzer

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLastYear(t *testing.T) {
	data := InitShellData()
	for i := 0; i < 300; i++ {
		data.Histories["zsh"] = append(data.Histories["zsh"],
			CommandEntry{Command: "make", Program: "make", Timestamp: time.Date(2025, 5, 1+i%30, 9, 0, 0, 0, time.Local)},
			CommandEntry{Command: "go test", Program: "go", Timestamp: time.Date(2026, 5, 1+i%10, 9, 0, 0, 0, time.Local)})
	}
	stats := ComputeWrapped(Analyze(data), 2026)
	want := &YearTotals{Year: 2025, Commands: 300, ActiveDays: 30, TopProgram: "make"}
	if !reflect.DeepEqual(stats.LastYear, want) {
		t.Errorf("LastYear = %+v, want %+v", stats.LastYear, want)
	}
	// Too little of 2024 to compare with
	if s := ComputeWrapped(Analyze(data), 2025); s.LastYear != nil {
		t.Errorf("LastYear of 2025 = %+v, want none", s.LastYear)
	}
}

func TestAliasIdeas(t *testing.T) {
	data := InitShellData()
	add := func(cmd string, n int) {
		for i := 0; i < n; i++ {
			data.Histories["zsh"] = append(data.Histories["zsh"], CommandEntry{Command: cmd, Program: ProgramName(cmd)})
		}
	}
	add("git status", 100)
	add("git stash", 40)
	add("docker compose up -d", 60)
	add("kubectl get pods", 30)
	add("sudo kubectl get pods", 200) // not typed with the program first
	add("git push", 10)               // too rare
	data.ShellConfigs["zsh"] = ShellConfig{Aliases: map[string]string{"k": "kubectl", "kg": "kubectl get"}}
	data.KnownPrograms = map[string]bool{"git": true, "docker": true, "kubectl": true, "gs": true}

	ideas := ComputeWrapped(Analyze(data), 2026).AliasIdeas
	var got []string
	for _, idea := range ideas {
		got = append(got, idea.Command+"="+idea.Alias)
	}
	// gs is Ghostscript, so git status gets gst; kubectl get pods would
	// need kgp, but kubectl's subcommand is just get
	want := []string{"docker compose=dc", "git status=gst", "kubectl get=kg"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("alias ideas = %v, want %v", got, want)
	}
	for _, idea := range ideas {
		if idea.Command == "kubectl get" && !idea.Existing {
			t.Error("kubectl get already has the alias kg, which should be pointed out")
		}
	}
}

func TestAliasForAvoidsTakenNames(t *testing.T) {
	taken := map[string]bool{"gs": true, "gst": true}
	if got := aliasFor("git status", func(n string) bool { return taken[n] }); got != "gis" {
		t.Errorf("aliasFor = %q, want gis", got)
	}
}

func TestBadges(t *testing.T) {
	s := WrappedStats{TotalCommands: 1000, HasTimes: true, LongestStreak: 40, GitCommands: 1200, PipeCommands: 150}
	s.HourCounts[23] = 300
	var names []string
	for _, b := range badges(s) {
		names = append(names, b.Name)
	}
	if strings.Join(names, ",") != "Unbreakable,Night Owl,Git Gud,Plumber" {
		t.Errorf("badges = %v", names)
	}
	if badges(WrappedStats{}) != nil {
		t.Error("an empty year earned badges")
	}
}
