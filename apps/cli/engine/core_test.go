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

func defend(state State, id ID) State {
	return ApplyAction(state, Action{Kind: "Defend", Actor: id}, 1).State
}

func defenseOf(state State, id ID) int {
	return GetCharacterByID(state, id).Stats.Defense
}

func TestDefendLastsUntilNextOwnTurn(t *testing.T) {
	for _, base := range []int{0, 2, 4, 5, 8} {
		state := testState(testCharacter("hero", true, base), testCharacter("goblin", false, 1), testCharacter("archer", false, 1))

		for round := 1; round <= 3; round++ {
			state = defend(state, "hero")
			if got := defenseOf(state, "hero"); got != base+DefenseBonus {
				t.Errorf("base %d, round %d: defense on goblin's turn = %d, want %d", base, round, got, base+DefenseBonus)
			}
			state = defend(state, "goblin")
			if got := defenseOf(state, "hero"); got != base+DefenseBonus {
				t.Errorf("base %d, round %d: defense on archer's turn = %d, want %d", base, round, got, base+DefenseBonus)
			}
			state = defend(state, "archer")
			if got := defenseOf(state, "hero"); got != base {
				t.Errorf("base %d, round %d: defense on own next turn = %d, want %d", base, round, got, base)
			}
		}
	}
}

func TestHighBaseDefenseDoesNotDecay(t *testing.T) {
	state := testState(testCharacter("hero", true, 3), testCharacter("knight", false, 9))
	for i := 0; i < 3; i++ {
		state = ApplyAction(state, Action{Kind: "Attack", Attacker: "hero", Target: "knight", Weapon: "hero-weapon"}, 1).State
		if got := defenseOf(state, "knight"); got != 9 {
			t.Fatalf("knight defense after attack %d = %d, want 9", i+1, got)
		}
	}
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
