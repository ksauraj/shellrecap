// internal/update/update.go

// Package update says when a newer shellrecap has been released. It asks
// GitHub for the latest release's version at most once a day, sends
// nothing about the user, and never downloads or runs anything.
package update

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// Disabled reports whether update checks are turned off with
// SHELLRECAP_NO_UPDATE_CHECK
func Disabled() bool {
	return os.Getenv("SHELLRECAP_NO_UPDATE_CHECK") != ""
}

// latestURL is a variable so tests can point it at a fake server
var latestURL = "https://api.github.com/repos/ksauraj/shellrecap/releases/latest"

// checkEvery is how long a check's answer is reused
const checkEvery = 24 * time.Hour

var versionPattern = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// newer reports whether version a is newer than b; versions that aren't
// vX.Y.Z never are
func newer(a, b string) bool {
	ma, mb := versionPattern.FindStringSubmatch(a), versionPattern.FindStringSubmatch(b)
	if ma == nil || mb == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(ma[i])
		y, _ := strconv.Atoi(mb[i])
		if x != y {
			return x > y
		}
	}
	return false
}

// saved is the last check's answer, kept in the cache folder
type saved struct {
	CheckedAt time.Time `json:"checked_at"`
	Latest    string    `json:"latest"`
}

// Newer returns the latest release's version when it's newer than
// current, or "". cacheDir is where the answer is kept between runs.
func Newer(ctx context.Context, current, cacheDir string) string {
	if Disabled() || !versionPattern.MatchString(current) {
		return ""
	}
	path := filepath.Join(cacheDir, "update.json")
	var last saved
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &last) == nil &&
		time.Since(last.CheckedAt) < checkEvery && time.Since(last.CheckedAt) >= 0 {
		if newer(last.Latest, current) {
			return last.Latest
		}
		return ""
	}

	// A failed check isn't tried again for a day either, so being offline
	// doesn't mean a request on every start
	latest, err := fetch(ctx, current)
	if err != nil {
		latest = last.Latest
	}
	if data, err := json.Marshal(saved{CheckedAt: time.Now(), Latest: latest}); err == nil {
		if os.MkdirAll(cacheDir, 0o700) == nil {
			_ = os.WriteFile(path, data, 0o600)
		}
	}
	if newer(latest, current) {
		return latest
	}
	return ""
}

// fetch asks GitHub for the latest release's version
func fetch(ctx context.Context, current string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "shellrecap/"+current)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", &statusError{resp.StatusCode}
	}
	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return "", err
	}
	// Only a plain version is ever shown
	if !versionPattern.MatchString(release.TagName) {
		return "", &statusError{0}
	}
	return release.TagName, nil
}

type statusError struct{ code int }

func (e *statusError) Error() string {
	return "unexpected answer from GitHub: HTTP " + strconv.Itoa(e.code)
}
