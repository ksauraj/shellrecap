// internal/share/command.go
package share

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ksauraj/shellrecap/internal/ai"
	"github.com/ksauraj/shellrecap/internal/analyzer"
	"github.com/ksauraj/shellrecap/internal/cache"
	"github.com/ksauraj/shellrecap/internal/config"
	"github.com/ksauraj/shellrecap/internal/platform"
	"github.com/ksauraj/shellrecap/internal/theme"
)

// Output is one image Export wrote
type Output struct {
	Kind  string `json:"kind"` // one of the config output kinds
	Name  string `json:"name"` // e.g. "Overview" for a tab picture
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// Files describes the images Export wrote
type Files struct {
	Dir     string   `json:"dir"`
	Outputs []Output `json:"outputs"`
	Caption string   `json:"caption"`
	// Copied is set when a picture was put on the clipboard
	Copied bool `json:"copied"`
	// NoFFmpeg is set when the video was asked for but there's no ffmpeg
	// to make it with
	NoFFmpeg bool `json:"no_ffmpeg,omitempty"`
	// VideoError says why ffmpeg couldn't make the video, when it
	// couldn't; the other images are made all the same
	VideoError string `json:"video_error,omitempty"`
}

// First returns the first output of the first kind there is one of
func (f Files) First(kinds ...string) (Output, bool) {
	for _, kind := range kinds {
		for _, o := range f.Outputs {
			if o.Kind == kind {
				return o, true
			}
		}
	}
	return Output{}, false
}

// Count is how many outputs there are of a kind
func (f Files) Count(kind string) int {
	n := 0
	for _, o := range f.Outputs {
		if o.Kind == kind {
			n++
		}
	}
	return n
}

// DefaultDir is SHELLRECAP_SHARE_DIR if set, otherwise a shellrecap folder
// in the Pictures folder, or in the home folder on systems without one.
// From WSL, it's the Windows Pictures folder, where the browser the images
// are posted from can find them.
func DefaultDir() string {
	if dir := os.Getenv("SHELLRECAP_SHARE_DIR"); dir != "" {
		return dir
	}
	if dir := platform.Pictures(); dir != "" {
		return filepath.Join(dir, "shellrecap")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	if info, err := os.Stat(filepath.Join(home, "Pictures")); err == nil && info.IsDir() {
		return filepath.Join(home, "Pictures", "shellrecap")
	}
	return filepath.Join(home, "shellrecap")
}

// job writes one output
type job struct {
	output Output
	write  func(io.Writer) error
}

// Export writes the images opts asks for into dir. The GIFs take the
// longest, so they're written alongside the pictures.
func Export(r Recap, dir string, opts config.Share) (Files, error) {
	theme.Use(theme.Named(opts.ImageTheme))
	useShareStyle()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Files{}, err
	}
	prefix := fmt.Sprintf("shellrecap-%d", r.Stats.Year)
	if r.Stats.AllTime {
		prefix = "shellrecap"
	}
	// So the demo never replaces your own images
	if r.Demo {
		prefix = strings.Replace(prefix, "shellrecap", "shellrecap-demo", 1)
	}
	file := func(name string) string { return filepath.Join(dir, prefix+"-"+name) }

	var gifs, pictures []job
	if opts.Has(config.RecapGIF) {
		gifs = append(gifs, job{Output{Kind: config.RecapGIF, Name: "Recap", Path: file("recap.gif")},
			func(w io.Writer) error { return WriteRecapGIF(w, r, opts.GIFSize) }})
	}
	if opts.Has(config.TourGIF) {
		gifs = append(gifs, job{Output{Kind: config.TourGIF, Name: "Tour", Path: file("tour.gif")},
			func(w io.Writer) error { return WriteTourGIF(w, r, opts.GIFSize) }})
	}
	var video *Output
	if opts.Has(config.Video) {
		video = &Output{Kind: config.Video, Name: "Video", Path: file("recap.mp4")}
	}
	if opts.Has(config.Poster) {
		pictures = append(pictures, job{Output{Kind: config.Poster, Name: "Poster", Path: file("poster.png")},
			func(w io.Writer) error { return WritePoster(w, r, opts.Shape) }})
	}
	if opts.Has(config.Tabs) {
		for i, tab := range tabs {
			i := i
			pictures = append(pictures, job{Output{Kind: config.Tabs, Name: tab.name, Path: file(tab.file + ".png")},
				func(w io.Writer) error { return WriteTabPicture(w, r, i, opts.Shape) }})
		}
	}
	if opts.Has(config.Slides) {
		for i := 0; i < r.SlideCount(); i++ {
			i := i
			pictures = append(pictures, job{Output{Kind: config.Slides, Name: fmt.Sprintf("Slide %d", i+1), Path: file(fmt.Sprintf("slide-%02d.png", i+1))},
				func(w io.Writer) error { return WriteSlidePicture(w, r, i, opts.Shape) }})
		}
	}

	// Each GIF in its own goroutine, and the pictures in one more
	batches := [][]job{pictures}
	for _, g := range gifs {
		batches = append(batches, []job{g})
	}
	errs := make([]error, len(batches))
	var wg sync.WaitGroup
	for b, batch := range batches {
		b, batch := b, batch
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, j := range batch {
				if err := writeFile(j.output.Path, j.write); err != nil {
					errs[b] = fmt.Errorf("writing %s: %w", filepath.Base(j.output.Path), err)
					return
				}
			}
		}()
	}
	// The video is written by ffmpeg, alongside the rest
	var videoErr error
	if video != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			videoErr = WriteRecapVideo(video.Path, r)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return Files{}, err
		}
	}

	files := Files{Dir: dir, Caption: Caption(r)}
	switch {
	case videoErr == ErrNoFFmpeg:
		// Everything else is still worth having
		files.NoFFmpeg = true
	case videoErr != nil:
		files.VideoError = videoErr.Error()
	case video != nil:
		gifs = append(gifs, job{output: *video})
	}
	for _, j := range append(gifs, pictures...) {
		if info, err := os.Stat(j.output.Path); err == nil {
			j.output.Bytes = info.Size()
		}
		files.Outputs = append(files.Outputs, j.output)
	}
	return files, nil
}

// writeFile writes through a temporary file, so a failure never leaves
// half an image behind
func writeFile(path string, write func(io.Writer) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".shellrecap-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	buf := bufio.NewWriter(tmp)
	if err := write(buf); err != nil {
		tmp.Close()
		return err
	}
	if err := buf.Flush(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// aiSlides finds the AI slides to share: cached ones if there are any, or
// fresh ones unless cachedOnly is set. Sharing goes ahead without them if
// the AI isn't available.
func aiSlides(stats analyzer.WrappedStats, opts ai.Options, cachedOnly bool, status io.Writer) []ai.Section {
	targets := ai.Targets(opts)
	summary := stats.Summary()
	for _, target := range targets {
		if entry, ok := cache.LoadWrapped(stats.Year, target); ok && entry.FreshFor(summary, stats.TotalCommands, time.Now()) {
			return entry.Sections
		}
	}
	// Older slides still beat none
	for _, target := range targets {
		if entry, ok := cache.LoadWrapped(stats.Year, target); ok {
			return entry.Sections
		}
	}
	if cachedOnly || !ai.AnyAvailable(opts) {
		return nil
	}

	fmt.Fprintln(status, "Asking the AI for a few extra slides...")
	result, err := ai.Generate(summary, opts)
	if err != nil {
		fmt.Fprintln(status, "The AI slides are unavailable right now, so sharing without them.")
		return nil
	}
	// Save them, so the app shows the same slides
	_ = cache.SaveWrapped(cache.WrappedEntry{
		Year:      stats.Year,
		Provider:  result.Target.Provider,
		Model:     result.Target.Model,
		Summary:   summary,
		Commands:  stats.TotalCommands,
		CreatedAt: time.Now(),
		Duration:  result.Duration.Seconds(),
		Sections:  result.Sections,
	})
	return result.Sections
}

// shareOptions are the flags of `shellrecap share`
type shareOptions struct {
	out, only, gifSize, shape, imageTheme, provider, model, hide *string
	noAI, cachedAI, asJSON, demo                                 *bool
	year                                                         *int
}

// shareFlags defines the flags of `shellrecap share`, defaulting to the
// choices saved from the app's customize panel
func shareFlags() (*flag.FlagSet, *shareOptions) {
	saved := config.Load().Share
	flags := flag.NewFlagSet("share", flag.ContinueOnError)
	f := &shareOptions{}
	f.out = flags.String("out", "", "folder to save the images in (default: a shellrecap folder in Pictures)")
	f.only = flags.String("only", strings.Join(saved.Outputs, ","),
		"images to create, any of: "+strings.Join(config.Outputs, ", "))
	f.gifSize = flags.String("gif-size", saved.GIFSize, "GIF size: "+strings.Join(config.GIFSizes, " or "))
	f.shape = flags.String("shape", saved.Shape, "picture shape: "+strings.Join(config.Shapes, ", "))
	f.imageTheme = flags.String("theme", saved.ImageTheme, "image theme: "+strings.Join(config.ImageThemes, ", "))
	f.noAI = flags.Bool("no-ai", saved.NoAI, "leave out the AI-written slides")
	f.cachedAI = flags.Bool("cached-ai", false, "only use AI slides that are already cached, never ask the AI")
	f.provider = flags.String("provider", ai.Auto, "AI provider for new AI slides: auto, local, gemini or groq")
	f.model = flags.String("model", "", "model to use with --provider")
	f.asJSON = flags.Bool("json", false, "print the result as JSON")
	f.hide = flags.String("hide", strings.Join(saved.Hide, ","),
		"programs to keep out of the images, separated by commas, like kubectl,az")
	f.demo = flags.Bool("demo", false, "share a made-up year instead of your history, to try it out")
	f.year = flags.Int("year", analyzer.RecapYear(time.Now()), "the year to recap")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: shellrecap share [flags]\n\n"+
			"Saves your Recap as animated GIFs and pictures, ready to post.\n\nFlags:\n")
		flags.PrintDefaults()
	}
	return flags, f
}

// ShareFlags are the flags of `shellrecap share`, for completions
func ShareFlags() *flag.FlagSet {
	flags, _ := shareFlags()
	return flags
}

// Command runs `shellrecap share` and returns its exit code. Its defaults
// are the choices saved from the app's customize panel.
func Command(args []string) int {
	flags, f := shareFlags()
	if err := flags.Parse(args); err != nil {
		return 2
	}

	opts := config.Share{GIFSize: *f.gifSize, Shape: *f.shape, ImageTheme: *f.imageTheme, NoAI: *f.noAI,
		Hide: config.ParseHide(*f.hide)}
	for _, o := range strings.Split(*f.only, ",") {
		opts.Outputs = append(opts.Outputs, strings.TrimSpace(o))
	}
	if err := validate(opts); err != nil {
		fmt.Fprintln(os.Stderr, "shellrecap share:", err)
		return 2
	}
	if err := analyzer.ValidYear(*f.year, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "shellrecap share:", err)
		return 2
	}
	aiOpts := ai.Options{Provider: *f.provider, Model: *f.model}
	if err := ai.ValidateOptions(aiOpts); err != nil {
		fmt.Fprintln(os.Stderr, "shellrecap share:", err)
		return 2
	}

	status := io.Writer(os.Stdout)
	if *f.asJSON {
		status = io.Discard
	}
	fmt.Fprintln(status, "Creating your share images...")
	var data analyzer.ShellData
	if *f.demo {
		data = analyzer.Demo(time.Now())
	} else {
		data = analyzer.AnalyzeShells().(analyzer.ShellData)
	}
	data = analyzer.ForSharing(data, opts.Hide)
	r := Recap{Data: data, Stats: analyzer.ComputeWrapped(data, *f.year), Demo: *f.demo}
	if r.Stats.TotalCommands == 0 {
		fmt.Fprintln(os.Stderr, "shellrecap share: there's no shell history to share yet")
		return 1
	}
	// The demo's slides would be about nobody, so the AI isn't asked
	if !opts.NoAI && !*f.demo {
		r.AI = withoutHidden(aiSlides(r.Stats, aiOpts, *f.cachedAI, status), opts.Hide)
	}

	if *f.out == "" {
		*f.out = DefaultDir()
	}
	files, err := Export(r, *f.out, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "shellrecap share:", err)
		return 1
	}
	if pic, ok := files.First(config.Poster, config.Tabs, config.Slides); ok && Desktop() && CopyImage(pic.Path) == nil {
		files.Copied = true
	}

	if *f.asJSON {
		json.NewEncoder(os.Stdout).Encode(files)
		return 0
	}
	printFiles(os.Stdout, files)
	return 0
}

// withoutHidden leaves out the AI slides that mention a hidden program.
// They were written from the whole history, before anything was hidden.
func withoutHidden(sections []ai.Section, hide []string) []ai.Section {
	if len(hide) == 0 {
		return sections
	}
	words := make([]string, len(hide))
	for i, name := range hide {
		words[i] = regexp.QuoteMeta(name)
	}
	// Strict on purpose: kubectl-ish still says kubectl
	mentions := regexp.MustCompile(`(?i)(^|[^a-z0-9])(` + strings.Join(words, "|") + `)($|[^a-z0-9])`)
	var kept []ai.Section
	for _, s := range sections {
		if !mentions.MatchString(s.Title + "\n" + s.Description + "\n" + strings.Join(s.Quotes, "\n")) {
			kept = append(kept, s)
		}
	}
	return kept
}

// validate checks share options given on the command line
func validate(opts config.Share) error {
	valid := func(v string, choices []string) bool {
		for _, c := range choices {
			if v == c {
				return true
			}
		}
		return false
	}
	for _, o := range opts.Outputs {
		if !valid(o, config.Outputs) {
			return fmt.Errorf("unknown image %q (use %s)", o, strings.Join(config.Outputs, ", "))
		}
	}
	switch {
	case !valid(opts.GIFSize, config.GIFSizes):
		return fmt.Errorf("unknown GIF size %q (use %s)", opts.GIFSize, strings.Join(config.GIFSizes, " or "))
	case !valid(opts.Shape, config.Shapes):
		return fmt.Errorf("unknown shape %q (use %s)", opts.Shape, strings.Join(config.Shapes, ", "))
	case !valid(opts.ImageTheme, config.ImageThemes):
		return fmt.Errorf("unknown theme %q (use %s)", opts.ImageTheme, strings.Join(config.ImageThemes, ", "))
	}
	return nil
}

// HomePath shortens paths in the home folder to start with ~
func HomePath(path string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	// From WSL, folders on Windows are shown the way Windows shows them
	if platform.IsWSL() && len(path) > 6 && strings.HasPrefix(path, "/mnt/") && path[6] == '/' {
		return strings.ToUpper(path[5:6]) + ":" + strings.ReplaceAll(path[6:], "/", `\`)
	}
	return path
}

// Describe says what an output is and where it's best posted
func Describe(o Output) string {
	switch o.Kind {
	case config.RecapGIF:
		return fmt.Sprintf("animated Recap · %.1f MB · for X, Discord, Reddit", float64(o.Bytes)/1e6)
	case config.TourGIF:
		return fmt.Sprintf("animated tour of the app · %.1f MB", float64(o.Bytes)/1e6)
	case config.Video:
		return fmt.Sprintf("Recap video · %.1f MB · for Instagram, LinkedIn, TikTok", float64(o.Bytes)/1e6)
	case config.Poster:
		return "summary poster · for X, LinkedIn, Bluesky"
	case config.Tabs:
		return "the " + o.Name + " tab"
	}
	return o.Name
}

func printFiles(w io.Writer, files Files) {
	fmt.Fprintf(w, "\nSaved %d images to %s\n", len(files.Outputs), HomePath(files.Dir))
	width := 0
	for _, o := range files.Outputs {
		width = maxInt(width, len(filepath.Base(o.Path)))
	}
	for _, o := range files.Outputs {
		fmt.Fprintf(w, "  %-*s  %s\n", width, filepath.Base(o.Path), Describe(o))
	}
	if files.NoFFmpeg {
		fmt.Fprintln(w, "Install ffmpeg to get the Recap as an MP4 video too.")
	}
	if files.VideoError != "" {
		fmt.Fprintln(w, "The video couldn't be made:", files.VideoError)
	}
	if files.Copied {
		pic, _ := files.First(config.Poster, config.Tabs, config.Slides)
		fmt.Fprintf(w, "%s is on your clipboard, ready to paste with %s.\n", filepath.Base(pic.Path), PasteShortcut())
	}
	fmt.Fprintf(w, "\nCaption:\n  %s\n\nPost it:\n", files.Caption)
	for _, link := range Links(files.Caption) {
		note := ""
		if !link.Prefilled {
			note = "  (paste the caption)"
		}
		fmt.Fprintf(w, "  %-9s %s%s\n", link.Name, link.URL, note)
	}
}
