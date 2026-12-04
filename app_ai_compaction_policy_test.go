package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ys-ll/uniterm/backend/store"
)

// The compaction path used to be the one AI entry point that applied neither
// the F-07 endpoint policy nor F-09a key resolution, so a hand-edited or
// synced http:// base URL shipped the whole transcript in plaintext and the
// masked key marker reached the provider verbatim.

// F-07: SummarizeAIContext must refuse an insecure / non-http(s) endpoint
// before dialing anything, exactly like ChatCompletion and FetchModels.
func TestSummarizeAIContextEnforcesEndpointPolicy(t *testing.T) {
	requestJSON := `{"model":"m","messages":[{"role":"user","content":"history"}]}`
	deny := newURLTestApp(t, false)

	for _, baseURL := range []string{"http://evil.example/v1", "ftp://example.com", "api.openai.com"} {
		if _, err := deny.SummarizeAIContext("", "sk-secret", baseURL, "m", "openai", "", "", "request", requestJSON, "", ""); err == nil {
			t.Fatalf("SummarizeAIContext(%q) must refuse before dialing", baseURL)
		} else if strings.Contains(err.Error(), "sk-secret") {
			t.Fatalf("error leaks the API key: %v", err)
		}
	}
}

// F-09a: the renderer only holds the masked marker, so compaction must resolve
// the stored key by model ID instead of sending "***" upstream.
func TestSummarizeAIContextResolvesStoredKey(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"handoff"}}]}`))
	}))
	defer server.Close()

	ss, err := store.NewSettingsStore(t.TempDir())
	if err != nil {
		t.Fatalf("settings store: %v", err)
	}
	ss.SetPasswordStore(testCipher{})
	st, err := ss.Load()
	if err != nil {
		t.Fatalf("load defaults: %v", err)
	}
	st.AI.Models = []store.AIModelConfig{{ID: "m1", Name: "one", APIKey: "sk-real"}}
	if err := ss.Save(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	a := &App{settingsStore: ss}

	requestJSON := `{"model":"m","messages":[{"role":"user","content":"history"}]}`
	got, err := a.SummarizeAIContext("m1", MaskedAPIKey, server.URL, "m", "openai", "", "", "request", requestJSON, "", "")
	if err != nil || got != "handoff" {
		t.Fatalf("summary = %q, %v", got, err)
	}
	if gotAuth != "Bearer sk-real" {
		t.Fatalf("Authorization = %q, want the stored key", gotAuth)
	}

	// An unknown model must fail closed instead of falling back to some other key.
	if _, err := a.SummarizeAIContext("nope", MaskedAPIKey, server.URL, "m", "openai", "", "", "request", requestJSON, "", ""); err == nil ||
		!strings.Contains(err.Error(), "API key not configured") {
		t.Fatalf("unknown model: %v", err)
	}
}

// Account protocols (GitHub Copilot, ChatGPT plan) pass an opaque local account
// ID and dial a fixed upstream endpoint: they must NOT be rejected by the F-07
// base-URL policy or by key resolution, while every other protocol still is.
func TestAccountProtocolsBypassEndpointPolicy(t *testing.T) {
	requestJSON := `{"model":"m","messages":[{"role":"user","content":"history"}]}`
	deny := newURLTestApp(t, false)

	// openai with an insecure URL is still refused.
	if _, err := deny.ChatCompletion("", "sk-secret", "http://evil.example/v1", "m", "{}", "openai", "", "", "", ""); err == nil ||
		!strings.Contains(err.Error(), "insecure") {
		t.Fatalf("openai must stay policy-enforced: %v", err)
	}
	if _, err := deny.FetchModels("", "sk-secret", "http://evil.example/v1", "openai", ""); err == nil ||
		!strings.Contains(err.Error(), "insecure") {
		t.Fatalf("FetchModels openai must stay policy-enforced: %v", err)
	}
	if _, err := deny.SummarizeAIContext("", "sk-secret", "http://evil.example/v1", "m", "openai", "", "", "request", requestJSON, "", ""); err == nil ||
		!strings.Contains(err.Error(), "insecure") {
		t.Fatalf("SummarizeAIContext openai must stay policy-enforced: %v", err)
	}

	// copilot / chatgpt never reach validateLLMBaseURL: in server mode both
	// managers refuse first, and on desktop they never dial baseURL at all.
	// The failure must therefore be about the account manager, never about the
	// (empty or insecure) base URL.
	for _, protocol := range []string{"copilot", "chatgpt"} {
		_, err := deny.ChatCompletion("", "account-1", "http://evil.example/v1", "m", "{}", protocol, "", "", "", "")
		if err == nil {
			t.Fatalf("%s: expected the account manager to be consulted", protocol)
		}
		if strings.Contains(err.Error(), "insecure") || strings.Contains(err.Error(), "base URL") {
			t.Fatalf("%s must bypass the endpoint policy, got %v", protocol, err)
		}
		if _, err := deny.FetchModels("", "account-1", "http://evil.example/v1", protocol, ""); err == nil ||
			strings.Contains(err.Error(), "insecure") || strings.Contains(err.Error(), "base URL") {
			t.Fatalf("FetchModels %s must bypass the endpoint policy, got %v", protocol, err)
		}
		if _, err := deny.SummarizeAIContext("", "account-1", "http://evil.example/v1", "m", protocol, "", "", "request", requestJSON, "", ""); err == nil ||
			strings.Contains(err.Error(), "insecure") || strings.Contains(err.Error(), "base URL") {
			t.Fatalf("SummarizeAIContext %s must bypass the endpoint policy, got %v", protocol, err)
		}
	}
}

// The compaction body must still be bounded and well-formed: an oversized or
// malformed request fails before any network or account work.
func TestSummarizeAIContextRejectsBadInput(t *testing.T) {
	a := &App{}
	if _, err := a.SummarizeAIContext("", "k", "https://api.openai.com/v1", "m", "openai", "", "", "", `{}`, "", ""); err == nil {
		t.Fatal("empty requestID must be rejected")
	}
	if _, err := a.SummarizeAIContext("", "k", "https://api.openai.com/v1", "m", "openai", "", "", "request", "not json", "", ""); err == nil {
		t.Fatal("malformed request JSON must be rejected")
	}
	oversized := `{"messages":[{"role":"user","content":"` + strings.Repeat("x", aiSummaryRequestMaxBytes) + `"}]}`
	if _, err := a.SummarizeAIContext("", "k", "https://api.openai.com/v1", "m", "openai", "", "", "request", oversized, "", ""); err == nil {
		t.Fatal("oversized request must be rejected")
	}
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(oversized), &payload); err != nil {
		t.Fatalf("test fixture is not valid JSON: %v", err)
	}
}
