package main

import (
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
)

// wsWriteTimeout bounds a single write, so that a client that stopped reading
// cannot block the game for everyone else.
const wsWriteTimeout = 5 * time.Second

var errClientDisconnected = errors.New("client disconnected")

// wsConn is the part of *websocket.Conn needed to send messages
type wsConn interface {
	WriteJSON(v interface{}) error
	SetWriteDeadline(t time.Time) error
	Close() error
}

// wsClient is one connected client. The WebSocket library allows only one
// writer at a time and panics otherwise, so all messages must go through send.
type wsClient struct {
	mu   sync.Mutex
	conn wsConn // nil once the client has disconnected
}

// send writes a message to the client and closes the connection on failure,
// which also ends its read loop
func (wc *wsClient) send(v interface{}) error {
	wc.mu.Lock()
	defer wc.mu.Unlock()

	if wc.conn == nil {
		return errClientDisconnected
	}
	err := wc.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	if err == nil {
		err = wc.conn.WriteJSON(v)
	}
	if err != nil {
		wc.conn.Close()
	}
	return err
}

// registerClient adds a connection to a session, next to any others it has
func registerClient(sessionID string, conn wsConn) *wsClient {
	client := &wsClient{conn: conn}

	clientsMutex.Lock()
	defer clientsMutex.Unlock()
	if clients[sessionID] == nil {
		clients[sessionID] = make(map[*wsClient]struct{})
	}
	clients[sessionID][client] = struct{}{}
	return client
}

// unregisterClient removes one connection from a session. The WebSocket library
// reuses the connection once its handler returns, while a broadcast may still
// hold the client, so this also waits for a running write and prevents later ones.
func unregisterClient(sessionID string, client *wsClient) {
	clientsMutex.Lock()
	delete(clients[sessionID], client)
	if len(clients[sessionID]) == 0 {
		delete(clients, sessionID)
	}
	clientsMutex.Unlock()

	client.mu.Lock()
	client.conn = nil
	client.mu.Unlock()
}

// handleWebSocket handles WebSocket connections for real-time game updates
func handleWebSocket(c *websocket.Conn) {
	sessionID := c.Params("sessionId")

	// Register client, clean up on disconnect
	client := registerClient(sessionID, c)
	defer func() {
		unregisterClient(sessionID, client)
		log.Printf("WebSocket client disconnected for session %s", sessionID)
	}()

	log.Printf("WebSocket client connected for session %s", sessionID)

	// Handle WebSocket messages
	for {
		var msg map[string]interface{}
		err := c.ReadJSON(&msg)
		if err != nil {
			log.Printf("WebSocket read error: %v", err)
			break
		}

		log.Printf("Received WebSocket message: %v", msg)

		// Check message type
		msgType, ok := msg["type"].(string)
		if !ok || msgType != "action" {
			continue
		}

		// Get action from message
		actionStr, ok := msg["action"].(string)
		if !ok {
			continue
		}

		choice := func(key string) ID {
			id, _ := msg[key].(string)
			return ID(id)
		}
		handleWebSocketAction(client, sessionID, actionStr, actionChoices{
			Target:  choice("target"),
			Weapon:  choice("weapon"),
			Ability: choice("ability"),
			Item:    choice("item"),
		})
	}
}

// handleWebSocketAction applies one player action and the AI turns that follow it
func handleWebSocketAction(client *wsClient, sessionID, actionStr string, choices actionChoices) {
	defer stateManager.LockSession(sessionID)()

	// Get current state
	state, exists := stateManager.GetState(sessionID)
	if !exists {
		client.send(fiber.Map{"error": "Session not found"})
		return
	}

	// Get current character
	currentChar := GetCurrentCharacter(state)
	if currentChar == nil {
		client.send(fiber.Map{"error": "No current character"})
		return
	}

	// Create action based on message
	action := createActionFromWebSocket(actionStr, choices, currentChar, state)
	if action.Kind == "" {
		client.send(fiber.Map{"error": "Unknown action"})
		return
	}
	if err := validatePlayerAction(state, action); err != nil {
		client.send(fiber.Map{"error": "Invalid action: " + err.Error()})
		return
	}

	// Apply the action
	seed := time.Now().UnixNano()
	resolution := ApplyAction(state, action, seed)

	// Update state
	newState := resolution.State
	stateManager.SetState(sessionID, newState)

	// Persist to database
	if err := gameService.PersistResolution(sessionID, resolution, state.Round); err != nil {
		log.Printf("Failed to persist resolution: %v", err)
	}

	log.Printf("Applied action %s for session %s: %s", actionStr, sessionID, strings.Join(resolution.Logs, "; "))

	finalResolution := gameService.ProcessAITurns(sessionID, resolution)

	// Send response back via WebSocket
	client.send(fiber.Map{
		"success": true,
		"logs":    finalResolution.Logs,
		"state":   finalResolution.State,
	})

	// Broadcast update to all clients
	broadcastGameUpdate(sessionID, finalResolution.State)
}

// createActionFromWebSocket creates an action from a WebSocket message
func createActionFromWebSocket(actionStr string, choices actionChoices, currentChar *Character, state State) Action {
	return createActionWithChoices(actionStr, choices, currentChar, state)
}

// broadcastGameUpdate broadcasts game state update to WebSocket clients
func broadcastGameUpdate(sessionID string, state State) {
	clientsMutex.RLock()
	sessionClients := make([]*wsClient, 0, len(clients[sessionID]))
	for client := range clients[sessionID] {
		sessionClients = append(sessionClients, client)
	}
	clientsMutex.RUnlock()

	for _, client := range sessionClients {
		err := client.send(fiber.Map{
			"type":  "game_update",
			"state": state,
		})
		if err != nil {
			log.Printf("WebSocket broadcast error: %v", err)
		}
	}
}
