package analyzer

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDemo(t *testing.T) {
	now := time.Date(2026, 11, 20, 18, 0, 0, 0, time.Local)
	data := Demo(now)
	if !reflect.DeepEqual(data.Histories, Demo(now).Histories) {
		t.Error("the demo isn't the same every time")
	}
	stats := ComputeWrapped(data, 2026)
	if stats.AllTime || !stats.HasTimes || stats.TotalCommands < 3000 {
		t.Fatalf("demo stats are thin: %d commands, all time %v", stats.TotalCommands, stats.AllTime)
	}
	if stats.TopPrograms[0].Name != "git" {
		t.Errorf("demo's top program is %s, want git", stats.TopPrograms[0].Name)
	}
	var typos []string
	for _, typo := range stats.Typos {
		typos = append(typos, typo.Typed+"→"+typo.Meant)
	}
	if !strings.Contains(strings.Join(typos, " "), "gti→git") {
		t.Errorf("demo typos = %v, want gti→git among them", typos)
	}
	var fresh []string
	for _, p := range stats.NewPrograms {
		fresh = append(fresh, p.Name)
	}
	if !strings.Contains(strings.Join(fresh, " "), "cargo") {
		t.Errorf("demo's new programs = %v, want cargo among them", fresh)
	}
	for _, e := range AllEntries(data) {
		if e.Timestamp.After(now) {
			t.Fatalf("demo has a command from the future: %v", e.Timestamp)
		}
	}
}

func TestForSharing(t *testing.T) {
	data := InitShellData()
	add := func(cmd string, n int) {
		for i := 0; i < n; i++ {
			data.Histories["zsh"] = append(data.Histories["zsh"], CommandEntry{Command: cmd, Program: ProgramName(cmd),
				Timestamp: time.Date(2026, 3, 1+i%20, 10, 0, 0, 0, time.Local)})
		}
	}
	add("git status", 30)
	add("kubectl get pods -n acme-prod", 20)
	add("./deploy-acme.sh --prod", 10)
	add("ghp_abcdefghijklmnopqrstuvwxyz0123", 1)
	add("sudo kubectl drain node-1 | tee log", 2)
	add("make deploy-acme-prod", 30)
	shared := ForSharing(Analyze(data), []string{"KUBECTL"})

	stats := ComputeWrapped(shared, 2026)
	all := ComputeWrapped(Analyze(data), 2026)
	if stats.TotalCommands != 93 || stats.UniqueCommands != all.UniqueCommands ||
		stats.SudoCommands != all.SudoCommands || stats.PipeCommands != all.PipeCommands || stats.SudoCommands != 2 {
		t.Errorf("shared stats = %d total, %d unique, %d sudo, %d pipes; want everything still counted like %d, %d, %d, %d",
			stats.TotalCommands, stats.UniqueCommands, stats.SudoCommands, stats.PipeCommands,
			all.TotalCommands, all.UniqueCommands, all.SudoCommands, all.PipeCommands)
	}
	for _, p := range stats.TopPrograms {
		if p.Name != "git" && p.Name != "make" {
			t.Errorf("%q is listed, but it's hidden or private", p.Name)
		}
	}
	text := strings.Join(shared.Insights.WorkPatterns.CommonWorkflows, " ") + stats.Summary() +
		strings.Join(shared.Insights.TechnicalProfile.TechStack, " ")
	for _, idea := range stats.AliasIdeas {
		text += idea.Command + idea.Alias
	}
	for _, leak := range []string{"kubectl", "acme", "deploy", "ghp_"} {
		if strings.Contains(strings.ToLower(text), leak) {
			t.Errorf("%q leaked into what's shared: %s", leak, text)
		}
	}
	// The app's own data is untouched
	if data.Histories["zsh"][30].Program != "kubectl" {
		t.Error("ForSharing changed the data it was given")
	}
}
