package main

import "strings"

func createActionFromClientAction(actionStr string, currentChar *Character, state State) Action {
	if currentChar == nil {
		return Action{}
	}

	switch actionStr {
	case "attack":
		targetID := firstAliveTargetID(state, !currentChar.IsPlayer)
		if targetID == "" {
			return Action{}
		}

		return Action{
			Kind:     "Attack",
			Attacker: currentChar.ID,
			Target:   targetID,
			Weapon:   firstWeaponID(currentChar),
		}

	case "defend":
		return Action{
			Kind:  "Defend",
			Actor: currentChar.ID,
		}

	case "ability":
		for _, ability := range currentChar.Abilities {
			if currentChar.AbilityCooldowns != nil && currentChar.AbilityCooldowns[string(ability.ID)] > 0 {
				continue
			}

			action := Action{
				Kind:    "Ability",
				Actor:   currentChar.ID,
				Ability: ability.ID,
			}
			if ability.Effect == "damage" || ability.Effect == "debuff" {
				action.Target = firstAliveTargetID(state, !currentChar.IsPlayer)
				if action.Target == "" {
					return Action{}
				}
			}
			return action
		}
		return Action{}

	case "item":
		if len(currentChar.Items) == 0 {
			return Action{}
		}
		// Potions are the only items with an effect (see handleUseItem)
		item := currentChar.Items[0]
		for _, candidate := range currentChar.Items {
			if strings.Contains(candidate.Name, "Potion") {
				item = candidate
				break
			}
		}
		return Action{
			Kind:  "UseItem",
			Actor: currentChar.ID,
			Item:  item.ID,
		}

	case "flee":
		return Action{
			Kind:  "Flee",
			Actor: currentChar.ID,
		}
	}

	return Action{}
}

func firstAliveTargetID(state State, isPlayer bool) ID {
	for _, char := range state.Characters {
		if char.IsPlayer == isPlayer && char.Stats.HP > 0 {
			return char.ID
		}
	}
	return ""
}

func firstWeaponID(character *Character) ID {
	if len(character.Weapons) == 0 {
		return ""
	}
	return character.Weapons[0].ID
}

// actionChoices holds the IDs a client may send along with an action
type actionChoices struct {
	Target, Weapon, Ability, Item ID
}

// createActionWithChoices builds a client action and puts the client's explicit
// choices in place of the automatic ones. validatePlayerAction checks them.
func createActionWithChoices(actionStr string, choices actionChoices, currentChar *Character, state State) Action {
	if currentChar == nil {
		return Action{}
	}

	actor := *currentChar
	if choices.Ability != "" {
		// Build the action for the requested ability only, as its effect
		// decides whether there is a target
		actor.Abilities = nil
		if ability := findCharacterAbility(currentChar, choices.Ability); ability != nil {
			actor.Abilities = []Ability{*ability}
		}
	}
	action := createActionFromClientAction(actionStr, &actor, state)

	if choices.Target != "" && (action.Kind == "Attack" || action.Kind == "Ability") {
		action.Target = choices.Target
	}
	if choices.Weapon != "" && action.Kind == "Attack" {
		action.Weapon = choices.Weapon
	}
	if choices.Item != "" && action.Kind == "UseItem" {
		action.Item = choices.Item
	}
	return action
}
