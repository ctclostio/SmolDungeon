package main

import (
	"errors"
	"testing"
)

// failingCreateStore is a store that cannot create sessions
type failingCreateStore struct {
	*MemoryEventStore
}

func (failingCreateStore) CreateSession(sessionID, name string) error {
	return errors.New("database is locked")
}

func TestCreateSessionFailureLeavesNoState(t *testing.T) {
	sm := NewStateManager()
	service := NewSessionService(failingCreateStore{NewMemoryEventStore()}, sm, "../../scenarios")

	if _, _, err := service.CreateSession("goblin-ambush"); err == nil {
		t.Fatal("expected an error")
	}
	if count := sm.GetStateCount(); count != 0 {
		t.Errorf("failed session is still counted as active: %d", count)
	}
}
