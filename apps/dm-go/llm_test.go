package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const remoteFallback = "The battle rages on with intense combat!"

// newLLMServer starts a chat completions stand-in that passes each request to handler.
func newLLMServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func TestRemoteModelTimesOut(t *testing.T) {
	oldTimeout := remoteTimeout
	remoteTimeout = 50 * time.Millisecond
	defer func() { remoteTimeout = oldTimeout }()

	release := make(chan struct{})
	server := newLLMServer(t, func(w http.ResponseWriter, r *http.Request) { <-release })
	defer close(release)

	llm := NewLLMClient(LLMConfig{BaseURL: server.URL, APIKey: "test", Model: "remote"})

	done := make(chan string, 1)
	go func() {
		narration, _ := llm.GenerateNarrationWithModel(State{}, nil, "", false)
		done <- narration
	}()

	select {
	case narration := <-done:
		if narration != remoteFallback {
			t.Errorf("expected fallback narration, got %q", narration)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request to a stalled remote model never returned")
	}
}
