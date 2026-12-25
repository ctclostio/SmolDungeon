package main

import (
	"fmt"
	"path/filepath"
	"sync"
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

func TestGameService_RecordsEventsInTheRoundTheyHappened(t *testing.T) {
	for name, store := range storesUnderTest(t) {
		t.Run(name, func(t *testing.T) {
			enemy := createTestCharacter(false, "Goblin")
			player := createTestCharacter(true, "Hero")
			state := newStorageTestState(enemy, player)
			state.CurrentTurn = 1 // The player's action ends round 1
			service := NewGameService(store, NewStateManager(), NewAIDecisionMaker())

			player.Items = []Item{{ID: "potion", Name: "Health Potion"}}
			state.Characters[1] = player
			resolution := ApplyAction(state, Action{Kind: "UseItem", Actor: player.ID, Item: "potion"}, 1)
			if len(resolution.Events) == 0 || resolution.State.Round != 2 {
				t.Fatalf("Expected events and round 2, got %d events and round %d", len(resolution.Events), resolution.State.Round)
			}
			if err := service.PersistResolution("s", resolution, state.Round); err != nil {
				t.Fatalf("Failed to persist resolution: %v", err)
			}

			// The round 2 snapshot already contains them
			events, err := store.GetEvents("s", 2)
			if err != nil {
				t.Fatalf("Failed to get events: %v", err)
			}
			if len(events) != 0 {
				t.Errorf("Round 1 events were stored under round 2: %+v", events)
			}
			if events, _ = store.GetEvents("s", 1); len(events) != len(resolution.Events) {
				t.Errorf("Expected %d events from round 1, got %d", len(resolution.Events), len(events))
			}
		})
	}
}

func TestEventStore_GetEventsFiltersSessionAndRound(t *testing.T) {
	for name, store := range storesUnderTest(t) {
		t.Run(name, func(t *testing.T) {
			// "demo" is a prefix of the other session's ID
			store.AppendEvents("demo", 1, []Event{{Type: "damage"}})
			store.AppendEvents("demo", 2, []Event{{Type: "heal"}})
			store.AppendEvents("demo-session", 2, []Event{{Type: "flee"}})

			events, err := store.GetEvents("demo", 2)
			if err != nil {
				t.Fatalf("Failed to get events: %v", err)
			}
			if len(events) != 1 || events[0].Type != "heal" {
				t.Errorf("Expected only the round 2 event of the session, got %+v", events)
			}
		})
	}
}

func TestEventStore_GetSnapshotAtRound(t *testing.T) {
	for name, store := range storesUnderTest(t) {
		t.Run(name, func(t *testing.T) {
			for round := 1; round <= 4; round++ {
				if err := store.SaveSnapshot("s", round, State{Round: round}); err != nil {
					t.Fatalf("Failed to save snapshot: %v", err)
				}
			}

			state, err := store.GetSnapshotAtRound("s", 3)
			if err != nil || state == nil {
				t.Fatalf("Failed to get snapshot: %v, %v", state, err)
			}
			if state.Round != 3 {
				t.Errorf("Expected the round 3 snapshot, got round %d", state.Round)
			}
		})
	}
}

func TestEventStore_ConcurrentSessions(t *testing.T) {
	for name, store := range storesUnderTest(t) {
		t.Run(name, func(t *testing.T) {
			const sessions, rounds = 20, 10
			var wg sync.WaitGroup
			for i := 0; i < sessions; i++ {
				wg.Add(1)
				go func(id string) {
					defer wg.Done()
					for round := 1; round <= rounds; round++ {
						if err := store.AppendEvents(id, round, []Event{{Type: "damage"}}); err != nil {
							t.Errorf("Failed to append events: %v", err)
						}
						if err := store.SaveSnapshot(id, round, State{Round: round}); err != nil {
							t.Errorf("Failed to save snapshot: %v", err)
						}
					}
				}(fmt.Sprintf("session-%d-", i))
			}
			wg.Wait()

			for i := 0; i < sessions; i++ {
				id := fmt.Sprintf("session-%d-", i)
				if events, _ := store.GetEvents(id, 1); len(events) != rounds {
					t.Errorf("%s: expected %d events, got %d", id, rounds, len(events))
				}
				if state := latestSnapshot(t, store, id); state.Round != rounds {
					t.Errorf("%s: expected round %d, got %d", id, rounds, state.Round)
				}
			}
		})
	}
}

func TestNewEventStore_InMemorySharesOneDatabase(t *testing.T) {
	store, err := NewEventStore("")
	if err != nil {
		t.Fatalf("Failed to open in-memory store: %v", err)
	}
	defer store.Close()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			if err := store.CreateSession(id, "test"); err != nil {
				t.Errorf("Failed to create session: %v", err)
			}
			if err := store.AppendEvents(id, 1, []Event{{Type: "damage"}}); err != nil {
				t.Errorf("Failed to append events: %v", err)
			}
			if events, err := store.GetEvents(id, 1); err != nil || len(events) != 1 {
				t.Errorf("Expected 1 event, got %d (%v)", len(events), err)
			}
		}(fmt.Sprintf("session-%d", i))
	}
	wg.Wait()
}
