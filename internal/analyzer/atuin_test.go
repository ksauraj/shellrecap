package analyzer

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func at(h, m, s int) time.Time { return time.Date(2026, 3, 4, h, m, s, 0, time.Local) }

func TestParseAtuin(t *testing.T) {
	out := "laptop:me\t2026-03-04 09:00:05\tgit status\x00" +
		"\nlaptop:me\t2026-03-04 09:01:00\tgit commit -m \"one\ttwo\"\x00" +
		"laptop:me\t2026-03-04T09:02:00+00:00\techo multi\nline\x00" +
		"laptop:me\tnot a time\tls\x00" +
		"server:me\t2026-03-04 09:02:30\tsystemctl restart api\x00" +
		"laptop:me\t2026-03-04 09:03:00\t   \x00"
	got := parseAtuin([]byte(out), "laptop")
	var commands []string
	for _, e := range got {
		commands = append(commands, e.Command)
	}
	want := []string{"git status", "git commit -m \"one\ttwo\"", "echo multi\nline"}
	if !reflect.DeepEqual(commands, want) {
		t.Errorf("commands = %q, want %q", commands, want)
	}
	if !got[0].Timestamp.Equal(at(9, 0, 5)) || got[0].Program != "git" {
		t.Errorf("first entry = %+v", got[0])
	}
	// When no command is from this host, as when Atuin names it
	// differently, nothing is left out
	if all := parseAtuin([]byte(out), "elsewhere"); len(all) != 4 {
		t.Errorf("with no command from this host, got %d commands, want all 4", len(all))
	}
}

func TestMergeAtuin(t *testing.T) {
	data := InitShellData()
	// zsh with times, bash without
	data.Histories["zsh"] = []CommandEntry{
		{Command: "make", Program: "make", Timestamp: at(9, 0, 0)},
		{Command: "make", Program: "make", Timestamp: at(9, 30, 0)},
	}
	data.Histories["bash"] = []CommandEntry{{Command: "ls", Program: "ls"}, {Command: "ls", Program: "ls"}}
	atuin := []CommandEntry{
		{Command: "make", Program: "make", Timestamp: at(9, 0, 1)},  // zsh's first make
		{Command: "ls", Program: "ls", Timestamp: at(8, 0, 0)},      // older than bash's file keeps
		{Command: "ls", Program: "ls", Timestamp: at(10, 0, 0)},     // bash's first ls
		{Command: "ls", Program: "ls", Timestamp: at(11, 0, 0)},     // bash's second ls
		{Command: "make", Program: "make", Timestamp: at(12, 0, 0)}, // only Atuin has it
	}
	mergeAtuin(&data, atuin)

	if n := len(data.Histories["zsh"]); n != 2 {
		t.Errorf("zsh has %d commands, want its own 2", n)
	}
	bash := data.Histories["bash"]
	if !bash[0].Timestamp.Equal(at(10, 0, 0)) || !bash[1].Timestamp.Equal(at(11, 0, 0)) {
		t.Errorf("bash took the times %v and %v, want Atuin's latest two", bash[0].Timestamp, bash[1].Timestamp)
	}
	var rest []time.Time
	for _, e := range data.Histories[AtuinLabel] {
		rest = append(rest, e.Timestamp)
	}
	if !reflect.DeepEqual(rest, []time.Time{at(8, 0, 0), at(12, 0, 0)}) {
		t.Errorf("only Atuin's = %v", rest)
	}
	if total := len(AllEntries(data)); total != 6 {
		t.Errorf("%d commands in all, want 6 with nothing counted twice", total)
	}
}

// readAtuin runs the atuin on PATH, and can be turned off
func TestReadAtuin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake atuin is a shell script")
	}
	dir := t.TempDir()
	// Like an Atuin without --timezone, which fails with it
	host, _ := os.Hostname()
	script := "#!/bin/sh\ncase \"$*\" in *--timezone*) exit 2;; esac\nprintf '" + host + ":me\\t2026-03-04 09:00:05\\tgit status\\000'\n"
	if err := os.WriteFile(filepath.Join(dir, "atuin"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("SHELLRECAP_NO_ATUIN", "")
	if got := readAtuin(); len(got) != 1 || got[0].Command != "git status" {
		t.Errorf("readAtuin = %+v", got)
	}
	t.Setenv("SHELLRECAP_NO_ATUIN", "1")
	if got := readAtuin(); got != nil {
		t.Errorf("with SHELLRECAP_NO_ATUIN, readAtuin = %+v", got)
	}
}
