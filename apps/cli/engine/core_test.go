package engine

import (
	"strings"
	"testing"
)

func testCharacter(name string, isPlayer bool, defense int) Character {
	return Character{
		ID:       ID(name),
		Name:     name,
		IsPlayer: isPlayer,
		Stats:    Stat{HP: 30, MaxHP: 30, Attack: 5, Defense: defense, Speed: 5},
		Weapons:  []Weapon{{ID: ID(name + "-weapon"), Name: "Sword", Damage: 5}},
	}
}

// testState builds a state whose turn order is the order of the arguments.
func testState(chars ...Character) State {
	state := State{Round: 1, Characters: chars}
	for _, char := range chars {
		state.TurnOrder = append(state.TurnOrder, char.ID)
	}
	return state
}

func TestUseItemAppliesTheUsedItem(t *testing.T) {
	hero := testCharacter("hero", true, 3)
	hero.Stats.HP = 1
	hero.Items = []Item{
		{ID: "vial", Name: "Poison Vial", Type: "consumable"},
		{ID: "potion", Name: "Health Potion", Type: "consumable"},
		{ID: "bomb", Name: "Smoke Bomb", Type: "consumable"},
	}
	state := testState(hero, testCharacter("goblin", false, 1))

	potion := ApplyAction(state, Action{Kind: "UseItem", Actor: "hero", Item: "potion"}, 1)
	if got := GetCharacterByID(potion.State, "hero").Stats.HP; got <= 20 {
		t.Errorf("HP after Health Potion = %d, want more than 20", got)
	}
	if got := potion.Events[0].Item; got != "potion" {
		t.Errorf("item_used event names %q, want potion", got)
	}
	if logs := strings.Join(potion.Logs, "\n"); !strings.Contains(logs, "Health Potion") {
		t.Errorf("logs %q do not name Health Potion", logs)
	}

	vial := ApplyAction(state, Action{Kind: "UseItem", Actor: "hero", Item: "vial"}, 1)
	if got := GetCharacterByID(vial.State, "hero").Stats.HP; got != 1 {
		t.Errorf("HP after Poison Vial = %d, want 1", got)
	}
}
