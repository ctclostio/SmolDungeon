package main

import (
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

// newTestApp wires the real routes to an in-memory store.
func newTestApp(t *testing.T) *fiber.App {
	t.Helper()

	var err error
	if templateEngine, err = NewTemplateEngine(); err != nil {
		t.Fatalf("template engine: %v", err)
	}
	scenarioDir = "../../scenarios"
	eventStore = NewMemoryEventStore()
	stateManager = NewStateManager()
	aiDecisionMaker = NewAIDecisionMaker()
	llmClient = NewLLMClient(LLMConfig{APIKey: "test"})
	dmAssistant = NewDMAssistant(llmClient)
	initializeServices()

	return setupFiberApp()
}

// send performs a request and returns the status code and body.
func send(t *testing.T, app *fiber.App, method, path, contentType, body string) (int, string) {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: read body: %v", method, path, err)
	}
	return resp.StatusCode, string(data)
}

func TestSessionSurvivesLaterRequests(t *testing.T) {
	app := newTestApp(t)
	const sessionID = "11111111-aaaa-bbbb-cccc-000000000001"
	stateManager.SetState(sessionID, duelState())

	if code, body := send(t, app, "POST", "/game/"+sessionID+"/action", "application/json", `{"action":"defend"}`); code != http.StatusOK {
		t.Fatalf("action: status %d, body %s", code, body)
	}
	// A request with a different path must not disturb the stored session ID.
	send(t, app, "GET", "/sessions/zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", "", "")

	if code, _ := send(t, app, "GET", "/sessions/"+sessionID, "", ""); code != http.StatusOK {
		t.Errorf("session lost after an unrelated request: status %d", code)
	}
	if _, ok := stateManager.GetAllStates()[sessionID]; !ok {
		t.Errorf("stored session ID was corrupted")
	}
}

// duelState is one player against two enemies, with the player to move.
func duelState() State {
	fighter := Character{
		ID: "player", Name: "Fighter", IsPlayer: true,
		Stats:   Stat{HP: 500, MaxHP: 500, Attack: 30, Defense: 4, Speed: 5},
		Weapons: []Weapon{{ID: "sword", Name: "Sword", Damage: 8}, {ID: "bow", Name: "Bow", Damage: 6}},
		Abilities: []Ability{
			{ID: "smash", Name: "Smash", Cooldown: 3, Effect: "damage", Power: 5},
			{ID: "rest", Name: "Rest", Cooldown: 3, Effect: "heal", Power: 5},
		},
		Items:            []Item{{ID: "bomb", Name: "Smoke Bomb"}, {ID: "potion", Name: "Health Potion"}},
		AbilityCooldowns: map[string]int{},
	}
	first := Character{ID: "first", Name: "Warrior", Stats: Stat{HP: 200, MaxHP: 200}, AbilityCooldowns: map[string]int{}}
	second := Character{ID: "second", Name: "Archer", Stats: Stat{HP: 200, MaxHP: 200}, AbilityCooldowns: map[string]int{}}

	return State{
		Round:      1,
		Characters: []Character{fighter, first, second},
		TurnOrder:  []ID{"player", "first", "second"},
	}
}

func decode(t *testing.T, body string, v interface{}) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), v); err != nil {
		t.Fatalf("invalid JSON %q: %v", body, err)
	}
}

func TestDemoServerRoutes(t *testing.T) {
	t.Setenv("SCENARIO_DIR", "../../scenarios")
	gameService, sessionService, scenarioService = nil, nil, nil
	app := newDemoApp()

	for _, path := range []string{"/", "/scenarios", "/scenarios-page", "/game/demo-session", "/sessions/demo-session"} {
		if code, body := send(t, app, "GET", path, "", ""); code != http.StatusOK {
			t.Errorf("GET %s: status %d, body %s", path, code, body)
		}
	}
	if code, body := send(t, app, "POST", "/sessions", "application/json", `{}`); code != http.StatusOK {
		t.Errorf("POST /sessions: status %d, body %s", code, body)
	}
}

func TestFrameworkErrorsKeepTheirStatus(t *testing.T) {
	for name, app := range map[string]*fiber.App{"server": newTestApp(t), "demo": newDemoApp()} {
		if code, body := send(t, app, "GET", "/no-such-page", "", ""); code != http.StatusNotFound {
			t.Errorf("%s: unknown path: status %d, body %s", name, code, body)
		}
		if code, body := send(t, app, "GET", "/ws/demo-session", "", ""); code != http.StatusUpgradeRequired {
			t.Errorf("%s: plain GET on websocket route: status %d, body %s", name, code, body)
		}
	}
}

func TestStartingUnknownScenario(t *testing.T) {
	app := newTestApp(t)
	const jsonType, formType = "application/json", "application/x-www-form-urlencoded"

	tests := []struct {
		name, path, contentType, body string
		want                          int
	}{
		{"unknown scenario", "/sessions", jsonType, `{"scenarioName":"no-such"}`, http.StatusNotFound},
		{"path in scenario name", "/sessions", jsonType, `{"scenarioName":"../secret"}`, http.StatusBadRequest},
		{"malformed JSON", "/sessions", jsonType, `{"scenarioName":"bandit-leader"`, http.StatusBadRequest},
		{"wrong field type", "/sessions", jsonType, `{"scenarioName":7}`, http.StatusBadRequest},
		{"empty body", "/sessions", "", "", http.StatusOK},
		{"unknown scenario in form", "/game/start", formType, "scenario=no-such", http.StatusNotFound},
	}
	for _, tt := range tests {
		code, body := send(t, app, "POST", tt.path, tt.contentType, tt.body)
		if code != tt.want {
			t.Errorf("%s: status %d, want %d (body %.120s)", tt.name, code, tt.want, body)
		}
		if strings.Contains(body, ".yaml") {
			t.Errorf("%s: response exposes a file path: %s", tt.name, body)
		}
	}
	if n := stateManager.GetStateCount(); n != 1 {
		t.Errorf("%d sessions created, want 1", n)
	}
}

func TestGameActionUsesRequestedChoices(t *testing.T) {
	app := newTestApp(t)
	act := func(body string) (int, State, string) {
		stateManager.SetState("choices", duelState())
		code, resp := send(t, app, "POST", "/game/choices/action", "application/json", body)
		var result struct {
			State State    `json:"state"`
			Logs  []string `json:"logs"`
		}
		decode(t, resp, &result)
		return code, result.State, strings.Join(result.Logs, "\n")
	}

	// Attack 30 against defense 0 always hits
	_, state, logs := act(`{"action":"attack","target":"second","weapon":"bow"}`)
	if hp := GetCharacterByID(state, "first").Stats.HP; hp != 200 {
		t.Errorf("attack on second damaged first (HP %d)", hp)
	}
	if hp := GetCharacterByID(state, "second").Stats.HP; hp >= 200 {
		t.Errorf("attack did not damage the requested target")
	}
	if !strings.Contains(logs, "with Bow") {
		t.Errorf("attack did not use the requested weapon: %s", logs)
	}

	_, state, _ = act(`{"action":"ability","ability":"smash","target":"second"}`)
	if hp := GetCharacterByID(state, "second").Stats.HP; hp >= 200 {
		t.Errorf("ability did not damage the requested target")
	}
	if _, _, logs = act(`{"action":"ability","ability":"rest"}`); !strings.Contains(logs, "uses Rest") {
		t.Errorf("requested ability was not used: %s", logs)
	}
	if _, _, logs = act(`{"action":"item","item":"potion"}`); !strings.Contains(logs, "uses Health Potion") {
		t.Errorf("requested item was not used: %s", logs)
	}

	for _, body := range []string{
		`{"action":"attack","target":"nobody"}`,
		`{"action":"attack","weapon":"axe"}`,
		`{"action":"ability","ability":"fly"}`,
		`{"action":"item","item":"rope"}`,
	} {
		if code, _, _ := act(body); code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", body, code)
		}
	}

	// Without choices the server still picks for the player
	if code, state, _ := act(`{"action":"attack"}`); code != http.StatusOK || GetCharacterByID(state, "first").Stats.HP >= 200 {
		t.Errorf("default attack: status %d, first enemy not hit", code)
	}
}

func TestSessionsOverviewCountsRunningGames(t *testing.T) {
	app := newTestApp(t)
	finished := duelState()
	finished.IsComplete = true
	stateManager.SetState("running", duelState())
	stateManager.SetState("finished", finished)

	var got map[string]int
	_, body := send(t, app, "GET", "/sessions", "", "")
	decode(t, body, &got)
	if got["activeSessions"] != 1 || got["totalSessions"] != 2 {
		t.Errorf("got %v, want 1 active of 2 total", got)
	}
}

func TestCreateCharacterRejectsUnplayableStats(t *testing.T) {
	app := newTestApp(t)
	tests := []struct {
		stats string
		want  int
	}{
		{`{"attack":12}`, http.StatusBadRequest}, // no HP: defeated from the start
		{`{"hp":-5,"maxHp":10}`, http.StatusBadRequest},
		{`{"hp":50,"maxHp":10}`, http.StatusBadRequest},
		{`{"hp":20,"maxHp":20,"attack":3}`, http.StatusOK},
	}
	for _, tt := range tests {
		body := `{"name":"Ada","raceId":"elf","classId":"wizard","backstory":"x","stats":` + tt.stats + `}`
		if code, resp := send(t, app, "POST", "/characters/create", "application/json", body); code != tt.want {
			t.Errorf("stats %s: status %d, want %d (body %.120s)", tt.stats, code, tt.want, resp)
		}
	}
}

func TestScenarioListIsArrayWhenEmpty(t *testing.T) {
	app := newTestApp(t)
	scenarioService = NewScenarioService(t.TempDir())
	if code, body := send(t, app, "GET", "/scenarios", "", ""); code != http.StatusOK || body != "[]" {
		t.Errorf("status %d, body %s, want []", code, body)
	}
}

func TestHomePageFallbackIsHTML(t *testing.T) {
	app := newTestApp(t)
	templateEngine = &TemplateEngine{templates: template.New("empty")} // has no home.html
	resp, err := app.Test(httptest.NewRequest("GET", "/", nil), -1)
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("fallback page is sent as %q", got)
	}
}

func TestDemoRestartWaitsForRunningTurn(t *testing.T) {
	newTestApp(t)
	app := newDemoApp()
	const sessionID = "demo-goblin-ambush"
	stateManager.SetState(sessionID, State{Round: 7})

	unlock := stateManager.LockSession(sessionID) // an enemy turn of the old game
	restarted := make(chan struct{})
	go func() {
		defer close(restarted)
		req := httptest.NewRequest("POST", "/game/start", strings.NewReader("scenario=goblin-ambush"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if _, err := app.Test(req, -1); err != nil {
			t.Errorf("restart: %v", err)
		}
	}()
	select {
	case <-restarted:
		t.Error("the game was restarted in the middle of a turn, which then overwrites it")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	<-restarted

	if state, _ := stateManager.GetState(sessionID); state.Round != 1 {
		t.Errorf("expected a new game, got round %d", state.Round)
	}
}
