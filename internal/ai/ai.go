// internal/ai/ai.go

// Package ai writes the AI slides of the Recap. It asks a local model when
// SHELLRECAP_AI_URL is set, and otherwise tries Gemini, then Groq, unless a
// provider is chosen explicitly.
package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Section is one AI-written slide
type Section struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Quotes      []string `json:"quotes,omitempty"`
}

// Provider names, as accepted by the --provider flag
const (
	Auto   = "auto"
	Gemini = "gemini"
	Groq   = "groq"
)

// Options choose the provider and model, normally from command line flags
type Options struct {
	Provider string // Auto (a local model, Gemini, then Groq), Local, Gemini or Groq
	Model    string // overrides the provider's default model
}

// Target is a provider and model to ask for slides
type Target struct {
	Provider string
	Model    string
}

func (t Target) String() string {
	return fmt.Sprintf("%s (%s)", t.Name(), t.Model)
}

// Name is the provider's display name
func (t Target) Name() string {
	return displayNames[t.Provider]
}

var displayNames = map[string]string{Gemini: "Gemini", Groq: "Groq", Local: "Local"}

type provider interface {
	// available reports whether the provider can be asked: it has a key,
	// or doesn't need one
	available() bool
	// defaultModels are tried in order: the preferred model first, then a
	// backup for when it's overloaded or withdrawn
	defaultModels() []string
	generate(model, system, user string) (string, error)
}

var providers = map[string]provider{
	Gemini: geminiProvider{},
	Groq:   groqProvider{},
	Local:  localProvider{},
}

// builtInKeys return the keys built into release binaries, by provider
var builtInKeys = map[string]func() string{
	Gemini: geminiProvider{}.builtInKey,
	Groq:   groqProvider{}.builtInKey,
}

// Where an API key came from
const (
	FromSaved   = "saved"       // pasted into the Advanced panel
	FromEnv     = "environment" // GEMINI_API_KEY or GROQ_API_KEY
	FromBuiltIn = "built in"    // built into this binary
)

// savedKeys are the keys pasted into the Advanced panel, by provider
var savedKeys = map[string]string{}

// SetSavedKey uses key for the provider ahead of any other, or stops
// using a saved key when key is ""
func SetSavedKey(provider, key string) {
	if key == "" {
		delete(savedKeys, provider)
		return
	}
	savedKeys[provider] = key
}

// EnvVar is the environment variable that holds the provider's key
func EnvVar(provider string) string {
	return strings.ToUpper(provider) + "_API_KEY"
}

// apiKey returns the provider's key and where it came from: a saved key
// first, then the environment, then the key built in. Your own key always
// wins over the shared one built into releases.
func apiKey(provider string) (key, from string) {
	if key := savedKeys[provider]; key != "" {
		return key, FromSaved
	}
	if key := strings.TrimSpace(os.Getenv(EnvVar(provider))); key != "" {
		return key, FromEnv
	}
	if builtIn, ok := builtInKeys[provider]; ok {
		if key := builtIn(); key != "" {
			return key, FromBuiltIn
		}
	}
	return "", ""
}

// KeySource says where the provider's key comes from, or "" without one
func KeySource(provider string) string {
	_, from := apiKey(provider)
	return from
}

// ErrNoAPIKey is returned when none of the providers to try has an API key
var ErrNoAPIKey = errors.New("no AI provider API key configured")

// requestTimeout bounds each attempt, so an overloaded model that is slow
// to fail doesn't hold up the fallback for long
const requestTimeout = 15 * time.Second

// Targets lists the providers and models to try, in order. A model chosen
// with --model or GEMINI_MODEL / GROQ_MODEL replaces the provider's
// defaults. When SHELLRECAP_AI_URL says where a local model is, it's the
// only one asked: it was set up so the summary stays on your machine, and
// falling back to Gemini or Groq when it's down would send it after all.
func Targets(opts Options) []Target {
	names := []string{Gemini, Groq}
	if localConfigured() {
		names = []string{Local}
	}
	if opts.Provider != "" && opts.Provider != Auto {
		names = []string{opts.Provider}
	}
	var targets []Target
	for _, name := range names {
		models := providers[name].defaultModels()
		if model := os.Getenv(strings.ToUpper(name) + "_MODEL"); model != "" && name != Local {
			models = []string{model}
		}
		if opts.Model != "" {
			models = []string{opts.Model}
		}
		for _, model := range models {
			targets = append(targets, Target{Provider: name, Model: model})
		}
	}
	return targets
}

// Available reports whether t's provider can be asked
func Available(t Target) bool {
	return providers[t.Provider].available()
}

// AnyAvailable reports whether any provider in opts has an API key
func AnyAvailable(opts Options) bool {
	for _, t := range Targets(opts) {
		if Available(t) {
			return true
		}
	}
	return false
}

// KeyHint tells the user how to unlock AI slides
func KeyHint(opts Options) string {
	switch opts.Provider {
	case Gemini:
		return "Press a to add a free Gemini API key and unlock AI-written slides."
	case Groq:
		return "Press a to add a free Groq API key and unlock AI-written slides."
	case Local:
		return "Start your local model server, or set SHELLRECAP_AI_URL to where it is."
	}
	return "Press a to add a free Gemini or Groq API key and unlock AI-written slides."
}

// ValidateOptions checks options given on the command line
func ValidateOptions(opts Options) error {
	switch opts.Provider {
	case "", Auto, Gemini, Groq:
	case Local:
		if _, err := checkLocalURL(LocalURL()); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown provider %q (use auto, local, gemini or groq)", opts.Provider)
	}
	if opts.Model != "" && (opts.Provider == "" || opts.Provider == Auto) {
		return errors.New("--model needs --provider local, gemini or groq")
	}
	return nil
}

// Result is a successful generation
type Result struct {
	Target   Target
	Sections []Section
	Duration time.Duration
	// Failures holds the errors of providers that were tried first
	Failures []error
}

// Generate asks each available provider in turn for slides about the
// summarized stats and returns the first success
func Generate(summary string, opts Options) (Result, error) {
	var failures []error
	tried := false
	for _, target := range Targets(opts) {
		if !Available(target) {
			continue
		}
		tried = true
		start := time.Now()
		if target.Provider == Local && target.Model == "" {
			// Ask the server's first model, and say which it was
			model, err := localProvider{}.firstModel()
			if err != nil {
				failures = append(failures, fmt.Errorf("%s failed: %w", target.Name(), err))
				continue
			}
			target.Model = model
		}
		text, err := providers[target.Provider].generate(target.Model, systemPrompt, "Here are my shell stats:\n\n"+summary)
		var sections []Section
		if err == nil {
			sections, err = parseSections(text)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s failed: %w", target, err))
			continue
		}
		return Result{Target: target, Sections: sections, Duration: time.Since(start), Failures: failures}, nil
	}
	if !tried {
		return Result{}, ErrNoAPIKey
	}
	msgs := make([]string, len(failures))
	for i, f := range failures {
		msgs[i] = f.Error()
	}
	return Result{}, errors.New(strings.Join(msgs, "; "))
}

const systemPrompt = `You write the AI slides of shellrecap, a Spotify-Wrapped-style recap of a developer's year in the terminal, shown in a terminal UI.

Write exactly 4 slides, in this order:
1. Persona: an original, specific persona title (2-4 words) that only this person could get, and why it fits.
2. Roast: a good-natured roast of their habits.
3. Superpower: what they are clearly great at, with the evidence.
4. Forecast: playful predictions for their next year in the terminal.

Make it feel personal:
- Every slide must mention at least two concrete details from the stats: program names, git subcommands, the actual typos, newly adopted tools, the busiest hour or weekday.
- The humour is dry and clever, like a witty friend reading over their shoulder. Wordplay on real command names works well.
- Avoid cliches and generic lines that could apply to anyone: no "captain", "wizard", "ninja" or "ship" metaphors, no motivational filler.

Stay accurate:
- Only use numbers that appear in the stats, and never invent numbers, dates or tools.
- The forecast is qualitative: predict habits and tools, not counts.
- Read the time-of-day shares literally: someone is only a night owl or early bird if that share is large.

Format:
- Speak directly to the user as "you".
- title: at most 40 characters, without a label like "Roast:" or "Forecast:".
- description: 1-2 sentences, at most 240 characters. Keep it tight.
- quotes: 1-2 one-liners per slide, each at most 90 characters, not attributed to anyone.
- Plain ASCII only: straight quotes and hyphens, no emoji, no markdown.

Respond with JSON only, in this shape:
{"sections": [{"title": "...", "description": "...", "quotes": ["..."]}]}`

// slidesSchema is the JSON schema of the response, in the strict form that
// Groq's structured outputs require
var slidesSchema = map[string]interface{}{
	"type": "object",
	"properties": map[string]interface{}{
		"sections": map[string]interface{}{
			"type": "array",
			"items": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"title":       map[string]interface{}{"type": "string"},
					"description": map[string]interface{}{"type": "string"},
					"quotes": map[string]interface{}{
						"type":  "array",
						"items": map[string]interface{}{"type": "string"},
					},
				},
				"required":             []string{"title", "description", "quotes"},
				"additionalProperties": false,
			},
		},
	},
	"required":             []string{"sections"},
	"additionalProperties": false,
}

func parseSections(text string) ([]Section, error) {
	var resp struct {
		Sections []Section `json:"sections"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(text)), &resp); err != nil {
		return nil, fmt.Errorf("failed to parse the slides as JSON: %v", err)
	}
	if len(resp.Sections) == 0 {
		return nil, errors.New("the response had no slides")
	}
	return resp.Sections, nil
}

// stripCodeFence removes a ```json fence in case the model adds one anyway
func stripCodeFence(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimSuffix(text, "```")
	}
	return strings.TrimSpace(text)
}

// apiError extracts the message from an OpenAI or Gemini style error body
func apiError(provider string, status int, body []byte) error {
	var parsed struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != nil && parsed.Error.Message != "" {
		return fmt.Errorf("%s API error (HTTP %d): %s", provider, status, parsed.Error.Message)
	}
	return fmt.Errorf("%s API error (HTTP %d)", provider, status)
}
