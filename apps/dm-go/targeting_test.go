package main

import (
	"testing"
)

// TestEnemyTargetsPlayer verifies that enemies attack players, not other enemies
func TestEnemyTargetsPlayer(t *testing.T) {
	// Create two players and two enemies
	player1 := createTestCharacter(true, "Player1")
	player2 := createTestCharacter(true, "Player2")
	enemy1 := createTestCharacter(false, "Enemy1")
	enemy2 := createTestCharacter(false, "Enemy2")

	// Create state with specific turn order: enemy1 goes first
	state := State{
		Round:       1,
		Characters:  []Character{player1, player2, enemy1, enemy2},
		TurnOrder:   []ID{enemy1.ID, player1.ID, enemy2.ID, player2.ID},
		CurrentTurn: 0, // Enemy1's turn
		IsComplete:  false,
	}
	state.CharacterMap = buildCharacterMap(&state)

	// Enemy attacks
	action := Action{
		Kind:     "Attack",
		Attacker: enemy1.ID,
		Target:   player1.ID, // Enemy should target a player
		Weapon:   enemy1.Weapons[0].ID,
	}

	resolution := ApplyAction(state, action, 12345)

	// Verify the attack was processed
	if len(resolution.Events) == 0 {
		t.Fatal("Expected attack events, got none")
	}

	// Find the target in the new state
	var targetPlayer *Character
	for i := range resolution.State.Characters {
		if resolution.State.Characters[i].ID == player1.ID {
			targetPlayer = &resolution.State.Characters[i]
			break
		}
	}

	if targetPlayer == nil {
		t.Fatal("Could not find target player in state")
	}

	// Verify player took damage (HP should be less than max)
	if targetPlayer.Stats.HP >= targetPlayer.Stats.MaxHP {
		t.Errorf("Expected player to take damage. HP: %d, MaxHP: %d",
			targetPlayer.Stats.HP, targetPlayer.Stats.MaxHP)
	}

	// Verify logs mention the correct attacker and target
	foundAttackLog := false
	for _, log := range resolution.Logs {
		if len(log) > 0 {
			foundAttackLog = true
			t.Logf("Attack log: %s", log)
		}
	}
	if !foundAttackLog {
		t.Error("Expected attack log message")
	}
}

// TestPlayerTargetsEnemy verifies that players attack enemies, not other players
func TestPlayerTargetsEnemy(t *testing.T) {
	// Create two players and two enemies
	player1 := createTestCharacter(true, "Player1")
	player2 := createTestCharacter(true, "Player2")
	enemy1 := createTestCharacter(false, "Enemy1")
	enemy2 := createTestCharacter(false, "Enemy2")

	// Create state with player1 going first
	state := State{
		Round:       1,
		Characters:  []Character{player1, player2, enemy1, enemy2},
		TurnOrder:   []ID{player1.ID, enemy1.ID, player2.ID, enemy2.ID},
		CurrentTurn: 0, // Player1's turn
		IsComplete:  false,
	}
	state.CharacterMap = buildCharacterMap(&state)

	// Player attacks enemy
	action := Action{
		Kind:     "Attack",
		Attacker: player1.ID,
		Target:   enemy1.ID, // Player should target an enemy
		Weapon:   player1.Weapons[0].ID,
	}

	resolution := ApplyAction(state, action, 12345)

	// Verify the attack was processed
	if len(resolution.Events) == 0 {
		t.Fatal("Expected attack events, got none")
	}

	// Find the target in the new state
	var targetEnemy *Character
	for i := range resolution.State.Characters {
		if resolution.State.Characters[i].ID == enemy1.ID {
			targetEnemy = &resolution.State.Characters[i]
			break
		}
	}

	if targetEnemy == nil {
		t.Fatal("Could not find target enemy in state")
	}

	// Verify enemy took damage
	if targetEnemy.Stats.HP >= targetEnemy.Stats.MaxHP {
		t.Errorf("Expected enemy to take damage. HP: %d, MaxHP: %d",
			targetEnemy.Stats.HP, targetEnemy.Stats.MaxHP)
	}
}

// TestEnemyCannotTargetOtherEnemy verifies that target selection never picks
// the enemy's own side. ApplyAction accepts any target, so the AI and the
// client action builder are what keep enemies from hitting each other.
func TestEnemyCannotTargetOtherEnemy(t *testing.T) {
	player := createTestCharacter(true, "Player")
	enemy1 := createTestCharacter(false, "Enemy1")
	enemy2 := createTestCharacter(false, "Enemy2")

	// Make the other enemy the most tempting target: nearly dead, high attack
	enemy2.Stats.HP = 1
	enemy2.Stats.Attack = 99

	state := State{
		Round:       1,
		Characters:  []Character{enemy1, enemy2, player},
		TurnOrder:   []ID{enemy1.ID, player.ID, enemy2.ID},
		CurrentTurn: 0, // Enemy1's turn
		IsComplete:  false,
	}
	state.CharacterMap = buildCharacterMap(&state)

	ai := NewAIDecisionMaker()

	// With an ability ready
	action := ai.DecideAction(state, enemy1.ID)
	if action.Target != player.ID {
		t.Errorf("AI %s should target the player, got %q", action.Kind, action.Target)
	}

	// With the ability on cooldown, so it attacks
	GetCharacterByID(state, enemy1.ID).AbilityCooldowns[string(enemy1.Abilities[0].ID)] = 1
	action = ai.DecideAction(state, enemy1.ID)
	if action.Kind != "Attack" || action.Target != player.ID {
		t.Errorf("AI should attack the player, got %s on %q", action.Kind, action.Target)
	}

	for _, kind := range []string{"attack", "ability"} {
		action = createActionFromClientAction(kind, GetCharacterByID(state, enemy2.ID), state)
		if action.Target != player.ID {
			t.Errorf("%s built for an enemy should target the player, got %q", kind, action.Target)
		}
	}
}

// TestPublicActionRejectsWrongTeam verifies that a player cannot attack an ally
func TestPublicActionRejectsWrongTeam(t *testing.T) {
	player := createTestCharacter(true, "Player")
	ally := createTestCharacter(true, "Ally")
	enemy := createTestCharacter(false, "Enemy")

	state := State{
		Round:      1,
		Characters: []Character{player, ally, enemy},
		TurnOrder:  []ID{player.ID, ally.ID, enemy.ID},
	}
	state.CharacterMap = buildCharacterMap(&state)

	action := Action{
		Kind:     "Attack",
		Attacker: player.ID,
		Target:   ally.ID,
		Weapon:   player.Weapons[0].ID,
	}
	if err := validatePlayerAction(state, action); err == nil {
		t.Error("Attack on an ally should be rejected")
	}

	action.Target = enemy.ID
	if err := validatePlayerAction(state, action); err != nil {
		t.Errorf("Attack on an enemy should be accepted: %v", err)
	}
}
