package main

import (
	"github.com/google/uuid"
)

// ID represents a UUID
type ID string

// NewID generates a new UUID
func NewID() ID {
	return ID(uuid.New().String())
}

// Stat represents character stats
type Stat struct {
	HP      int `json:"hp"`
	MaxHP   int `json:"maxHp"`
	Attack  int `json:"attack"`
	Defense int `json:"defense"`
	Speed   int `json:"speed"`
}

// Position represents a 2D position
type Position struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Weapon represents a weapon
type Weapon struct {
	ID       ID     `json:"id"`
	Name     string `json:"name"`
	Damage   int    `json:"damage"`
	Accuracy int    `json:"accuracy"`
}

// Ability represents an ability
type Ability struct {
	ID       ID     `json:"id"`
	Name     string `json:"name"`
	Cooldown int    `json:"cooldown"`
	Effect   string `json:"effect"` // "damage", "heal", "buff", "debuff"
	Power    int    `json:"power"`
}

// Item represents an item
type Item struct {
	ID     ID     `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"` // "consumable", "equipment"
	Effect string `json:"effect"`
}

// Character represents a game character
type Character struct {
	ID               ID             `json:"id"`
	Name             string         `json:"name"`
	Stats            Stat           `json:"stats"`
	Position         Position       `json:"position"`
	Weapons          []Weapon       `json:"weapons"`
	Abilities        []Ability      `json:"abilities"`
	Items            []Item         `json:"items"`
	AbilityCooldowns map[string]int `json:"abilityCooldowns"`
	IsPlayer         bool           `json:"isPlayer"`
	DefendBonus      int            `json:"defendBonus,omitempty"` // Part of Stats.Defense that ends at the character's next turn
}

// Action represents a game action
type Action struct {
	Kind     string `json:"kind"`
	Attacker ID     `json:"attacker,omitempty"`
	Target   ID     `json:"target,omitempty"`
	Weapon   ID     `json:"weapon,omitempty"`
	Actor    ID     `json:"actor,omitempty"`
	Ability  ID     `json:"ability,omitempty"`
	Item     ID     `json:"item,omitempty"`
}

// Event represents a game event
type Event struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Target  ID     `json:"target,omitempty"`
	Amount  int    `json:"amount,omitempty"`
	Source  ID     `json:"source,omitempty"`
	Actor   ID     `json:"actor,omitempty"`
	Ability ID     `json:"ability,omitempty"`
	Item    ID     `json:"item,omitempty"`
}

// State represents the game state
type State struct {
	Round        int                `json:"round"`
	Characters   []Character        `json:"characters"`
	CharacterMap map[ID]*Character  `json:"-"` // O(1) character lookup, not serialized
	TurnOrder    []ID               `json:"turnOrder"`
	CurrentTurn  int                `json:"currentTurn"`
	IsComplete   bool               `json:"isComplete"`
	Winner       *string            `json:"winner,omitempty"` // "player", "enemy", "draw"
}

// Resolution represents the result of applying an action
type Resolution struct {
	Events []Event  `json:"events"`
	State  State    `json:"state"`
	Logs   []string `json:"logs"`
}

// RollCheck represents a roll check request
type RollCheck struct {
	Actor ID     `json:"actor"`
	Type  string `json:"type"` // "attack", "defense", "skill", "save"
	DC    int    `json:"dc"`
}

// RollResult represents the result of a roll check
type RollResult struct {
	Roll     int  `json:"roll"`
	Modifier int  `json:"modifier"`
	Total    int  `json:"total"`
	Success  bool `json:"success"`
}

// Scenario represents a game scenario loaded from YAML
type Scenario struct {
	Name        string              `yaml:"name"`
	Description string              `yaml:"description"`
	Context     string              `yaml:"context"`
	Players     []ScenarioCharacter `yaml:"players"`
	Enemies     []ScenarioCharacter `yaml:"enemies"`
}

// ScenarioCharacter represents a character in a scenario
type ScenarioCharacter struct {
	Name      string            `yaml:"name"`
	Position  ScenarioPosition  `yaml:"position"`
	Stats     ScenarioStats     `yaml:"stats"`
	Weapons   []ScenarioWeapon  `yaml:"weapons"`
	Abilities []ScenarioAbility `yaml:"abilities"`
	Items     []ScenarioItem    `yaml:"items"`
}

// ScenarioPosition represents a position in the scenario
type ScenarioPosition struct {
	X int `yaml:"x"`
	Y int `yaml:"y"`
}

// ScenarioStats represents character stats in a scenario
type ScenarioStats struct {
	HP      int `yaml:"hp"`
	MaxHP   int `yaml:"maxHp"`
	Attack  int `yaml:"attack"`
	Defense int `yaml:"defense"`
	Speed   int `yaml:"speed"`
}

// ScenarioWeapon represents a weapon in a scenario
type ScenarioWeapon struct {
	Name     string `yaml:"name"`
	Damage   int    `yaml:"damage"`
	Accuracy int    `yaml:"accuracy"`
}

// ScenarioAbility represents an ability in a scenario
type ScenarioAbility struct {
	Name     string `yaml:"name"`
	Cooldown int    `yaml:"cooldown"`
	Effect   string `yaml:"effect"`
	Power    int    `yaml:"power"`
}

// ScenarioItem represents an item in a scenario
type ScenarioItem struct {
	Name   string `yaml:"name"`
	Type   string `yaml:"type"`
	Effect string `yaml:"effect"`
}

// ============ Character Creation Types ============

// Race represents a character race (e.g., Human, Elf, Dwarf)
type Race struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	StatBonuses map[string]int    `json:"statBonuses"` // e.g., {"hp": 2, "attack": 1}
	Abilities   []AbilityTemplate `json:"abilities"`   // Racial abilities
}

// Class represents a character class (e.g., Fighter, Wizard, Rogue)
type Class struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	StatBonuses map[string]int    `json:"statBonuses"`
	BaseStats   Stat              `json:"baseStats"`
	Weapons     []WeaponTemplate  `json:"weapons"`  // Starting weapons
	Abilities   []AbilityTemplate `json:"abilities"` // Class abilities
	Items       []ItemTemplate    `json:"items"`    // Starting items
}

// WeaponTemplate represents a weapon template for character creation
type WeaponTemplate struct {
	Name     string `json:"name"`
	Damage   int    `json:"damage"`
	Accuracy int    `json:"accuracy"`
}

// AbilityTemplate represents an ability template for character creation
type AbilityTemplate struct {
	Name     string `json:"name"`
	Cooldown int    `json:"cooldown"`
	Effect   string `json:"effect"`
	Power    int    `json:"power"`
}

// ItemTemplate represents an item template for character creation
type ItemTemplate struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Effect string `json:"effect"`
}

// CharacterCreationRequest represents a request to create a character
type CharacterCreationRequest struct {
	Name      string         `json:"name"`
	RaceID    string         `json:"raceId"`
	ClassID   string         `json:"classId"`
	Backstory string         `json:"backstory,omitempty"`
	Stats     *Stat          `json:"stats,omitempty"` // Optional custom stats
	Position  *Position      `json:"position,omitempty"`
}

// CharacterCreationResponse represents the created character
type CharacterCreationResponse struct {
	Character Character `json:"character"`
	Message   string    `json:"message"`
}

// DMChatMessage represents a message in the DM chat
type DMChatMessage struct {
	Role      string `json:"role"`    // "user", "assistant", "system"
	Content   string `json:"content"`
	Timestamp string `json:"timestamp,omitempty"`
}

// DMChatRequest represents a request to chat with the DM
type DMChatRequest struct {
	Messages []DMChatMessage `json:"messages"`
	Context  string          `json:"context,omitempty"` // Additional context (e.g., character creation stage)
}

// DMChatResponse represents the DM's response
type DMChatResponse struct {
	Message     string            `json:"message"`
	Suggestions []string          `json:"suggestions,omitempty"` // Suggested options or next steps
	Data        map[string]interface{} `json:"data,omitempty"` // Additional structured data
}

// CharacterCreationStep represents the current step in character creation
type CharacterCreationStep struct {
	Step        string   `json:"step"` // "race", "class", "stats", "equipment", "backstory", "complete"
	Completed   []string `json:"completed"`
	CurrentData map[string]interface{} `json:"currentData"`
}
