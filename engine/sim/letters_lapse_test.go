package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// letters_lapse_test.go — LLM-1642: a player whose order or booking lapsed gets a letter
// with the sentence that a villager gets as a notice.

func TestLetters_AnOrderLapsed(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
	defer stop()
	at := time.Now().UTC()
	commissionOffer(t, w, 1, "nail", 1, 6, at)
	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatal(err)
	}
	mustSend(t, w, func(world *sim.World) {
		world.Actors["alice"].Kind, world.Actors["alice"].LoginUsername = sim.KindPC, "alice"
	})
	for range 2 { // the second sweep finds nothing
		if _, err := w.Send(sim.EvaluateOrderSweep(commissionExpiry(at))); err != nil {
			t.Fatal(err)
		}
	}
	players := w.Published().Attention.Players
	if len(players) != 1 || len(players["alice"].Letters) != 1 {
		t.Fatalf("letters of %d people, want one letter of alice", len(players))
	}
	l := players["alice"].Letters[0]
	if l.Kind != sim.LetterOrderLapsed || l.Title != "Your order has lapsed" || l.Body != sim.OrderLapsedBuyerNarration("Smith", "1 nail", 6, 6, false, false) {
		t.Errorf("letter %+v", l)
	}
	if n := lapsedBeats(t, w, "alice"); len(n) != 0 {
		t.Errorf("a player has a notice too: %q", n)
	}
}

func TestLetters_ABookingLapsed(t *testing.T) {
	for _, forfeit := range []bool{false, true} {
		w, _ := bookingWorld(t, 5, 30)
		w.Actors["ezekiel"].Kind, w.Actors["ezekiel"].LoginUsername = sim.KindPC, "ez"
		deposit, want := 0, sim.BookingLapsedGuestNarration("Hannah's Inn", "Hannah Boggs", 1, 4, 4, false, false)
		if forfeit {
			deposit, want = 2, sim.BookingLapsedGuestNarration("Hannah's Inn", "Hannah Boggs", 1, 2, 0, true, true)
		}
		lapseBooking(w, 1, 4, deposit, time.Now().UTC())
		p := w.BuildCheckpointSnapshot().Attention
		if len(p) != 1 || len(p["ezekiel"].Letters) != 1 {
			t.Fatalf("letters %+v, want one of the guest", p)
		}
		if l := p["ezekiel"].Letters[0]; l.Kind != sim.LetterBookingLapsed || l.Title != "Your room booking has lapsed" || l.Body != want {
			t.Errorf("letter %+v, want %q", l, want)
		}
	}
}
