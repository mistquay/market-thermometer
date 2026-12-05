package ai

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func setEnv(t *testing.T, base, model, key string) {
	t.Helper()
	t.Setenv(envBaseURL, base)
	t.Setenv(envModel, model)
	t.Setenv(envAPIKey, key)
}

func TestConfiguredRejectsMissingOrUnsafeEndpoints(t *testing.T) {
	for _, tc := range []struct {
		base, model string
		want        bool
	}{
		{"https://api.example.com/v1", "m", true},
		{"http://127.0.0.1:8000/v1/", "m", true},
		{"", "m", false},
		{"https://api.example.com/v1", " ", false},
		{"ftp://api.example.com/v1", "m", false},
		{"https://user:pass@api.example.com/v1", "m", false},
		{"api.example.com/v1", "m", false},
	} {
		setEnv(t, tc.base, tc.model, "")
		if got := Configured(); got != tc.want {
			t.Errorf("Configured(%q,%q)=%v want %v", tc.base, tc.model, got, tc.want)
		}
	}
	setEnv(t, "", "", "")
	if _, err := Complete(t.Context(), "sys", "in"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("unconfigured Complete: %v", err)
	}
}

func TestCompleteSendsChatRequestAndStripsFence(t *testing.T) {
	var got struct {
		Model    string              `json:"model"`
		Messages []map[string]string `json:"messages"`
	}
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "```json\n{\"ok\":true}\n```"}}}})
	}))
	defer srv.Close()
	setEnv(t, srv.URL+"/v1/", "fixture-model", "fixture-key")
	out, err := Complete(t.Context(), "system text", "user text")
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"ok":true}` {
		t.Fatalf("content = %q", out)
	}
	if path != "/v1/chat/completions" || auth != "Bearer fixture-key" || got.Model != "fixture-model" || len(got.Messages) != 2 ||
		got.Messages[0]["role"] != "system" || got.Messages[0]["content"] != "system text" || got.Messages[1]["content"] != "user text" {
		t.Fatalf("request path=%q auth=%q body=%+v", path, auth, got)
	}
}

func TestCompleteErrorsDoNotLeakUpstream(t *testing.T) {
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected = true }))
	defer target.Close()
	for name, handler := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "secret upstream detail", http.StatusBadGateway)
		},
		"empty": func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"choices":[]}`)) },
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusFound)
		},
	} {
		srv := httptest.NewServer(handler)
		setEnv(t, srv.URL, "m", "fixture-key")
		_, err := Complete(t.Context(), "s", "i")
		srv.Close()
		if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), srv.URL) {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	if redirected {
		t.Fatal("redirect was followed with the API key")
	}
}

func TestStripCodeFence(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                       "plain",
		"```\nbody\n```":              "body",
		"  ```markdown\r\nx\r\n```  ": "x",
		"```json\n{}\n``` trailing":   "```json\n{}\n``` trailing",
	} {
		if got := StripCodeFence(in); got != want {
			t.Errorf("StripCodeFence(%q)=%q want %q", in, got, want)
		}
	}
}
