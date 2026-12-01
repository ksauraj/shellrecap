// internal/cache/cache.go
package cache

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ksauraj/shellrecap/internal/ai"
)

const (
	// maxAge is how long cached AI slides are reused while the stats drift
	maxAge = 7 * 24 * time.Hour
	// maxCommandDrift is how much the command count may change, as a
	// fraction, before cached AI slides are considered stale
	maxCommandDrift = 0.10
)

// WrappedEntry is a cached AI response for one year's Recap
type WrappedEntry struct {
	Year      int          `json:"year"`
	Provider  string       `json:"provider"`
	Model     string       `json:"model"`
	Summary   string       `json:"summary"`
	Commands  int          `json:"commands"`
	CreatedAt time.Time    `json:"created_at"`
	Duration  float64      `json:"duration_seconds"`
	Sections  []ai.Section `json:"sections"`
}

// Target is the provider and model that wrote the entry
func (e WrappedEntry) Target() ai.Target {
	return ai.Target{Provider: e.Provider, Model: e.Model}
}

// Dir returns the cache directory. SHELLRECAP_CACHE_DIR overrides the
// platform default (e.g. ~/.cache/shellrecap on Linux).
func Dir() (string, error) {
	if dir := os.Getenv("SHELLRECAP_CACHE_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "shellrecap"), nil
}

// LogPath is where the app logs what went wrong, like an AI provider's
// error: in the cache folder, never the folder shellrecap was started in
func LogPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "shellrecap.log"), nil
}

// wrappedPath gives every provider and model its own file, so trying out
// another model never overwrites the slides of the usual one
func wrappedPath(year int, target ai.Target) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	model := strings.NewReplacer("/", "_", ":", "_", "\\", "_").Replace(target.Model)
	return filepath.Join(dir, fmt.Sprintf("wrapped-%d-%s-%s.json", year, target.Provider, model)), nil
}

// LoadWrapped returns the cached AI slides written by target for the given
// year, if any
func LoadWrapped(year int, target ai.Target) (WrappedEntry, bool) {
	// A local server's first model is only known once it's asked, so its
	// slides are under the model's own name
	if target.Provider == ai.Local && target.Model == "" {
		return newestLocal(year)
	}
	path, err := wrappedPath(year, target)
	if err != nil {
		return WrappedEntry{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return WrappedEntry{}, false
	}
	var entry WrappedEntry
	if err := json.Unmarshal(data, &entry); err != nil || entry.Year != year || entry.Target() != target ||
		len(entry.Sections) == 0 {
		return WrappedEntry{}, false
	}
	return entry, true
}

// newestLocal returns the newest slides any local model wrote for year
func newestLocal(year int) (WrappedEntry, bool) {
	dir, err := Dir()
	if err != nil {
		return WrappedEntry{}, false
	}
	paths, _ := filepath.Glob(filepath.Join(dir, fmt.Sprintf("wrapped-%d-%s-*.json", year, ai.Local)))
	var newest WrappedEntry
	found := false
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var entry WrappedEntry
		if json.Unmarshal(data, &entry) != nil || entry.Year != year || entry.Provider != ai.Local ||
			len(entry.Sections) == 0 {
			continue
		}
		if !found || entry.CreatedAt.After(newest.CreatedAt) {
			newest, found = entry, true
		}
	}
	return newest, found
}

// SaveWrapped stores AI slides so later runs can skip the API call
func SaveWrapped(entry WrappedEntry) error {
	path, err := wrappedPath(entry.Year, entry.Target())
	if err != nil {
		return err
	}
	// The slides describe the user's habits, so keep them private
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	// Write then rename so a crash never leaves a half-written cache
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// FreshFor reports whether the entry can be reused instead of calling the
// API. Identical stats are always reused; otherwise the entry is reused for
// up to a week as long as the command count hasn't drifted much.
func (e WrappedEntry) FreshFor(summary string, commands int, now time.Time) bool {
	if e.Summary == summary {
		return true
	}
	if now.Sub(e.CreatedAt) > maxAge || e.Commands <= 0 {
		return false
	}
	drift := float64(commands-e.Commands) / float64(e.Commands)
	return drift >= -maxCommandDrift && drift <= maxCommandDrift
}
