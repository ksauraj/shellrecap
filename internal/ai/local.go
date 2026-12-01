// internal/ai/local.go
package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Local is a model served with an OpenAI-compatible API, by Ollama, LM
// Studio, llama.cpp or the like on your own machine, or any other server
// set with SHELLRECAP_AI_URL
const Local = "local"

// Settings for the local provider
const (
	localURLVar   = "SHELLRECAP_AI_URL"   // the API's base URL, ending in /v1
	localModelVar = "SHELLRECAP_AI_MODEL" // the model to ask
	localKeyVar   = "SHELLRECAP_AI_KEY"   // a key, for servers that want one
	// ollamaURL is used for --provider local when SHELLRECAP_AI_URL isn't
	// set
	ollamaURL = "http://localhost:11434/v1"
)

// localTimeout is longer than the hosted providers', since a model on a
// laptop can take a while
const localTimeout = 120 * time.Second

type localProvider struct{}

// localConfigured reports whether SHELLRECAP_AI_URL is set, which puts the
// local provider first in auto mode
func localConfigured() bool {
	return strings.TrimSpace(os.Getenv(localURLVar)) != ""
}

// LocalURL is the base URL of the local provider's API
func LocalURL() string {
	if u := strings.TrimSpace(os.Getenv(localURLVar)); u != "" {
		return strings.TrimRight(u, "/")
	}
	return ollamaURL
}

func (localProvider) available() bool { return true }

func (localProvider) defaultModels() []string {
	if m := strings.TrimSpace(os.Getenv(localModelVar)); m != "" {
		return []string{m}
	}
	// The server's first model, looked up when it's asked
	return []string{""}
}

// checkLocalURL refuses to send the stats, and any key, over plain HTTP
// to anything but this machine
func checkLocalURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("%s isn't a URL like %s", localURLVar, ollamaURL)
	}
	switch u.Scheme {
	case "https":
		return u, nil
	case "http":
		host := u.Hostname()
		if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
			return u, nil
		}
		return nil, fmt.Errorf("%s must use https unless it's on this machine", localURLVar)
	}
	return nil, fmt.Errorf("%s must start with http:// or https://", localURLVar)
}

func (p localProvider) do(method, path string, payload interface{}) ([]byte, int, error) {
	base, err := checkLocalURL(LocalURL())
	if err != nil {
		return nil, 0, err
	}
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, 0, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, base.String()+path, body)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := strings.TrimSpace(os.Getenv(localKeyVar)); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	// Never follow a redirect, which could hand the key to another host
	client := &http.Client{Timeout: localTimeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to reach %s: %v", base.Host, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return raw, resp.StatusCode, err
}

// firstModel asks the server which models it has and picks the first
func (p localProvider) firstModel() (string, error) {
	raw, status, err := p.do(http.MethodGet, "/models", nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", apiError("local", status, raw)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &list); err != nil || len(list.Data) == 0 || list.Data[0].ID == "" {
		return "", errors.New("the local server has no models; pull one or set " + localModelVar)
	}
	return list.Data[0].ID, nil
}

func (p localProvider) generate(model, system, user string) (string, error) {
	if model == "" {
		var err error
		if model, err = p.firstModel(); err != nil {
			return "", err
		}
	}
	payload := map[string]interface{}{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"response_format": map[string]interface{}{
			"type": "json_schema",
			"json_schema": map[string]interface{}{
				"name":   "recap_slides",
				"strict": true,
				"schema": slidesSchema,
			},
		},
	}
	raw, status, err := p.do(http.MethodPost, "/chat/completions", payload)
	if err == nil && status == http.StatusBadRequest {
		// Servers without structured outputs; the prompt asks for JSON
		delete(payload, "response_format")
		raw, status, err = p.do(http.MethodPost, "/chat/completions", payload)
	}
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", apiError("local", status, raw)
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("failed to decode response: %v", err)
	}
	if len(result.Choices) == 0 {
		return "", errors.New("the local server returned no choices")
	}
	return result.Choices[0].Message.Content, nil
}
