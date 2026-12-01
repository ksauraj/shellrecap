package completion

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testCommands() (Command, []Command) {
	app := flag.NewFlagSet("shellrecap", flag.ContinueOnError)
	app.String("theme", "", "color theme: auto, dark")
	app.Bool("demo", false, "show a made-up year")
	share := flag.NewFlagSet("share", flag.ContinueOnError)
	share.String("out", "", "folder to save the images in (default: Pictures)")
	share.String("shape", "", "picture shape: landscape, portrait")
	share.Bool("no-ai", false, "leave out the AI-written slides")
	return Command{Flags: app, Values: map[string][]string{"theme": {"auto", "dark"}}},
		[]Command{
			{Name: "share", About: "save your recap", Flags: share,
				Values: map[string][]string{"shape": {"landscape", "portrait"}}},
			{Name: "completion", About: "print tab completions", Args: Shells},
		}
}

func TestEveryFlagIsCompleted(t *testing.T) {
	root, subs := testCommands()
	for _, shell := range Shells {
		script, err := Script(shell, root, subs)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"theme", "demo", "share", "out", "shape", "no-ai", "landscape", "auto", "zsh"} {
			if !strings.Contains(script, want) {
				t.Errorf("%s script is missing %q", shell, want)
			}
		}
	}
	if _, err := Script("tcsh", root, subs); err == nil {
		t.Error("tcsh has no completions, but got no error")
	}
}

// The scripts parse in every shell that's installed here
func TestScriptsParse(t *testing.T) {
	root, subs := testCommands()
	check := map[string][]string{"bash": {"bash", "-n"}, "zsh": {"zsh", "-n"}, "fish": {"fish", "-n"}}
	for shell, cmd := range check {
		if _, err := exec.LookPath(cmd[0]); err != nil {
			continue
		}
		script, _ := Script(shell, root, subs)
		path := filepath.Join(t.TempDir(), "completion."+shell)
		if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(cmd[0], append(cmd[1:], path)...).CombinedOutput(); err != nil {
			t.Errorf("%s doesn't parse its script: %v\n%s", shell, err, out)
		}
	}
}

func TestShortUsage(t *testing.T) {
	if got := short(`AI provider: auto (Gemini, then "Groq") [x]`); got != "AI provider" {
		t.Errorf("short = %q", got)
	}
}
