package ai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeLocal serves an OpenAI-compatible API like Ollama's. Without
// structured outputs it refuses json_schema with a 400, like older servers.
func fakeLocal(t *testing.T, structured bool, requests *[]string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/v1/models":
			w.Write([]byte(`{"data":[{"id":"llama3.2"},{"id":"qwen3"}]}`))
		case "/v1/chat/completions":
			var payload map[string]interface{}
			json.NewDecoder(r.Body).Decode(&payload)
			if payload["model"] != "llama3.2" && payload["model"] != "qwen3" {
				t.Errorf("model = %v", payload["model"])
			}
			if _, ok := payload["response_format"]; ok && !structured {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":{"message":"response_format is not supported"}}`))
				return
			}
			quoted, _ := json.Marshal(slidesJSON)
			w.Write([]byte(`{"choices":[{"message":{"content":` + string(quoted) + `}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1"
}

func TestOnlyLocalWhenConfigured(t *testing.T) {
	withKeys(t, "gemini-key", "")
	var requests []string
	t.Setenv("SHELLRECAP_AI_URL", fakeLocal(t, true, &requests))

	result, err := Generate("stats", Options{Provider: Auto})
	if err != nil {
		t.Fatal(err)
	}
	if result.Target != (Target{Provider: Local, Model: "llama3.2"}) || len(result.Sections) != 1 {
		t.Errorf("result = %+v", result)
	}
	// The server's first model, and no key when none is set
	if strings.Join(requests, ",") != "GET /v1/models ,POST /v1/chat/completions " {
		t.Errorf("requests = %q", requests)
	}
}

func TestLocalWithoutStructuredOutputs(t *testing.T) {
	withKeys(t, "", "")
	var requests []string
	t.Setenv("SHELLRECAP_AI_URL", fakeLocal(t, false, &requests))
	t.Setenv("SHELLRECAP_AI_MODEL", "qwen3")
	t.Setenv("SHELLRECAP_AI_KEY", "local-key")

	result, err := Generate("stats", Options{Provider: Local})
	if err != nil {
		t.Fatal(err)
	}
	if result.Target.Model != "qwen3" {
		t.Errorf("model = %q, want the one from SHELLRECAP_AI_MODEL", result.Target.Model)
	}
	want := "POST /v1/chat/completions Bearer local-key,POST /v1/chat/completions Bearer local-key"
	if strings.Join(requests, ",") != want {
		t.Errorf("requests = %q, want a retry without response_format", requests)
	}
}

func TestLocalURLMustBeSafe(t *testing.T) {
	for raw, ok := range map[string]bool{
		"http://localhost:11434/v1":      true,
		"http://127.0.0.1:1234/v1":       true,
		"http://[::1]:8080/v1":           true,
		"https://openrouter.example/api": true,
		"http://192.168.1.20:11434/v1":   false, // the stats and key would cross the network in the clear
		"ftp://localhost/v1":             false,
		"localhost:11434":                false,
	} {
		if _, err := checkLocalURL(raw); (err == nil) != ok {
			t.Errorf("checkLocalURL(%q) = %v", raw, err)
		}
	}
	withKeys(t, "", "")
	t.Setenv("SHELLRECAP_AI_URL", "http://192.168.1.20:11434/v1")
	if err := ValidateOptions(Options{Provider: Local}); err == nil {
		t.Error("--provider local with a plain HTTP URL on the network was accepted")
	}
}

func TestLocalNeverFollowsRedirects(t *testing.T) {
	withKeys(t, "", "")
	var leaked bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = leaked || r.Header.Get("Authorization") != ""
	}))
	t.Cleanup(elsewhere.Close)
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirect.Close)
	t.Setenv("SHELLRECAP_AI_URL", redirect.URL+"/v1")
	t.Setenv("SHELLRECAP_AI_MODEL", "llama3.2")
	t.Setenv("SHELLRECAP_AI_KEY", "local-key")

	if _, err := Generate("stats", Options{Provider: Local}); err == nil {
		t.Error("a redirect was treated as an answer")
	}
	if leaked {
		t.Error("the key was sent to the server redirected to")
	}
}

func TestAutoWithoutLocal(t *testing.T) {
	withKeys(t, "gemini-key", "")
	for _, target := range Targets(Options{}) {
		if target.Provider == Local {
			t.Error("the local provider is tried without SHELLRECAP_AI_URL")
		}
	}
}

// With a local model set up, its being down never sends the summary to
// Gemini or Groq
func TestLocalNeverFallsBackToTheCloud(t *testing.T) {
	withKeys(t, "gemini-key", "groq-key")
	t.Setenv("SHELLRECAP_AI_URL", "http://127.0.0.1:1/v1")
	for _, target := range Targets(Options{}) {
		if target.Provider != Local {
			t.Errorf("%s would be asked with a local model set up", target)
		}
	}
	if _, err := Generate("stats", Options{}); err == nil {
		t.Error("a local model that's down gave slides")
	}
}
