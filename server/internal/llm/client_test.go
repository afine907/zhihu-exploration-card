package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCompleteJSONStripsFence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer k" {
			t.Errorf("auth header=%q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		body, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"content": "```json\n{\"title\":\"x\"}\n```"}}},
			"usage":   map[string]int{"total_tokens": 12},
		})
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	c := New(srv.URL, "k", "m")
	var out struct {
		Title string `json:"title"`
	}
	usage, err := c.CompleteJSON(context.Background(), "s", "u", &out)
	if err != nil {
		t.Fatal(err)
	}
	if out.Title != "x" || usage.TotalTokens != 12 {
		t.Fatalf("out=%+v usage=%+v", out, usage)
	}
}

func TestCompleteJSONRetries429(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"ok\":true}"}}]}`))
	}))
	defer srv.Close()

	var out struct {
		OK bool `json:"ok"`
	}
	if _, err := New(srv.URL, "k", "m").CompleteJSON(context.Background(), "s", "u", &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || calls != 2 {
		t.Fatalf("ok=%v calls=%d", out.OK, calls)
	}
}

func TestCompleteJSONRejectsGarbage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"not json"}}]}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "k", "m")
	c.HTTP.Timeout = 2 * time.Second
	var out map[string]any
	_, err := c.CompleteJSON(context.Background(), "s", "u", &out)
	if err == nil || !strings.Contains(err.Error(), "valid json") {
		t.Fatalf("want invalid json error, got %v", err)
	}
}

func TestNotConfigured(t *testing.T) {
	if _, err := New("", "", "").CompleteJSON(context.Background(), "s", "u", &struct{}{}); err != ErrNotConfigured {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
}
