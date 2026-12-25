#!/bin/bash
# End-to-end check of abilities and cooldowns against a running server.
# Usage: bash comprehensive_ability_test.sh   (BASE_URL defaults to http://localhost:3000)
BASE_URL="${BASE_URL:-http://localhost:3000}"

fail() {
  echo "   ❌ $1"
  [ -n "$2" ] && echo "   Response: $2"
  exit 1
}

# id_of <json> <name>: id of the character or ability with that name
id_of() {
  echo "$1" | grep -o "\"id\":\"[^\"]*\",\"name\":\"$2\"" | head -1 | cut -d'"' -f4
}

# use_ability <ability id> [target id]
use_ability() {
  curl -s -X POST "$BASE_URL/tools/apply_action" \
    -H "Content-Type: application/json" \
    -d "{\"sessionId\":\"$SESSION_ID\",\"action\":{\"kind\":\"Ability\",\"actor\":\"$PLAYER_ID\",\"target\":\"$2\",\"ability\":\"$1\"}}"
}

echo "=== COMPREHENSIVE ABILITY SYSTEM TEST ==="
echo ""

# The server plays any opening enemy turns, so the session starts on the player's turn
echo "1. Creating new game session..."
STATE=$(curl -s -X POST "$BASE_URL/sessions" \
  -H "Content-Type: application/json" \
  -d '{"scenarioName":"goblin-ambush"}') || fail "No server at $BASE_URL"
SESSION_ID=$(echo "$STATE" | grep -o '"sessionId":"[^"]*"' | cut -d'"' -f4)
PLAYER_ID=$(id_of "$STATE" "Fighter")
ENEMY_ID=$(id_of "$STATE" "Goblin Warrior")
HEAL_ID=$(id_of "$STATE" "Second Wind")
DAMAGE_ID=$(id_of "$STATE" "Power Attack")
if [ -z "$SESSION_ID" ] || [ -z "$PLAYER_ID" ] || [ -z "$ENEMY_ID" ] || [ -z "$HEAL_ID" ] || [ -z "$DAMAGE_ID" ]; then
  fail "Could not create a goblin-ambush session" "$STATE"
fi
echo "   ✅ Session ID: $SESSION_ID"
echo ""

echo "2. Using Second Wind (first use should work)..."
RESULT=$(use_ability "$HEAL_ID")
echo "$RESULT" | grep -q "Fighter uses Second Wind" || fail "Ability was not used" "$RESULT"
echo "   ✅ Ability used"
echo ""

echo "3. Using Second Wind again (should be on cooldown)..."
RESULT=$(use_ability "$HEAL_ID")
echo "$RESULT" | grep -q "Fighter uses Second Wind" && fail "Ability was used while on cooldown" "$RESULT"
echo "$RESULT" | grep -q "on cooldown" || fail "Expected a cooldown message" "$RESULT"
echo "   ✅ Cooldown prevented use"
echo ""

echo "4. Using Power Attack on the Goblin Warrior..."
RESULT=$(use_ability "$DAMAGE_ID" "$ENEMY_ID")
echo "$RESULT" | grep -q "Fighter uses Power Attack on Goblin Warrior" || fail "Damage ability was not used" "$RESULT"
echo "   ✅ Damage ability used"
echo ""

echo "=== ALL TESTS PASSED! ==="
