package sim

import (
	"errors"
	"fmt"
	"log"
	"time"
)

// gift_to_player.go — LLM-1418. A villager's gift of goods to a player.
//
// A villager answers a gift with accept_gift or decline_gift. A player has no such
// answer, so the goods are handed over at once (Jeff, 2026-12-22), as a player's own
// gift of coins is. GiveItems still mints the ledger entry and acceptPendingOffer
// still settles it, inside the one command: the checks, the relationship facts, the
// action log and the story missions are those of any other accepted gift.
//
// Only the telling differs, and PayLedgerEntry.GivenAtOnce marks it. The giver reads
// the hand-over in the result of the give call, so no warrant and no later line tell
// it again. The player reads one private line (GiftReceivedNarrated), and the
// pay_offer / pay_resolved frames, which the client words as coins for an item, stay
// home.

// GiftHandedOver is what GiveItems returns for a gift to a player: it is done, and
// there is no answer to wait for. A gift to a villager returns a PayWithItemResult.
type GiftHandedOver struct {
	LedgerID LedgerID
	To       string // the player's name
	Goods    string // "2 loaves of bread and 1 nail"
}

// GiftReceivedNarrated tells a player that a villager gave them goods.
// TranslateEvent sends it as a private line in the talk panel.
type GiftReceivedNarrated struct {
	EventBase
	ActorID ActorID // the player
	Text    string
	At      time.Time
}

func (GiftReceivedNarrated) isSimEvent() {}

// playerCannotTakeGift returns the refusal for a player who is in the conversation but
// not there to take anything, or nil. Both states are real: going to bed does not take
// a player out of a conversation (executePCSleep), and nor does closing the client
// (markPCAbsentInHuddle). The second would come back to goods in the pack and no word
// of who gave them, because a private line is not kept for later.
func playerCannotTakeGift(w *World, player *Actor, at time.Time) error {
	if actorAsleepAt(player, at) {
		return fmt.Errorf("%s is asleep and cannot take a gift — keep it until they wake.", player.DisplayName)
	}
	if PCPresenceStale(player.LastPCSeenAt, at, PCPresenceStaleAfter(w)) {
		return fmt.Errorf("%s has stepped away and cannot take a gift — keep it until they are back.", player.DisplayName)
	}
	return nil
}

// handGiftToPlayer settles a gift that GiveItems has just minted, and tells the player.
// MUST be called from inside a Command.Fn.
func handGiftToPlayer(w *World, giver, player *Actor, entry *PayLedgerEntry, at time.Time) (any, error) {
	entry.GivenAtOnce = true
	state, err := acceptPendingOffer(w, player, entry, at, false)
	if err != nil || state != PayLedgerStateAccepted {
		// GiveItems made the same checks a moment ago, so only a pack too full to count
		// gets here. Nothing has moved, and an entry left pending would wait for an
		// answer that a player cannot give.
		log.Printf("sim.handGiftToPlayer: gift %d from %q to %q ended %q: %v", entry.ID, giver.ID, player.ID, state, err)
		delete(w.PayLedger, entry.ID)
		return nil, errors.New("the gift could not be handed over — nothing changed hands.")
	}
	lines := make([]QuoteLine, len(entry.PayItems))
	for i, it := range entry.PayItems {
		lines[i] = QuoteLine{ItemKind: it.Kind, Qty: it.Qty}
	}
	goods := countedGoodsPhrase(w, lines)
	text := fmt.Sprintf("%s gave you %s.", giver.DisplayName, goods)
	if entry.Message != "" {
		text += fmt.Sprintf(" \"%s\"", entry.Message)
	}
	w.emit(&GiftReceivedNarrated{ActorID: player.ID, Text: text, At: at})
	return GiftHandedOver{LedgerID: entry.ID, To: player.DisplayName, Goods: goods}, nil
}
