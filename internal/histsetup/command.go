// internal/histsetup/command.go
package histsetup

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/ksauraj/shellrecap/internal/analyzer"
	"github.com/mattn/go-isatty"
)

// Command runs `shellrecap setup` and returns its exit code: it shows what
// would be added to which file and asks before adding it
func Command(args []string) int {
	flags, yes := setupFlags()
	if err := flags.Parse(args); err != nil {
		return 2
	}

	data := analyzer.AnalyzeShells().(analyzer.ShellData)
	stats := analyzer.ComputeWrapped(data, analyzer.RecapYear(time.Now()))
	changes := Plan(ThisSystem(runtime.GOOS), stats.UntimedShells)
	interactive := isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())
	return run(os.Stdout, os.Stdin, changes, *yes, interactive)
}

// Flags are the flags of `shellrecap setup`, for completions
func Flags() *flag.FlagSet {
	flags, _ := setupFlags()
	return flags
}

func setupFlags() (*flag.FlagSet, *bool) {
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	yes := flags.Bool("yes", false, "add the lines without asking")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: shellrecap setup [--yes]\n\n"+
			"Turns on saving the time of each command in the shells whose history doesn't,\n"+
			"and keeps a year of history, by adding a few marked lines to their startup files.\n"+
			"It shows the lines and asks first.\n\nFlags:\n")
		flags.PrintDefaults()
	}
	return flags, yes
}

func run(out io.Writer, in io.Reader, changes []Change, yes, interactive bool) int {
	if len(changes) == 0 {
		fmt.Fprintln(out, "Every shell shellrecap found already saves when each command ran.")
		return 0
	}
	for _, c := range changes {
		fmt.Fprintf(out, "%s:\n", c.Shell)
		if len(c.Lines) > 0 {
			fmt.Fprintf(out, "  add to %s:\n", c.File)
			for _, l := range c.Lines {
				fmt.Fprintf(out, "    %s\n", l)
			}
		}
		if c.Manual != "" {
			fmt.Fprintf(out, "  %s\n", c.Manual)
		}
	}
	if !Pending(changes) {
		return 0
	}

	if !yes {
		if !interactive {
			fmt.Fprintln(out, "\nNothing was changed. Run shellrecap setup --yes to add the lines.")
			return 1
		}
		fmt.Fprint(out, "\nAdd these lines? Nothing else in the files is changed. [y/N] ")
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			fmt.Fprintln(out, "Nothing was changed.")
			return 1
		}
	}
	for _, c := range changes {
		if err := Apply(c); err != nil {
			fmt.Fprintf(os.Stderr, "shellrecap setup: %v\n", err)
			return 1
		}
	}
	fmt.Fprintln(out, "Added. Open a new terminal: from now on each command is saved with its time.")
	return 0
}
