package main

import (
	"path/filepath"
	"testing"
)

// storesUnderTest returns every event store implementation, freshly created.
func storesUnderTest(t *testing.T) map[string]EventStoreInterface {
	t.Helper()

	sqlite, err := NewEventStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Failed to open SQLite store: %v", err)
	}
	t.Cleanup(func() { sqlite.Close() })

	return map[string]EventStoreInterface{
		"sqlite": sqlite,
		"memory": NewMemoryEventStore(),
	}
}

// newStorageTestState returns round 1 with the characters acting in the given order.
func newStorageTestState(characters ...Character) State {
	state := State{Round: 1, Characters: characters}
	for _, char := range characters {
		state.TurnOrder = append(state.TurnOrder, char.ID)
	}
	state.CharacterMap = buildCharacterMap(&state)
	return state
}

func latestSnapshot(t *testing.T, store EventStoreInterface, sessionID string) State {
	t.Helper()

	snapshot, err := store.GetLatestSnapshot(sessionID)
	if err != nil {
		t.Fatalf("Failed to load snapshot: %v", err)
	}
	if snapshot == nil {
		t.Fatal("Expected a snapshot")
	}
	return *snapshot
}

func TestProcessAITurns_SnapshotsStateReachedByAI(t *testing.T) {
	for name, store := range storesUnderTest(t) {
		t.Run(name, func(t *testing.T) {
			player := createTestCharacter(true, "Hero")
			player.Stats.HP, player.Stats.MaxHP = 1000, 1000
			enemy := createTestCharacter(false, "Goblin")
			deadEnemy := createTestCharacter(false, "Dead Goblin")
			deadEnemy.Stats.HP = 0

			// The round always wraps after an enemy's turn
			state := newStorageTestState(player, enemy, deadEnemy)
			manager := NewStateManager()
			service := NewGameService(store, manager, NewAIDecisionMaker())
			if err := store.SaveSnapshot("s", state.Round, state); err != nil {
				t.Fatalf("Failed to save initial snapshot: %v", err)
			}

			resolution := ApplyAction(state, Action{Kind: "Defend", Actor: player.ID}, 1)
			if err := service.PersistResolution("s", resolution, state.Round); err != nil {
				t.Fatalf("Failed to persist resolution: %v", err)
			}
			final := service.ProcessAITurns("s", resolution).State
			if final.Round != 2 {
				t.Fatalf("Expected round 2 after the enemy turns, got %d", final.Round)
			}

			restored := latestSnapshot(t, store, "s")
			if restored.Round != final.Round || restored.CurrentTurn != final.CurrentTurn {
				t.Errorf("Snapshot is at round %d turn %d, game is at round %d turn %d",
					restored.Round, restored.CurrentTurn, final.Round, final.CurrentTurn)
			}
		})
	}
}

func TestPersistResolution_SnapshotsFinishedGame(t *testing.T) {
	for name, store := range storesUnderTest(t) {
		t.Run(name, func(t *testing.T) {
			player := createTestCharacter(true, "Hero")
			player.Stats.Speed = FleeDC // Fleeing always succeeds and ends the game
			state := newStorageTestState(player, createTestCharacter(false, "Goblin"))
			service := NewGameService(store, NewStateManager(), NewAIDecisionMaker())
			if err := store.SaveSnapshot("s", state.Round, state); err != nil {
				t.Fatalf("Failed to save initial snapshot: %v", err)
			}

			resolution := ApplyAction(state, Action{Kind: "Flee", Actor: player.ID}, 1)
			if !resolution.State.IsComplete {
				t.Fatal("Expected fleeing to end the game")
			}
			if err := service.PersistResolution("s", resolution, state.Round); err != nil {
				t.Fatalf("Failed to persist resolution: %v", err)
			}

			if !latestSnapshot(t, store, "s").IsComplete {
				t.Error("Finished game would be restored as still running")
			}
		})
	}
}
