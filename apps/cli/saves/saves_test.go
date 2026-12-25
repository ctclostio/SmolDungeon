package saves

import (
	"os"
	"path/filepath"
	"testing"

	"smoldungeon-cli/engine"
)

func TestSaveGameReplacesFileInsteadOfTruncating(t *testing.T) {
	dir := t.TempDir()
	if err := SaveGame(dir, "game", "test", engine.State{Round: 1}, nil); err != nil {
		t.Fatal(err)
	}
	// A second link to the file keeps the first save's content only if the
	// next save goes to a new file rather than overwriting this one in place
	backup := filepath.Join(dir, "backup.json")
	if err := os.Link(filepath.Join(dir, "game.json"), backup); err != nil {
		t.Skipf("hard links not supported: %v", err)
	}
	if err := SaveGame(dir, "game", "test", engine.State{Round: 2}, nil); err != nil {
		t.Fatal(err)
	}

	for name, round := range map[string]int{"backup": 1, "game": 2} {
		save, err := LoadGame(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		if save.State.Round != round {
			t.Errorf("%s: round = %d, want %d", name, save.State.Round, round)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func TestAutoSaveNameWithScenarioPath(t *testing.T) {
	dir := t.TempDir()
	// As in: play --scenario ../../../scenarios/bandit-leader
	name := AutoSaveName("../../../scenarios/bandit-leader")
	if err := SaveGame(dir, name, "test", engine.State{Round: 3}, nil); err != nil {
		t.Fatal(err)
	}
	list, err := ListSaves(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != name {
		t.Errorf("save %q is not listed: %+v", name, list)
	}

	if got := AutoSaveName("goblin-ambush"); got != "auto_goblin-ambush" {
		t.Errorf("AutoSaveName(goblin-ambush) = %q", got)
	}
}
