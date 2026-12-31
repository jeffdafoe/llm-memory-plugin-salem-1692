package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_quotes_test.go — ZBBS-HOME-426 take-able quote list for the Pay modal.

// quotesWorld stands up a running world with the full eligibility matrix:
// a login-bound PC and seller John co-huddled in "h1" anchored to scene
// "sc1", plus one quote per eligibility rule so a single response asserts
// every include/exclude branch. Seeded through Send so the republish lands
// it all in Published() (the handler is a pure snapshot read).
func quotesWorld(t *testing.T) *sim.World {
	t.Helper()
	w := seededWorld(t)
	now := time.Now().UTC()
	live := now.Add(5 * time.Minute)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
			"stew": {Name: "stew", DisplayLabel: "Stew", Category: "food"},
			// nights_stay is a lodging service (no inventory backing) so the
			// LLM-409 coverage reconcile skips it — quote 2 stays Active regardless
			// of stock. No DisplayLabel: the handler's raw-kind fallback is asserted
			// below.
			"nights_stay": {Name: "nights_stay", Capabilities: []string{"service", "lodging"}},
		}
		world.Actors["pc-tester"] = &sim.Actor{
			ID: "pc-tester", DisplayName: "Tester", Kind: sim.KindPC,
			State: sim.StateIdle, LoginUsername: "tester",
			Pos: sim.TilePos{X: 3, Y: 4}, CurrentHuddleID: "h1",
		}
		world.Actors["npc-john"] = &sim.Actor{
			ID: "npc-john", DisplayName: "John Ellis", Kind: sim.KindNPCStateful,
			State: sim.StateIdle, Pos: sim.TilePos{X: 3, Y: 4},
			CurrentHuddleID: "h1",
			// Backs john's stew quotes so the LLM-409 coverage reconcile leaves
			// them Active — this test exercises handler eligibility, not coverage.
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 5}),
		}
		// Mary is in the scene's structure but NOT in the PC's huddle — her
		// quote must be filtered (fast-path predicate 3 would reject a take).
		world.Actors["npc-mary"] = &sim.Actor{
			ID: "npc-mary", DisplayName: "Mary", Kind: sim.KindNPCShared,
			State: sim.StateIdle, Pos: sim.TilePos{X: 3, Y: 4},
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"stew": 1}), // backs quote 8 (LLM-409 reconcile)
		}
		// Two co-huddled "Bob"s: pc/pay's seller-by-display-name resolution
		// rejects the ambiguous match (case-insensitively), so Bob's quote
		// must be filtered too.
		world.Actors["npc-bob1"] = &sim.Actor{
			ID: "npc-bob1", DisplayName: "Bob", Kind: sim.KindNPCShared,
			State: sim.StateIdle, Pos: sim.TilePos{X: 3, Y: 4},
			CurrentHuddleID: "h1",
			Goods:           sim.GoodsOf(map[sim.ItemKind]int{"stew": 1}), // backs quote 9 (LLM-409 reconcile)
		}
		world.Actors["npc-bob2"] = &sim.Actor{
			ID: "npc-bob2", DisplayName: "bob", Kind: sim.KindNPCShared,
			State: sim.StateIdle, Pos: sim.TilePos{X: 3, Y: 4},
			CurrentHuddleID: "h1",
		}
		world.Huddles["h1"] = &sim.Huddle{
			ID: "h1",
			Members: map[sim.ActorID]struct{}{
				"pc-tester": {}, "npc-john": {}, "npc-bob1": {}, "npc-bob2": {},
			},
		}
		world.Scenes["sc1"] = &sim.Scene{
			ID: "sc1", Bound: sim.NewUnboundedBound(),
			Huddles: map[sim.HuddleID]struct{}{"h1": {}},
		}
		world.Scenes["sc2"] = &sim.Scene{
			ID: "sc2", Bound: sim.NewUnboundedBound(),
			Huddles: map[sim.HuddleID]struct{}{},
		}
		world.Quotes = map[sim.QuoteID]*sim.SceneQuote{
			// Included: public, John's, in the PC's scene, live.
			1: {ID: 1, SceneID: "sc1", SellerID: "npc-john",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 2, ConsumeNow: true,
				State: sim.SceneQuoteStateActive, CreatedAt: now.Add(-2 * time.Minute), ExpiresAt: live},
			// Included + targeted: addressed to this PC; newer than 1 but
			// targeted sorts first anyway.
			2: {ID: 2, SceneID: "sc1", SellerID: "npc-john", TargetBuyer: "pc-tester",
				Lines: []sim.QuoteLine{{ItemKind: "nights_stay", Qty: 1}}, Amount: 4, ConsumeNow: false,
				State: sim.SceneQuoteStateActive, CreatedAt: now.Add(-1 * time.Minute), ExpiresAt: live},
			// Excluded: targeted at someone else.
			3: {ID: 3, SceneID: "sc1", SellerID: "npc-john", TargetBuyer: "npc-mary",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 2, ConsumeNow: true,
				State: sim.SceneQuoteStateActive, CreatedAt: now, ExpiresAt: live},
			// Excluded: past ExpiresAt though still marked Active (sweep lag).
			4: {ID: 4, SceneID: "sc1", SellerID: "npc-john",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 2, ConsumeNow: true,
				State: sim.SceneQuoteStateActive, CreatedAt: now.Add(-20 * time.Minute),
				ExpiresAt: now.Add(-10 * time.Minute)},
			// Excluded: terminal state.
			5: {ID: 5, SceneID: "sc1", SellerID: "npc-john",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 2, ConsumeNow: true,
				State: sim.SceneQuoteStateSuperseded, CreatedAt: now, ExpiresAt: live},
			// Excluded: scene doesn't observe the PC's huddle.
			6: {ID: 6, SceneID: "sc2", SellerID: "npc-john",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 2, ConsumeNow: true,
				State: sim.SceneQuoteStateActive, CreatedAt: now, ExpiresAt: live},
			// Excluded: group order (names someone besides this PC) — V1 scope.
			7: {ID: 7, SceneID: "sc1", SellerID: "npc-john",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 6, ConsumeNow: true,
				ConsumerIDs: []sim.ActorID{"pc-tester", "npc-mary"},
				State:       sim.SceneQuoteStateActive, CreatedAt: now, ExpiresAt: live},
			// Excluded: seller not co-huddled with the PC.
			8: {ID: 8, SceneID: "sc1", SellerID: "npc-mary",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 2, ConsumeNow: true,
				State: sim.SceneQuoteStateActive, CreatedAt: now, ExpiresAt: live},
			// Excluded: seller's display name is ambiguous within the huddle
			// (the other Bob), so a take's seller resolution would reject.
			9: {ID: 9, SceneID: "sc1", SellerID: "npc-bob1",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 2, ConsumeNow: true,
				State: sim.SceneQuoteStateActive, CreatedAt: now, ExpiresAt: live},
			// Included: public, and the only person it names is this PC.
			10: {ID: 10, SceneID: "sc1", SellerID: "npc-john",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 3, ConsumeNow: true,
				ConsumerIDs: []sim.ActorID{"pc-tester"},
				State:       sim.SceneQuoteStateActive, CreatedAt: now.Add(-3 * time.Minute), ExpiresAt: live},
			// Excluded: public, and the only person it names is someone else.
			11: {ID: 11, SceneID: "sc1", SellerID: "npc-john",
				Lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, Amount: 3, ConsumeNow: true,
				ConsumerIDs: []sim.ActorID{"npc-bob1"},
				State:       sim.SceneQuoteStateActive, CreatedAt: now, ExpiresAt: live},
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed quotes world: %v", err)
	}
	return w
}

func TestHandlePCQuotes_EligibilityMatrix(t *testing.T) {
	srv := NewServer(quotesWorld(t), okAuth{})

	rec := get(t, srv, "/api/village/pc/quotes")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var res pcQuotesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(res.Quotes) != 3 {
		t.Fatalf("len = %d, want 3 (quotes 2, 1, 10; 3-9 and 11 excluded); body=%s", len(res.Quotes), rec.Body.String())
	}

	// Targeted-at-me sorts first.
	q := res.Quotes[0]
	if q.QuoteID != 2 || !q.Targeted {
		t.Errorf("quotes[0] = %+v, want quote 2 targeted", q)
	}
	if q.Seller != "John Ellis" || q.Item != "nights_stay" || q.Amount != 4 || q.ConsumeNow {
		t.Errorf("quotes[0] terms = %+v, want John Ellis / nights_stay / 4 / consume_now=false", q)
	}
	// No catalog entry for nights_stay in this seed — label falls back to
	// the wire name.
	if q.DisplayLabel != "nights_stay" {
		t.Errorf("quotes[0].DisplayLabel = %q, want fallback nights_stay", q.DisplayLabel)
	}

	q = res.Quotes[1]
	if q.QuoteID != 1 || q.Targeted {
		t.Errorf("quotes[1] = %+v, want quote 1 untargeted", q)
	}
	if q.DisplayLabel != "Stew" {
		t.Errorf("quotes[1].DisplayLabel = %q, want catalog label Stew", q.DisplayLabel)
	}
	if q.ExpiresInSeconds <= 0 {
		t.Errorf("quotes[1].ExpiresInSeconds = %d, want > 0", q.ExpiresInSeconds)
	}

	if q = res.Quotes[2]; q.QuoteID != 10 {
		t.Errorf("quotes[2] = %+v, want quote 10, which names only this PC", q)
	}
}

func TestHandlePCQuotes_UnhuddledPCEmpty(t *testing.T) {
	// A login-bound PC with no huddle sees no quotes — predicate 3 would
	// reject any take, so the list is honestly empty (the compose path and
	// the ZBBS-HOME-427 pay-time bootstrap cover walk-in offers).
	w := seededWorld(t)
	seedPC(t, w, "pc-tester", "tester", 10, 10)
	srv := NewServer(w, okAuth{})

	rec := get(t, srv, "/api/village/pc/quotes")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var res pcQuotesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(res.Quotes) != 0 {
		t.Errorf("len = %d, want 0", len(res.Quotes))
	}
}

func TestHandlePCQuotes_NoPCEmpty(t *testing.T) {
	// No PC bound to the session login: stable empty shape, 200 — same
	// posture as pc/me's exists=false, so the modal renders no rows rather
	// than erroring.
	srv := NewServer(seededWorld(t), okAuth{})

	rec := get(t, srv, "/api/village/pc/quotes")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "{\"quotes\":[]}\n" && got != "{\"quotes\":[]}" {
		t.Errorf("body = %q, want {\"quotes\":[]}", got)
	}
}

// make_to_order reaches the Pay box so it can say "pay now, receive later"
// before the player pays; a stocked lot carries false.
func TestHandlePCQuotes_MakeToOrderFlag(t *testing.T) {
	w := quotesWorld(t)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Quotes[1].MakeToOrder = true
		return nil, nil
	}}); err != nil {
		t.Fatalf("mark quote 1: %v", err)
	}
	rec := get(t, NewServer(w, okAuth{}), "/api/village/pc/quotes")
	var res pcQuotesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(rec.Body.String(), `"make_to_order":true`) {
		t.Errorf("body lacks make_to_order:true: %s", rec.Body.String())
	}
	for _, q := range res.Quotes {
		if want := q.QuoteID == 1; q.MakeToOrder != want {
			t.Errorf("quote %d make_to_order = %v, want %v", q.QuoteID, q.MakeToOrder, want)
		}
	}
}

// A quote to the whole room that names only the player is taken from the Pay box with
// the row's own terms and no consumers.
func TestHandlePCQuotes_QuoteNamingOnlyThePlayerCanBeTaken(t *testing.T) {
	w := payWorld(t)
	srv := NewServer(w, okAuth{})
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.ItemKinds["nail"] = &sim.ItemKindDef{Name: "nail", DisplayLabel: "Nail", Category: sim.ItemCategoryMaterial}
		world.Actors["hannah"].Goods.Set("nail", 3)
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed nails: %v", err)
	}
	lines := []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}}
	if _, err := w.Send(sim.SceneQuoteCreate("hannah", lines, 3, false, "", []string{"Buyer"}, time.Now().UTC())); err != nil {
		t.Fatalf("SceneQuoteCreate: %v", err)
	}

	rec := get(t, srv, "/api/village/pc/quotes")
	var list pcQuotesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list.Quotes) != 1 {
		t.Fatalf("quotes = %+v, want the one that names the player", list.Quotes)
	}

	row := list.Quotes[0]
	rec = post(t, srv, "/api/village/pc/pay", fmt.Sprintf(
		`{"seller":%q,"item":%q,"qty":%d,"amount":%d,"consume_now":%t,"quote_id":%d}`,
		row.Seller, row.Item, row.Qty, row.Amount, row.ConsumeNow, row.QuoteID,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("take status = %d; body=%s", rec.Code, rec.Body.String())
	}
	snap := w.Published()
	if got, left := snap.Actors["pc-buyer"].Goods.Count("nail"), snap.Actors["hannah"].Goods.Count("nail"); got != 1 || left != 2 {
		t.Errorf("after the take the player holds %d nails and Hannah %d, want 1 and 2", got, left)
	}
}
