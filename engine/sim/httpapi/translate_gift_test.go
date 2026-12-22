package httpapi

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1418: a gift to a player reaches them as one private line, and not as the
// pay_resolved frame, which the client words as coins for an item.
func TestTranslateEvent_GiftToPlayer(t *testing.T) {
	frame, ok := TranslateEvent(&sim.GiftReceivedNarrated{ActorID: "pc", Text: "Lewis Walker gave you 1 loaf of bread."})
	if !ok || frame.Type != "room_event" {
		t.Fatalf("GiftReceivedNarrated -> %+v %v, want a room_event", frame, ok)
	}
	d := frame.Data.(roomEventWireDTO)
	if d.Kind != "gift" || !d.Private || d.ActorID != "pc" || d.ActorName != "" || d.Text != "Lewis Walker gave you 1 loaf of bread." {
		t.Errorf("the frame = %+v", d)
	}
	if _, ok := TranslateEvent(&sim.GiftReceivedNarrated{ActorID: "pc"}); ok {
		t.Error("an empty line was sent")
	}

	gift := sim.PayWithItemResolved{BuyerID: "lewis", SellerID: "pc", TerminalState: sim.PayTerminalStateAccepted, IsGift: true}
	if frame, ok := TranslateEvent(&gift); !ok || frame.Type != "pay_resolved" {
		t.Errorf("a gift between villagers -> %+v %v, want its frame as before", frame, ok)
	}
	gift.GivenAtOnce = true
	if frame, ok := TranslateEvent(&gift); ok {
		t.Errorf("a gift to a player sent %+v", frame)
	}
}
