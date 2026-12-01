package histsetup

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func system(t *testing.T, goos string, env map[string]string) System {
	t.Helper()
	return System{GOOS: goos, Home: t.TempDir(), Getenv: func(name string) string { return env[name] }}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPlanAddsOnlyWhatsMissing(t *testing.T) {
	sys := system(t, "darwin", nil)
	// Someone who keeps all their history must keep it all
	write(t, filepath.Join(sys.Home, ".zshrc"), "export ZSH=x\nHISTSIZE=-1\n# SAVEHIST=10\n")
	changes := Plan(sys, []string{"zsh", "bash", "bash (WSL)", "powershell"})
	if len(changes) != 3 {
		t.Fatalf("got %d changes, want zsh, bash and the PowerShell note: %+v", len(changes), changes)
	}
	zsh := changes[0]
	if zsh.File != filepath.Join(sys.Home, ".zshrc") ||
		!reflect.DeepEqual(zsh.Lines, []string{"setopt EXTENDED_HISTORY", "(( SAVEHIST < 50000 )) && SAVEHIST=50000"}) {
		t.Errorf("zsh change = %+v", zsh)
	}
	if bash := changes[1]; bash.File != filepath.Join(sys.Home, ".bash_profile") || len(bash.Lines) != 3 {
		t.Errorf("bash on macOS = %+v, want all three lines in .bash_profile", bash)
	}
	if ps := changes[2]; ps.File != "" || ps.Manual == "" {
		t.Errorf("PowerShell = %+v, want only a note", ps)
	}
	if !Pending(changes) {
		t.Error("Pending is false with lines to add")
	}
}

func TestPlanFollowsZDOTDIR(t *testing.T) {
	sys := system(t, "linux", nil)
	write(t, filepath.Join(sys.Home, ".zshenv"), `export ZDOTDIR="$HOME/.config/zsh"`+"\n")
	write(t, filepath.Join(sys.Home, ".config", "zsh", ".zshrc"), "setopt extendedhistory share_history\n")
	zsh := Plan(sys, []string{"zsh"})[0]
	if zsh.File != filepath.Join(sys.Home, ".config", "zsh", ".zshrc") ||
		!reflect.DeepEqual(zsh.Lines, []string{"(( HISTSIZE < 50000 )) && HISTSIZE=50000",
			"(( SAVEHIST < 50000 )) && SAVEHIST=50000"}) {
		t.Errorf("zsh with ZDOTDIR = %+v", zsh)
	}
}

func TestApplyAppendsOnce(t *testing.T) {
	sys := system(t, "linux", nil)
	rc := filepath.Join(sys.Home, ".bashrc")
	write(t, rc, "alias ll='ls -l'") // no newline at the end
	change := Plan(sys, []string{"bash"})[0]
	if err := Apply(change); err != nil {
		t.Fatal(err)
	}
	if err := Apply(change); err != nil {
		t.Fatal(err)
	}
	got := read(t, rc)
	want := "alias ll='ls -l'\n\n" + Marker + ": save when each command ran, for the yearly Recap\n" +
		"export HISTTIMEFORMAT='%F %T '\n" + bashSettings[1].line + "\n" + bashSettings[2].line + "\n"
	if got != want {
		t.Errorf(".bashrc =\n%s\nwant\n%s", got, want)
	}
	// Planned again, there's nothing left to do
	if again := Plan(sys, []string{"bash"})[0]; len(again.Lines) != 0 || !strings.Contains(again.Manual, "already") {
		t.Errorf("planned again: %+v", again)
	}
}

func TestApplyCreatesTheFile(t *testing.T) {
	sys := system(t, "linux", nil)
	change := Plan(sys, []string{"zsh"})[0]
	if err := Apply(change); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(sys.Home, ".zshrc")); !strings.HasPrefix(got, Marker) ||
		!strings.Contains(got, "setopt EXTENDED_HISTORY\n") {
		t.Errorf("new .zshrc =\n%s", got)
	}
}

func TestRunAsksFirst(t *testing.T) {
	sys := system(t, "linux", nil)
	rc := filepath.Join(sys.Home, ".bashrc")
	changes := Plan(sys, []string{"bash"})

	var out strings.Builder
	if code := run(&out, strings.NewReader("n\n"), changes, false, true); code != 1 {
		t.Errorf("no: exit %d", code)
	}
	if _, err := os.Stat(rc); err == nil {
		t.Error("answering no changed .bashrc")
	}
	if code := run(&out, strings.NewReader(""), changes, false, false); code != 1 {
		t.Errorf("not a terminal, without --yes: exit %d", code)
	}
	if code := run(&out, strings.NewReader("y\n"), changes, false, true); code != 0 || !strings.Contains(read(t, rc), Marker) {
		t.Errorf("yes: exit %d, .bashrc = %q", code, read(t, rc))
	}
	if !strings.Contains(out.String(), "add to "+rc) || !strings.Contains(out.String(), "HISTTIMEFORMAT") {
		t.Errorf("the lines weren't shown first:\n%s", out.String())
	}
}

// On macOS, an existing .profile gets the lines rather than a new
// .bash_profile, which would stop bash reading the .profile
func TestPlanKeepsMacProfile(t *testing.T) {
	sys := system(t, "darwin", nil)
	write(t, filepath.Join(sys.Home, ".profile"), "export PATH=/opt/homebrew/bin:$PATH\n")
	if bash := Plan(sys, []string{"bash"})[0]; bash.File != filepath.Join(sys.Home, ".profile") {
		t.Errorf("bash on macOS with a .profile = %+v", bash)
	}
}

// The sizes are only ever raised: unlimited, larger or set elsewhere,
// they're kept
func TestSizesOnlyGoUp(t *testing.T) {
	cases := []struct{ shell, before, print, want string }{
		{"bash", "", "$HISTSIZE $HISTFILESIZE", "50000 50000"},
		{"bash", "HISTSIZE=100; HISTFILESIZE=-1", "$HISTSIZE $HISTFILESIZE", "50000 -1"},
		{"bash", "HISTSIZE=1000000; HISTFILESIZE=unlimited", "$HISTSIZE $HISTFILESIZE", "1000000 unlimited"},
		{"zsh", "HISTSIZE=1000; SAVEHIST=1000", "$HISTSIZE $SAVEHIST", "50000 50000"},
		{"zsh", "HISTSIZE=999999999; SAVEHIST=999999999", "$HISTSIZE $SAVEHIST", "999999999 999999999"},
	}
	for _, c := range cases {
		if _, err := exec.LookPath(c.shell); err != nil {
			continue
		}
		settings := bashSettings
		if c.shell == "zsh" {
			settings = zshSettings
		}
		var lines []string
		for _, st := range settings[1:] {
			lines = append(lines, st.line)
		}
		script := c.before + "\n" + strings.Join(lines, "\n") + "\necho " + c.print + "\n"
		out, err := exec.Command(c.shell, "-f", "-c", script).CombinedOutput()
		if c.shell == "bash" {
			out, err = exec.Command(c.shell, "--norc", "--noprofile", "-c", script).CombinedOutput()
		}
		if got := strings.TrimSpace(string(out)); err != nil || got != c.want {
			t.Errorf("%s after %q: %q (%v), want %q", c.shell, c.before, got, err, c.want)
		}
	}
}
