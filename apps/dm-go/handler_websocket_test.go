package main

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeWSConn records messages and, like the real connection, does not
// tolerate two writers at once
type fakeWSConn struct {
	writing    atomic.Bool
	overlapped atomic.Bool
	messages   atomic.Int32
	closed     atomic.Bool
	deadline   atomic.Bool
	writeErr   error
}

func (f *fakeWSConn) WriteJSON(v interface{}) error {
	if !f.writing.CompareAndSwap(false, true) {
		f.overlapped.Store(true)
	}
	time.Sleep(time.Millisecond)
	f.messages.Add(1)
	f.writing.Store(false)
	return f.writeErr
}

func (f *fakeWSConn) SetWriteDeadline(t time.Time) error {
	f.deadline.Store(!t.IsZero())
	return nil
}

func (f *fakeWSConn) Close() error {
	f.closed.Store(true)
	return nil
}

func TestBroadcastReachesEveryClientOfSession(t *testing.T) {
	const sessionID = "ws-two-tabs"
	first, second, other := &fakeWSConn{}, &fakeWSConn{}, &fakeWSConn{}
	firstClient := registerClient(sessionID, first)
	secondClient := registerClient(sessionID, second)
	otherClient := registerClient("ws-other-session", other)
	defer unregisterClient("ws-other-session", otherClient)

	broadcastGameUpdate(sessionID, State{Round: 1})
	if first.messages.Load() != 1 || second.messages.Load() != 1 {
		t.Errorf("expected one update per tab, got %d and %d", first.messages.Load(), second.messages.Load())
	}
	if other.messages.Load() != 0 {
		t.Error("client of another session received the update")
	}

	// Closing one tab must not cut off the other
	unregisterClient(sessionID, firstClient)
	broadcastGameUpdate(sessionID, State{Round: 2})
	if first.messages.Load() != 1 || second.messages.Load() != 2 {
		t.Errorf("expected only the open tab to be updated, got %d and %d", first.messages.Load(), second.messages.Load())
	}

	unregisterClient(sessionID, secondClient)
	if _, exists := clients[sessionID]; exists {
		t.Error("session without clients should be removed from the registry")
	}
}

func TestClientWritesDoNotOverlap(t *testing.T) {
	const sessionID = "ws-concurrent-writes"
	conn := &fakeWSConn{}
	client := registerClient(sessionID, conn)
	defer unregisterClient(sessionID, client)

	// An HTTP action broadcasts while the read loop answers the same client
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			broadcastGameUpdate(sessionID, State{Round: 1})
		}()
		go func() {
			defer wg.Done()
			client.send("reply")
		}()
	}
	wg.Wait()

	if conn.overlapped.Load() {
		t.Error("two goroutines wrote to the connection at the same time")
	}
	if got := conn.messages.Load(); got != 40 {
		t.Errorf("expected 40 messages, got %d", got)
	}
}

func TestFailedWriteClosesClient(t *testing.T) {
	const sessionID = "ws-stalled-client"
	conn := &fakeWSConn{writeErr: errors.New("i/o timeout")}
	client := registerClient(sessionID, conn)
	defer unregisterClient(sessionID, client)

	broadcastGameUpdate(sessionID, State{Round: 1})
	if !conn.deadline.Load() {
		t.Error("write had no deadline")
	}
	if !conn.closed.Load() {
		t.Error("connection should be closed after a failed write")
	}
}

// pooledWSConn becomes unusable when its handler returns, like the real connection
type pooledWSConn struct {
	*fakeWSConn
}

func TestSendAfterDisconnectIsRefused(t *testing.T) {
	const sessionID = "ws-closed-tab"
	conn := &pooledWSConn{&fakeWSConn{}}
	client := registerClient(sessionID, conn)

	// A broadcast picked this client just before its tab was closed
	unregisterClient(sessionID, client)
	conn.fakeWSConn = nil

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("send used a connection that was given back: %v", r)
		}
	}()
	if err := client.send("update"); err == nil {
		t.Error("expected an error when sending to a closed tab")
	}
}

func TestTabsClosingDuringBroadcasts(t *testing.T) {
	const sessionID = "ws-closing-tabs"
	stop := make(chan struct{})
	var tabs, broadcasts sync.WaitGroup
	for i := 0; i < 4; i++ {
		broadcasts.Add(1)
		go func() {
			defer broadcasts.Done()
			for {
				select {
				case <-stop:
					return
				default:
					broadcastGameUpdate(sessionID, State{Round: 1})
				}
			}
		}()
		tabs.Add(1)
		go func() {
			defer tabs.Done()
			for j := 0; j < 50; j++ {
				conn := &pooledWSConn{&fakeWSConn{}}
				client := registerClient(sessionID, conn)
				time.Sleep(time.Millisecond)
				unregisterClient(sessionID, client)
				conn.fakeWSConn = nil // a broadcast still using it now crashes
			}
		}()
	}
	tabs.Wait()
	close(stop)
	broadcasts.Wait()
}

func TestWebSocketActionsDoNotOverwriteTurns(t *testing.T) {
	setupGameActionTest(t)
	player := createTestCharacter(true, "Hero")
	player.Stats.HP, player.Stats.MaxHP = 1000, 1000
	enemy := createTestCharacter(false, "Goblin")
	enemy.Stats.HP, enemy.Stats.MaxHP = 1000, 1000

	const sessionID = "ws-parallel-actions"
	stateManager.SetState(sessionID, State{
		Round:      1,
		Characters: []Character{player, enemy},
		TurnOrder:  []ID{player.ID, enemy.ID},
	})

	// Two tabs of the same game, both acting at once
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		client := registerClient(sessionID, &fakeWSConn{})
		defer unregisterClient(sessionID, client)
		wg.Add(1)
		go func() {
			defer wg.Done()
			handleWebSocketAction(client, sessionID, "defend", actionChoices{})
		}()
	}
	wg.Wait()

	if state, _ := stateManager.GetState(sessionID); state.Round != 3 {
		t.Errorf("expected both turns to count and round 3 to start, got round %d", state.Round)
	}
}

func TestWebSocketActionUsesRequestedTarget(t *testing.T) {
	setupGameActionTest(t)
	const sessionID = "ws-choices"
	stateManager.SetState(sessionID, duelState())
	client := &wsClient{conn: &fakeWSConn{}}

	handleWebSocketAction(client, sessionID, "attack", actionChoices{Target: "second"})
	state, _ := stateManager.GetState(sessionID)
	if hp := GetCharacterByID(state, "first").Stats.HP; hp != 200 {
		t.Errorf("attack on second damaged first (HP %d)", hp)
	}
	if hp := GetCharacterByID(state, "second").Stats.HP; hp >= 200 {
		t.Error("attack did not damage the requested target")
	}

	handleWebSocketAction(client, sessionID, "attack", actionChoices{Target: "nobody"})
	if after, _ := stateManager.GetState(sessionID); after.Round != state.Round {
		t.Error("an attack on an unknown target should be rejected")
	}
}
