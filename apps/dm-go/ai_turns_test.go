package main

import (
	"fmt"
	"testing"
)

// TestProcessAITurnsReachesPlayerInLargeBattle verifies that a round with more
// enemies than the old fixed limit still ends on the player's turn.
func TestProcessAITurnsReachesPlayerInLargeBattle(t *testing.T) {
	player := createTestCharacter(true, "Hero")
	player.Stats.HP = 10000
	player.Stats.MaxHP = 10000

	characters := []Character{player}
	turnOrder := []ID{}
	for i := 0; i < 12; i++ {
		enemy := createTestCharacter(false, fmt.Sprintf("Goblin %d", i+1))
		characters = append(characters, enemy)
		turnOrder = append(turnOrder, enemy.ID)
	}
	turnOrder = append(turnOrder, player.ID)

	state := State{Round: 1, Characters: characters, TurnOrder: turnOrder}
	service := NewGameService(NewMemoryEventStore(), NewStateManager(), NewAIDecisionMaker())

	result := service.ProcessAITurns("large-battle", Resolution{State: state})

	current := GetCurrentCharacter(result.State)
	if current == nil || !current.IsPlayer {
		t.Fatalf("AI turns stopped before the player's turn, current turn: %d", result.State.CurrentTurn)
	}
}
