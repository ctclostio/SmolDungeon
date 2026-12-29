package main

import (
	"strings"
	"testing"
)

func newTestTemplateEngine(t *testing.T) *TemplateEngine {
	t.Helper()
	engine, err := NewTemplateEngine()
	if err != nil {
		t.Fatalf("NewTemplateEngine: %v", err)
	}
	return engine
}

func TestHomePageLinksToScenarioPicker(t *testing.T) {
	html, err := newTestTemplateEngine(t).RenderHomePage()
	if err != nil {
		t.Fatalf("RenderHomePage: %v", err)
	}
	// /scenarios is the JSON API, /scenarios-page is the page with the start forms.
	if !strings.Contains(html, `href="/scenarios-page"`) {
		t.Error("home page has no link to /scenarios-page")
	}
	if strings.Contains(html, `href="/scenarios"`) {
		t.Error("home page links to the JSON endpoint /scenarios")
	}
}

func gamePageTestState() State {
	player := Character{
		ID: "hero", Name: "Hero", IsPlayer: true,
		Stats: Stat{HP: 30, MaxHP: 30, Attack: 6, Defense: 4, Speed: 3},
	}
	enemy := Character{
		ID: "goblin", Name: "Goblin",
		Stats:    Stat{HP: 15, MaxHP: 15, Attack: 4, Defense: 2, Speed: 5},
		Position: Position{X: 1, Y: 1},
	}
	return State{
		Round:      1,
		Characters: []Character{player, enemy},
		TurnOrder:  []ID{"hero", "goblin"},
	}
}

func renderTestGamePage(t *testing.T, state State) string {
	t.Helper()
	html, err := newTestTemplateEngine(t).RenderGamePage(state, "test-session", isPlayerTurn(state))
	if err != nil {
		t.Fatalf("RenderGamePage: %v", err)
	}
	return html
}

func TestGamePageWebSocketUsesPageHost(t *testing.T) {
	html := renderTestGamePage(t, gamePageTestState())
	if strings.Contains(html, "localhost") {
		t.Error("game page hardcodes localhost, so it breaks on any other host or PORT")
	}
	if !strings.Contains(html, "location.host") {
		t.Error("game page does not build the WebSocket URL from the page's own host")
	}
}

func TestGamePageEmbedsStateAsObject(t *testing.T) {
	state := gamePageTestState()
	state.Characters[0].Name = "</script><b>"
	html := renderTestGamePage(t, state)
	if !strings.Contains(html, `let currentState = {"round":1,`) {
		t.Error("currentState is not embedded as a JavaScript object literal")
	}
	if strings.Contains(html, "</script><b>") {
		t.Error("character name breaks out of the script block")
	}
}

const hiddenActionButtons = `<div id="action-buttons" style="display: none;">`

func TestGamePageMarksUpCharactersForLiveUpdates(t *testing.T) {
	html := renderTestGamePage(t, gamePageTestState())
	for _, want := range []string{`data-character-id="hero"`, `data-character-id="goblin"`, `<span id="round">1</span>`} {
		if !strings.Contains(html, want) {
			t.Errorf("game page is missing %s, which its script updates", want)
		}
	}
	if strings.Contains(html, hiddenActionButtons) {
		t.Error("action buttons are hidden on the player's turn")
	}
}

func TestGamePageHidesActionButtonsWhenPlayerCannotAct(t *testing.T) {
	enemyTurn := gamePageTestState()
	enemyTurn.CurrentTurn = 1

	won := gamePageTestState()
	winner := "player"
	won.IsComplete = true
	won.Winner = &winner

	for name, state := range map[string]State{"enemy turn": enemyTurn, "combat over": won} {
		// Hidden rather than left out, so the script can show them later.
		if !strings.Contains(renderTestGamePage(t, state), hiddenActionButtons) {
			t.Errorf("%s: action buttons are not present and hidden", name)
		}
	}
}
