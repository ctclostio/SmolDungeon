package main

import (
	"fmt"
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

// replyWith answers every request with a completion holding content.
func replyWith(content string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":%q},"finish_reason":"stop"}]}`, content)
	}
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

func TestEmptyNarrationFallsBack(t *testing.T) {
	empty := newLLMServer(t, replyWith(""))
	remote := newLLMServer(t, replyWith("remote story"))

	// Remote answers without text: canned narration
	llm := NewLLMClient(LLMConfig{BaseURL: empty.URL, APIKey: "test"})
	narration, err := llm.GenerateNarrationWithModel(State{}, nil, "", false)
	if err != nil || narration != remoteFallback {
		t.Errorf("empty remote reply: got %q, %v", narration, err)
	}

	// Local answers without text in auto mode: remote model
	llm = NewLLMClient(LLMConfig{
		BaseURL: remote.URL, APIKey: "test",
		LocalEnabled: true, LocalBaseURL: empty.URL, PreferredModel: "auto",
	})
	narration, err = llm.GenerateNarrationWithModel(State{}, nil, "", true)
	if err != nil || narration != "remote story" {
		t.Errorf("empty local reply: got %q, %v", narration, err)
	}
}
