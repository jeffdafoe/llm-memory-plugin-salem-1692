package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// lodging_item_steer_test.go — LLM-1044. A buyer offers pay_with_item for
// item "room" (no such kind). Offered to a keeper who lets rooms, the reject
// names the real call: item nights_stay, the nightly rate, qty = nights.
// Offered to anyone else, it stays the plain unknown-item error. Either way no
// ledger entry is minted and no kind is added. Reuses buildPayWithItemWorld /
// seedLodgingFixture / readPayLedger from the sibling _test files.

// lodgingSteerWorld seats a homeless guest (alice), an innkeeper (bob) with a
// private bedroom, and a cooper (carl) who lets no rooms, all in one huddle.
// The weekly rate is 28, so the nightly rate is 4.
func lodgingSteerWorld(t *testing.T, weeklyRate int) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCStateful, huddleID: "h1", coins: 50},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
		{id: "carl", displayName: "Carl", kind: sim.KindNPCShared, huddleID: "h1"},
	})
	seedLodgingFixture(t, w, "bob", []*sim.Room{
		{ID: 2, StructureID: "inn", Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
	})
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.LodgingDefaultWeeklyRate = weeklyRate
		return nil, nil
	}}); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	return w, stop
}

func roomOfferTo(w *sim.World, seller, item string) error {
	return roomOfferForNights(w, seller, item, 1)
}

func roomOfferForNights(w *sim.World, seller, item string, nights int) error {
	_, err := w.Send(sim.PayWithItem("alice", seller, item, nights, 4, false, nil, nil, 0, 0, "", time.Now().UTC()))
	return err
}

// assertNoOfferNoKind: a refused offer mints no ledger entry and leaves the
// live catalog's keys as they were before the call.
func assertNoOfferNoKind(t *testing.T, w *sim.World, catalogBefore string) {
	t.Helper()
	if ledger := readPayLedger(t, w); len(ledger) != 0 {
		t.Errorf("ledger has %d entries, want 0 (a rejected offer mints nothing)", len(ledger))
	}
	assertCatalogUnchanged(t, w, catalogBefore)
}

// TestPayWithItem_RoomToLodgingKeeper_SteersToNightsStay — the live case: the
// buyer names "room" to the innkeeper. The reject names nights_stay, the
// nightly rate, and one complete retry with the buyer's qty and the total.
func TestPayWithItem_RoomToLodgingKeeper_SteersToNightsStay(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 28)
	defer stop()
	before := liveCatalogKeys(t, w)

	err := roomOfferTo(w, "Bob", "room")
	if err == nil {
		t.Fatal("an offer for item \"room\" should be refused")
	}
	msg := err.Error()
	for _, want := range []string{
		`there is no item "room"`,
		"booked as nights_stay",
		"Bob lets rooms at 4 coins a night",
		`For 1 night, call pay_with_item with seller "Bob", item "nights_stay", qty 1, consume_now false, and amount 4.`,
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("steer missing %q:\n  %s", want, msg)
		}
	}
	assertNoOfferNoKind(t, w, before)
}

// TestPayWithItem_RoomSteer_KeepsRequestedNights — a three-night "room" offer
// gets a retry for three nights at three nights' price, not one.
func TestPayWithItem_RoomSteer_KeepsRequestedNights(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 28)
	defer stop()

	err := roomOfferForNights(w, "Bob", "room", 3)
	if err == nil {
		t.Fatal("want a refusal")
	}
	want := `For 3 nights, call pay_with_item with seller "Bob", item "nights_stay", qty 3, consume_now false, and amount 12.`
	if !strings.Contains(err.Error(), want) {
		t.Errorf("steer missing %q:\n  %s", want, err)
	}
}

// TestPayWithItem_RoomSteer_RateFollowsSetting — a second positive rate (35 a
// week, 5 a night) shows the steer reads the setting: both the quoted rate and
// the total for two nights move with it.
func TestPayWithItem_RoomSteer_RateFollowsSetting(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 35)
	defer stop()

	err := roomOfferForNights(w, "Bob", "room", 2)
	if err == nil {
		t.Fatal("want a refusal")
	}
	for _, want := range []string{
		"Bob lets rooms at 5 coins a night",
		`For 2 nights, call pay_with_item with seller "Bob", item "nights_stay", qty 2, consume_now false, and amount 10.`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("steer missing %q:\n  %s", want, err)
		}
	}
}

// TestPayWithItem_RealGoodNamedLikeLodging_NoSteer — a lodging word that IS a
// catalog good (a "bed" the keeper stocks) takes the ordinary offer path: the
// steer runs only after the catalog lookup misses.
func TestPayWithItem_RealGoodNamedLikeLodging_NoSteer(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 28)
	defer stop()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds["bed"] = &sim.ItemKindDef{Name: "bed", DisplayLabel: "Bed", Capabilities: []string{"portable"}}
		world.Actors["bob"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"bed": 1})
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed bed: %v", err)
	}
	res, err := w.Send(sim.PayWithItem("alice", "Bob", "bed", 1, 6, false, nil, nil, 0, 0, "", time.Now().UTC()))
	if err != nil {
		t.Fatalf("an offer for a stocked bed should mint, got %v", err)
	}
	if _, ok := res.(sim.PayWithItemResult); !ok {
		t.Fatalf("result = %T, want sim.PayWithItemResult", res)
	}
}

// TestPayWithItem_RoomSteer_NamesNightsStayNotAnotherLodgingKind — an
// operator-defined lodging kind that sorts first must not displace
// nights_stay, the item the rest cue names; and with nights_stay stripped of
// its lodging capability the steer stands down to the plain error.
func TestPayWithItem_RoomSteer_NamesNightsStayNotAnotherLodgingKind(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 28)
	defer stop()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds["attic_cot"] = &sim.ItemKindDef{
			Name: "attic_cot", DisplayLabel: "an attic cot",
			Capabilities: []string{"service", "lodging"},
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed attic_cot: %v", err)
	}
	err := roomOfferTo(w, "Bob", "room")
	if err == nil || !strings.Contains(err.Error(), `item "nights_stay"`) || strings.Contains(err.Error(), "attic_cot") {
		t.Fatalf("want the nights_stay steer, got %v", err)
	}

	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds["nights_stay"] = &sim.ItemKindDef{Name: "nights_stay", DisplayLabel: "a night's stay"}
		return nil, nil
	}}); err != nil {
		t.Fatalf("strip lodging: %v", err)
	}
	err = roomOfferTo(w, "Bob", "room")
	if err == nil || !strings.Contains(err.Error(), `unknown item kind "room"`) {
		t.Fatalf("nights_stay without lodging: want the plain unknown-item error, got %v", err)
	}
}

// TestPayWithItem_LodgingWords_Steer — the closed list catches the phrasings
// a buyer reaches for, with articles, case and underscores.
func TestPayWithItem_LodgingWords_Steer(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 28)
	defer stop()
	for _, item := range []string{"a room", "Bed", "a night's lodging", "room for the night", "night_stay", "lodging"} {
		err := roomOfferTo(w, "Bob", item)
		if err == nil || !strings.Contains(err.Error(), "booked as nights_stay") {
			t.Errorf("item %q: want the nights_stay steer, got %v", item, err)
		}
	}
}

// TestPayWithItem_RoomToNonLodgingSeller_PlainUnknown — a "room" asked of a
// seller who lets no rooms is just an unknown good: the plain error, no steer.
func TestPayWithItem_RoomToNonLodgingSeller_PlainUnknown(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 28)
	defer stop()
	before := liveCatalogKeys(t, w)

	err := roomOfferTo(w, "Carl", "room")
	if err == nil || !strings.Contains(err.Error(), `unknown item kind "room"`) {
		t.Fatalf("want the plain unknown-item error, got %v", err)
	}
	if strings.Contains(err.Error(), "nights_stay") {
		t.Errorf("a non-lodging seller must not get the room steer: %v", err)
	}
	assertNoOfferNoKind(t, w, before)
}

// TestPayWithItem_NonLodgingWordToKeeper_PlainUnknown — the list is closed:
// an unknown good that only contains a room word ("breakfast in bed") gets
// the plain error even from the innkeeper.
func TestPayWithItem_NonLodgingWordToKeeper_PlainUnknown(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 28)
	defer stop()

	err := roomOfferTo(w, "Bob", "breakfast in bed")
	if err == nil || !strings.Contains(err.Error(), `unknown item kind "breakfast in bed"`) {
		t.Fatalf("want the plain unknown-item error, got %v", err)
	}
	if strings.Contains(err.Error(), "nights_stay") {
		t.Errorf("a non-lodging name must not get the room steer: %v", err)
	}
}

// TestPayWithItem_RoomSteer_NoRate_LeavesPriceOpen — with the lodging rate
// switched off (0) there is no village price: the retry carries the buyer's own
// amount, or, with no amount offered, asks for one.
func TestPayWithItem_RoomSteer_NoRate_LeavesPriceOpen(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 0)
	defer stop()

	err := roomOfferTo(w, "Bob", "room")
	if err == nil {
		t.Fatal("want a refusal")
	}
	msg := err.Error()
	// roomOfferTo offers 4 coins, so the retry carries the buyer's own amount.
	if !strings.Contains(msg, `item "nights_stay", qty 1, consume_now false, and amount 4.`) {
		t.Errorf("no-rate steer wrong: %s", msg)
	}
	if strings.Contains(msg, "lets rooms at") {
		t.Errorf("no-rate steer must not quote a rate: %s", msg)
	}

	_, err = w.Send(sim.PayWithItem("alice", "Bob", "room", 2, 0, false, nil, nil, 0, 0, "", time.Now().UTC()))
	if err == nil || !strings.Contains(err.Error(), `qty 2, consume_now false, and amount set to the coins you offer for the stay.`) {
		t.Errorf("no-rate, no-amount steer should ask for a coin amount, got %v", err)
	}
}

// TestPayWithItem_SteeredCall_MintsAndKeeperAccepts — the call the steer gives
// is a working route: a no-quote pay_with_item for nights_stay mints a pending
// offer and the keeper can accept it, which grants the room (LLM-1044 checks
// the route it points to).
func TestPayWithItem_SteeredCall_MintsAndKeeperAccepts(t *testing.T) {
	w, stop := lodgingSteerWorld(t, 28)
	defer stop()
	at := time.Now().UTC()

	res, err := w.Send(sim.PayWithItem("alice", "Bob", "nights_stay", 1, 4, false, nil, nil, 0, 0, "", at))
	if err != nil {
		t.Fatalf("PayWithItem(nights_stay): %v", err)
	}
	ledgerID := res.(sim.PayWithItemResult).LedgerID
	if _, err := w.Send(sim.AcceptPay("bob", ledgerID, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if rooms := len(w.Published().Actors["alice"].RoomAccess); rooms != 1 {
		t.Errorf("alice holds %d rooms after accept, want 1", rooms)
	}
}
