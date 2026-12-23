package sim

import (
	"errors"
	"fmt"
)

// player_words.go — LLM-1445. PayWithItem serves a villager's tool and the player's
// pc/pay alike, and its refusals are written for the tool: they name arguments
// ("add pay_items") and tools ("withdraw_pay it") that a player has never seen.
// A refusal that a player can meet carries a second wording for them. The rule and
// the place it is checked stay one; only the reader differs.

// wordedRefusal is a refusal with a wording for a player beside its own. Embedding
// the error interface gives it that error's text, so every other reader is untouched.
type wordedRefusal struct {
	error
	player string
}

// Unwrap lets errors.Is and errors.As see the refusal inside.
func (r wordedRefusal) Unwrap() error { return r.error }

// forPlayer adds the wording that a player reads to a refusal.
func forPlayer(refusal error, player string) error {
	return wordedRefusal{error: refusal, player: player}
}

// PlayerWords is what a player reads for a refusal: its wording for players when it
// has one, else its own text.
func PlayerWords(err error) string {
	var worded wordedRefusal
	if errors.As(err, &worded) {
		return worded.player
	}
	return err.Error()
}

// cannotTradeWords is the player's wording for goods in the pack that are spoken for:
// held is how many of the kind there are, and spare how many can be traded.
func cannotTradeWords(kinds map[ItemKind]*ItemKindDef, kind ItemKind, held, spare int, claim SpokenForClaim) string {
	if spare > 0 {
		return fmt.Sprintf("you can trade only %d of the %s you carry — %s.", spare, countGood(kinds, kind, held), spokenForClause(claim))
	}
	why := "you keep it to work with"
	switch claim.Reason {
	case SpokenForOrder:
		why = "held for a buyer's order"
	case SpokenForGarment:
		why = "your own clothes"
	case SpokenForUpkeep:
		why = "kept for your farm's upkeep"
	}
	if claim.Owed > 0 && claim.Reason != SpokenForOrder {
		why = "held for buyers' orders, and the rest " + why
	}
	return fmt.Sprintf("you can't trade the %s you carry (%s).", goodNoun(kinds, kind, held), why)
}
