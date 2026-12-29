package main

import (
	"encoding/json"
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
		narration, _, _ := llm.GenerateNarrationWithModel(State{}, nil, "", false)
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
	narration, _, err := llm.GenerateNarrationWithModel(State{}, nil, "", false)
	if err != nil || narration != remoteFallback {
		t.Errorf("empty remote reply: got %q, %v", narration, err)
	}

	// Local answers without text in auto mode: remote model
	llm = NewLLMClient(LLMConfig{
		BaseURL: remote.URL, APIKey: "test",
		LocalEnabled: true, LocalBaseURL: empty.URL, PreferredModel: "auto",
	})
	narration, _, err = llm.GenerateNarrationWithModel(State{}, nil, "", true)
	if err != nil || narration != "remote story" {
		t.Errorf("empty local reply: got %q, %v", narration, err)
	}
}

func TestPreferredModelSelection(t *testing.T) {
	local := newLLMServer(t, replyWith("local story"))
	remote := newLLMServer(t, replyWith("remote story"))
	broken := newLLMServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	})

	tests := []struct {
		name         string
		localEnabled bool
		preferred    string
		localURL     string
		useLocal     bool
		want         string
		wantLocal    bool
		wantErr      bool
	}{
		{"prefers local", true, "local", local.URL, false, "local story", true, false},
		{"prefers local but it is down", true, "local", broken.URL, false, "", false, true},
		{"auto uses local", true, "auto", local.URL, false, "local story", true, false},
		{"auto falls back to remote", true, "auto", broken.URL, false, "remote story", false, false},
		{"prefers remote", true, "remote", local.URL, false, "remote story", false, false},
		{"request asks for local", true, "remote", local.URL, true, "local story", true, false},
		{"local disabled", false, "auto", local.URL, true, "remote story", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			llm := NewLLMClient(LLMConfig{
				BaseURL: remote.URL, APIKey: "test",
				LocalEnabled: tt.localEnabled, LocalBaseURL: tt.localURL, PreferredModel: tt.preferred,
			})
			got, usedLocal, err := llm.GenerateNarrationWithModel(State{}, nil, "", tt.useLocal)
			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want || usedLocal != tt.wantLocal {
				t.Errorf("got %q (local %v), want %q (local %v)", got, usedLocal, tt.want, tt.wantLocal)
			}
		})
	}
}

func TestZeroTemperatureIsSent(t *testing.T) {
	var temperature *float64
	server := newLLMServer(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Temperature *float64 `json:"temperature"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("bad request body: %v", err)
		}
		temperature = body.Temperature
		replyWith("story")(w, r)
	})

	llm := NewLLMClient(LLMConfig{
		BaseURL: server.URL, APIKey: "test",
		LocalEnabled: true, LocalBaseURL: server.URL, PreferredModel: "remote",
	})
	for _, useLocal := range []bool{false, true} {
		temperature = nil
		if _, _, err := llm.GenerateNarrationWithModel(State{}, nil, "", useLocal); err != nil {
			t.Fatal(err)
		}
		if temperature == nil || *temperature > 0.001 {
			t.Errorf("useLocal=%v: temperature 0 was not sent", useLocal)
		}
	}
}

func TestDMAssistantEmptyReplyFallsBack(t *testing.T) {
	server := newLLMServer(t, replyWith(""))
	dm := NewDMAssistant(NewLLMClient(LLMConfig{BaseURL: server.URL, APIKey: "test"}))

	if resp, err := dm.ChatWithDM(DMChatRequest{}); err == nil {
		t.Errorf("chat: empty reply reported as success: %+v", resp)
	}
	if resp, err := dm.SuggestCharacterBuild("sneaky"); err == nil {
		t.Errorf("build: empty reply reported as success: %+v", resp)
	}
	backstory, err := dm.GenerateCharacterBackstory("Tess", &dm.races[0], &dm.classes[0])
	if err != nil || backstory == "" {
		t.Errorf("backstory: got %q, %v", backstory, err)
	}
}

func TestCombatActionContext(t *testing.T) {
	cleric, fighter := &Character{Name: "Cleric"}, &Character{Name: "Fighter"}

	if got, want := combatActionContext(Action{Kind: "Attack"}, cleric, fighter), "Combat Action: Attack - Cleric attacks Fighter"; got != want {
		t.Errorf("attack: got %q, want %q", got, want)
	}
	if got, want := combatActionContext(Action{Kind: "Ability"}, cleric, fighter), "Combat Action: Ability - Cleric targets Fighter"; got != want {
		t.Errorf("healing ability: got %q, want %q", got, want)
	}
	if got, want := combatActionContext(Action{Kind: "Defend"}, cleric, nil), "Combat Action: Defend"; got != want {
		t.Errorf("no target: got %q, want %q", got, want)
	}
}
