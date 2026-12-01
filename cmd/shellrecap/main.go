// cmd/shellrecap/main.go
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/ksauraj/shellrecap/internal/ai"
	"github.com/ksauraj/shellrecap/internal/analyzer"
	"github.com/ksauraj/shellrecap/internal/completion"
	"github.com/ksauraj/shellrecap/internal/config"
	"github.com/ksauraj/shellrecap/internal/histsetup"
	"github.com/ksauraj/shellrecap/internal/models"
	"github.com/ksauraj/shellrecap/internal/share"
	"github.com/ksauraj/shellrecap/internal/theme"
)

func main() {
	// Keys pasted into the Advanced panel come before any others
	keys := config.LoadKeys()
	ai.SetSavedKey(ai.Gemini, keys.Gemini)
	ai.SetSavedKey(ai.Groq, keys.Groq)

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "share":
			os.Exit(share.Command(os.Args[2:]))
		case "setup":
			os.Exit(histsetup.Command(os.Args[2:]))
		case "stats":
			os.Exit(share.StatsCommand(os.Args[2:]))
		case "completion":
			os.Exit(completionCommand(os.Args[2:]))
		}
	}

	var cfg models.Config
	themeFlag, version := appFlags(flag.CommandLine, &cfg)
	cfg.Settings = config.Load()
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: shellrecap [flags]\n"+
			"       shellrecap share [flags]        save your recap as GIFs and pictures to post\n"+
			"       shellrecap setup [--yes]        start saving when each command ran, for the Recap\n"+
			"       shellrecap stats [--json]       print your Recap's numbers\n"+
			"       shellrecap completion <shell>   tab completions for bash, zsh, fish or powershell\n\nFlags:\n")
		flag.PrintDefaults()
		fmt.Fprintf(flag.CommandLine.Output(), "\nEnvironment:\n"+
			"  GEMINI_API_KEY, GROQ_API_KEY   API keys for the AI slides, or press a in the app to paste them\n"+
			"  GEMINI_MODEL, GROQ_MODEL       default models when --model isn't given\n"+
			"  SHELLRECAP_AI_URL              a local or OpenAI-compatible API for the AI slides, like http://localhost:11434/v1\n"+
			"  SHELLRECAP_AI_MODEL            the model to ask there (default: its first)\n"+
			"  SHELLRECAP_AI_KEY              a key for it, if it needs one\n"+
			"  SHELLRECAP_THEME               color theme, like --theme\n"+
			"  SHELLRECAP_BACKGROUND          your terminal's background, like #300a24, for the auto theme\n"+
			"  SHELLRECAP_CACHE_DIR           where AI slides are cached\n"+
			"  SHELLRECAP_SHARE_DIR           where share images are saved\n"+
			"  SHELLRECAP_CONFIG_DIR          where your theme, share choices and pasted API keys are saved\n"+
			"  SHELLRECAP_NO_UPDATE_CHECK     set to stop checking GitHub once a day for a new release\n")
	}
	flag.Parse()

	if *version {
		fmt.Println("shellrecap", models.Version)
		return
	}
	if cfg.Year != 0 {
		if err := analyzer.ValidYear(cfg.Year, time.Now()); err != nil {
			fmt.Fprintln(os.Stderr, "shellrecap:", err)
			os.Exit(2)
		}
	}
	if err := ai.ValidateOptions(cfg.AI); err != nil {
		fmt.Fprintln(os.Stderr, "shellrecap:", err)
		os.Exit(2)
	}

	// The theme: --theme, then SHELLRECAP_THEME, then the remembered one
	for _, choice := range []string{*themeFlag, os.Getenv("SHELLRECAP_THEME")} {
		if choice == "" {
			continue
		}
		if !validTheme(choice) {
			fmt.Fprintf(os.Stderr, "shellrecap: unknown theme %q (use %s)\n", choice, strings.Join(theme.Names, ", "))
			os.Exit(2)
		}
		cfg.Settings.Theme = choice
		break
	}
	// Ask the terminal for its background color now, before the TUI takes
	// over the input, so the auto theme can match it
	theme.Detect()
	theme.Use(theme.Named(cfg.Settings.Theme))

	p := tea.NewProgram(models.InitialModel(cfg),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion())

	if err := p.Start(); err != nil {
		fmt.Printf("Error running program: %v\n", err)
		os.Exit(1)
	}
}

// appFlags defines the app's flags on fs
func appFlags(fs *flag.FlagSet, cfg *models.Config) (themeFlag *string, version *bool) {
	fs.StringVar(&cfg.AI.Provider, "provider", ai.Auto,
		"AI provider for the Recap slides: auto (a local model if SHELLRECAP_AI_URL is set, then Gemini, then Groq), local, gemini or groq")
	fs.StringVar(&cfg.AI.Model, "model", "",
		"model to use with --provider, e.g. gemini-3.8-flash or openai/gpt-oss-20b")
	fs.BoolVar(&cfg.NoCache, "no-cache", false, "always ask the AI for fresh slides instead of using cached ones")
	fs.BoolVar(&cfg.Demo, "demo", false, "show a made-up year instead of your history, to try it out")
	fs.IntVar(&cfg.Year, "year", 0, "the year to recap (default: this year, or last year in January)")
	themeFlag = fs.String("theme", "", "color theme: auto (matches your terminal), dark, black, light or terminal")
	version = fs.Bool("version", false, "print the version and exit")
	return themeFlag, version
}

// commands describes shellrecap and its subcommands for completions
func commands() (completion.Command, []completion.Command) {
	app := flag.NewFlagSet("shellrecap", flag.ContinueOnError)
	appFlags(app, &models.Config{})
	providers := []string{ai.Auto, ai.Local, ai.Gemini, ai.Groq}
	root := completion.Command{Flags: app, Values: map[string][]string{"theme": theme.Names, "provider": providers}}
	subs := []completion.Command{
		{Name: "share", About: "save your recap as GIFs and pictures", Flags: share.ShareFlags(),
			Values: map[string][]string{"theme": config.ImageThemes, "shape": config.Shapes,
				"gif-size": config.GIFSizes, "only": config.Outputs, "provider": providers}},
		{Name: "setup", About: "start saving when each command ran", Flags: histsetup.Flags()},
		{Name: "stats", About: "print your Recap numbers", Flags: share.StatsFlags()},
		{Name: "completion", About: "print tab completions for a shell", Args: completion.Shells},
	}
	return root, subs
}

// completionCommand runs `shellrecap completion <shell>`
func completionCommand(args []string) int {
	if len(args) != 1 {
		fmt.Fprintf(os.Stderr, "Usage: shellrecap completion %s\n\n"+
			"  bash:        source <(shellrecap completion bash)        in ~/.bashrc\n"+
			"  zsh:         source <(shellrecap completion zsh)         in ~/.zshrc\n"+
			"  fish:        shellrecap completion fish | source        in ~/.config/fish/config.fish\n"+
			"  powershell:  shellrecap completion powershell | Out-String | Invoke-Expression   in $PROFILE\n",
			strings.Join(completion.Shells, "|"))
		return 2
	}
	root, subs := commands()
	script, err := completion.Script(args[0], root, subs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "shellrecap completion:", err)
		return 2
	}
	fmt.Print(script)
	return 0
}

func validTheme(name string) bool {
	for _, t := range theme.Names {
		if t == name {
			return true
		}
	}
	return false
}
