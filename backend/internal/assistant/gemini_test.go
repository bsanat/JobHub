package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGeminiSendsSchemaAndPDF(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gemini-test:generateContent" || r.Header.Get("x-goog-api-key") != "k" {
			t.Errorf("path %s, key %q", r.URL.Path, r.Header.Get("x-goog-api-key"))
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"a\":"},{"text":"1}"}]},"finishReason":"STOP"}]}`))
	}))
	defer server.Close()
	g := NewGemini("k", "gemini-test")
	g.URL = server.URL + "/"
	text, err := g.Answer(context.Background(), "sys", "user", []byte("%PDF"), answerSchema)
	if err != nil || text != `{"a":1}` {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	config := got["generationConfig"].(map[string]any)
	if config["responseMimeType"] != "application/json" || config["responseJsonSchema"] == nil {
		t.Fatalf("generationConfig = %v", config)
	}
	parts := got["contents"].([]any)[0].(map[string]any)["parts"].([]any)
	if parts[0].(map[string]any)["inline_data"].(map[string]any)["mime_type"] != "application/pdf" || parts[1].(map[string]any)["text"] != "user" {
		t.Fatalf("parts = %v", parts)
	}
}

func TestGeminiErrors(t *testing.T) {
	for body, want := range map[string]error{
		`{"candidates":[{"content":{"parts":[]},"finishReason":"SAFETY"}]}`:                 ErrRefused,
		`{"promptFeedback":{"blockReason":"OTHER"}}`:                                        ErrRefused,
		`{"candidates":[{"content":{"parts":[{"text":"{"}]},"finishReason":"MAX_TOKENS"}]}`: ErrBadAnswer,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		g := NewGemini("k", "")
		g.URL = server.URL + "/"
		if _, err := g.Answer(context.Background(), "s", "u", nil, answerSchema); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", body, err, want)
		}
		server.Close()
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"status":"RESOURCE_EXHAUSTED","message":"quota"}}`))
	}))
	defer server.Close()
	g := NewGemini("k", "")
	g.URL = server.URL + "/"
	if _, err := g.Answer(context.Background(), "s", "u", nil, answerSchema); err == nil || errors.Is(err, ErrRefused) {
		t.Fatalf("err = %v", err)
	}
}

func TestGeminiSendsLowThinkingLevel(t *testing.T) {
	cfg := NewGemini("k", "").generationConfig(answerSchema)
	thinking, ok := cfg["thinkingConfig"].(map[string]any)
	if !ok || thinking["thinkingLevel"] != "low" {
		t.Fatalf("generationConfig = %v", cfg)
	}
	if NewGemini("k", "").Model != "gemini-flash-lite-latest" {
		t.Fatalf("default model changed")
	}
}

func TestGeminiFallsBackWhenOverloaded(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/main:generateContent" {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"status":"UNAVAILABLE","message":"high demand"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}]}`))
	}))
	defer server.Close()
	g := NewGemini("k", "main")
	g.Fallbacks = []string{"spare"}
	g.RetryDelay = time.Millisecond
	g.URL = server.URL + "/"
	if text, err := g.Answer(context.Background(), "s", "u", nil, answerSchema); err != nil || text != "ok" {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	// The busy first model is retried once, then the spare one answers.
	if len(paths) != 3 || paths[1] != "/main:generateContent" || paths[2] != "/spare:generateContent" {
		t.Fatalf("paths = %v", paths)
	}
}
