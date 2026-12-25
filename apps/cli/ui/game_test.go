package ui

import (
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
