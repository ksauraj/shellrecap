package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fakeGitHub(t *testing.T, tag string) *int {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("User-Agent") != "shellrecap/v1.4.2" || r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" {
			t.Errorf("the request says more than the version: %v %v", r.Header, r.URL)
		}
		fmt.Fprintf(w, `{"tag_name": %q, "body": "notes"}`, tag)
	}))
	t.Cleanup(srv.Close)
	old := latestURL
	latestURL = srv.URL
	t.Cleanup(func() { latestURL = old })
	t.Setenv("SHELLRECAP_NO_UPDATE_CHECK", "")
	return &calls
}

func TestNewer(t *testing.T) {
	calls := fakeGitHub(t, "v1.10.0")
	dir := t.TempDir()
	if got := Newer(context.Background(), "v1.4.2", dir); got != "v1.10.0" {
		t.Errorf("Newer = %q, want v1.10.0", got)
	}
	// The answer is reused for a day
	if got := Newer(context.Background(), "v1.4.2", dir); got != "v1.10.0" || *calls != 1 {
		t.Errorf("second check = %q after %d requests, want the saved answer", got, *calls)
	}
}

func TestUpToDate(t *testing.T) {
	fakeGitHub(t, "v1.4.2")
	if got := Newer(context.Background(), "v1.4.2", t.TempDir()); got != "" {
		t.Errorf("Newer = %q for the same version", got)
	}
}

func TestOddTagsAreIgnored(t *testing.T) {
	fakeGitHub(t, "v9.9.9\x1b]0;evil\x07")
	if got := Newer(context.Background(), "v1.4.2", t.TempDir()); got != "" {
		t.Errorf("Newer = %q, want nothing for a tag that isn't a version", got)
	}
}

func TestDisabled(t *testing.T) {
	calls := fakeGitHub(t, "v2.0.0")
	t.Setenv("SHELLRECAP_NO_UPDATE_CHECK", "1")
	if got := Newer(context.Background(), "v1.4.2", t.TempDir()); got != "" || *calls != 0 {
		t.Errorf("a disabled check returned %q after %d requests", got, *calls)
	}
}

func TestVersionOrder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v1.10.0", "v1.9.9", true}, {"v1.4.2", "v1.4.2", false}, {"v2.0.0", "dev", false}, {"v1.0", "v0.9.0", false}} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
}
