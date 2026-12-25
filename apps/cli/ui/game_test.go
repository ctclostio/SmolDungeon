package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"smoldungeon-cli/engine"

	tea "github.com/charmbracelet/bubbletea"
)

func testChar(name string, isPlayer bool, hp int) engine.Character {
	return engine.Character{
		ID:       engine.ID(name),
		Name:     name,
		IsPlayer: isPlayer,
		Stats:    engine.Stat{HP: hp, MaxHP: 1000, Attack: 5, Defense: 2, Speed: 5},
		Weapons:  []engine.Weapon{{ID: engine.ID(name + "-w"), Name: "Sword", Damage: 5}},
	}
}

func testState(chars ...engine.Character) engine.State {
	state := engine.State{Round: 1, Characters: chars}
	for _, c := range chars {
		state.TurnOrder = append(state.TurnOrder, c.ID)
	}
	return state
}

// send passes one message to the model and returns the updated model and command
func send(m GameModel, msg tea.Msg) (GameModel, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(GameModel), cmd
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

var (
	enterKey = tea.KeyMsg{Type: tea.KeyEnter}
	saveKey  = tea.KeyMsg{Type: tea.KeyCtrlS}
	quitKey  = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}
)

func TestGameOverScreenStaysUntilDismissed(t *testing.T) {
	won := testState(testChar("Hero", true, 1000), testChar("Goblin", false, 0))
	won.IsComplete = true
	winner := "player"
	won.Winner = &winner

	m := NewGameModel(testState(testChar("Hero", true, 1000), testChar("Goblin", false, 1)), "test", t.TempDir(), false)
	m, cmd := send(m, actionResultMsg{state: won, logs: []string{"Goblin has been defeated!"}})
	if isQuit(cmd) {
		t.Fatal("game quit before the result could be read")
	}
	if view := m.View(); !strings.Contains(view, "VICTORY") {
		t.Errorf("view does not show the result:\n%s", view)
	}

	if _, cmd = send(m, enterKey); !isQuit(cmd) {
		t.Error("enter should leave the game over screen")
	}
	if _, cmd = send(m, quitKey); !isQuit(cmd) {
		t.Error("q should leave the game over screen")
	}
}

func TestEnterIgnoredWhileActionIsResolving(t *testing.T) {
	m := NewGameModel(testState(testChar("Hero", true, 1000), testChar("Goblin", false, 1000)), "test", t.TempDir(), false)

	m, _ = send(m, enterKey)       // choose Attack
	m, first := send(m, enterKey)  // choose the target
	m, second := send(m, enterKey) // impatient second press
	if first == nil {
		t.Fatal("attack was not started")
	}
	if second != nil {
		t.Fatal("a second action was started from the same turn")
	}

	m, _ = send(m, first())
	m, _ = send(m, enterKey)
	if _, cmd := send(m, enterKey); cmd == nil {
		t.Error("input should work again on the next turn")
	}
}

func TestDefeatedCharactersDoNotAct(t *testing.T) {
	state := testState(testChar("Hero", true, 1000), testChar("Dead Goblin", false, 0), testChar("Goblin", false, 1000))
	state.CurrentTurn = 1

	next, logs := resolveAITurns(state)
	if current := engine.GetCurrentCharacter(next); current == nil || current.Name != "Hero" {
		t.Fatalf("expected Hero's turn, got %+v", current)
	}
	for _, line := range logs {
		if strings.Contains(line, "Dead Goblin") {
			t.Errorf("defeated character acted: %q", line)
		}
	}
}

func TestPlayerNeverControlsEnemies(t *testing.T) {
	chars := []engine.Character{testChar("Hero", true, 1000)}
	for i := 0; i < 12; i++ {
		chars = append(chars, testChar(fmt.Sprintf("Goblin %d", i), false, 0))
	}
	chars[12].Stats.HP = 1000
	state := testState(chars...)
	state.CurrentTurn = 1

	next, _ := resolveAITurns(state)
	if current := engine.GetCurrentCharacter(next); current == nil || !current.IsPlayer {
		t.Fatalf("player was handed the turn of %+v", current)
	}
}

func TestSaveErrorsAreShownAndCleared(t *testing.T) {
	// A file where the save directory should be makes every save fail
	blocked := filepath.Join(t.TempDir(), "saves")
	if err := os.WriteFile(blocked, nil, 0644); err != nil {
		t.Fatal(err)
	}
	state := testState(testChar("Hero", true, 1000), testChar("Goblin", false, 1000))
	m := NewGameModel(state, "test", blocked, true)

	m, _ = send(m, actionResultMsg{state: state})
	if !strings.Contains(m.View(), "save failed") {
		t.Error("failed auto-save was not reported")
	}

	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	m, _ = send(m, saveKey)
	if strings.Contains(m.View(), "save failed") {
		t.Error("error is still shown after a successful save")
	}
}

func TestViewFitsTerminalHeight(t *testing.T) {
	m := NewGameModel(testState(
		testChar("Hero", true, 1000), testChar("Goblin", false, 1000), testChar("Archer", false, 1000),
	), "test", t.TempDir(), false)
	for i := 0; i < 5; i++ {
		m.logs = append(m.logs, "Hero misses Goblin!")
	}

	m, _ = send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	view := m.View()
	if lines := strings.Count(view, "\n") + 1; lines > 24 {
		t.Errorf("view is %d lines high on a 24-line terminal", lines)
	}
	for _, want := range []string{"Hero", "Goblin", "Archer", "1000/1000", "Attack"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}

	m, _ = send(m, tea.WindowSizeMsg{Width: 80, Height: 60})
	if !strings.Contains(m.View(), "Weapon: ") {
		t.Error("a tall terminal should keep the full panels")
	}
}

func TestSavedLogsAreRestored(t *testing.T) {
	m := NewGameModel(testState(testChar("Hero", true, 1000), testChar("Goblin", false, 1000)), "test", t.TempDir(), false)
	m = m.WithSavedLogs([]string{"Goblin misses Hero!"})
	if !strings.Contains(m.View(), "Goblin misses Hero!") {
		t.Error("saved combat log is not shown")
	}
}

func TestFleeingIsNotShownAsVictory(t *testing.T) {
	hero := testChar("Hero", true, 1000)
	hero.Stats.Speed = engine.FleeDC // fleeing always succeeds
	m := NewGameModel(testState(hero, testChar("Goblin", false, 1000)), "test", t.TempDir(), false)
	m.cursor = 2 // Flee

	m, cmd := send(m, enterKey)
	if cmd == nil {
		t.Fatal("flee was not started")
	}
	m, _ = send(m, cmd())
	if view := m.View(); strings.Contains(view, "VICTORY") || !strings.Contains(view, "ESCAPED") {
		t.Errorf("fleeing from a living enemy should be shown as an escape:\n%s", view)
	}
}
