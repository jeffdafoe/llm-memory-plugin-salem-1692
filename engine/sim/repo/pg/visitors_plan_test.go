package pg

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// visitors_plan_test.go — pure round-trip coverage for the visitor.plan jsonb
// codec (LLM-373): encodeVisitorPlan (off the live Actor) → applyVisitorPlan (onto
// a LoadedVisitor). No DB — the DB integration path is covered by
// visitors_integration_test.go.

func TestVisitorPlanRoundTrip(t *testing.T) {
	roomExpiry := time.Now().UTC().Add(8 * time.Hour)
	created := time.Now().UTC().Add(-time.Hour)
	a := &sim.Actor{
		ID: "vstr-00001234",
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"cheese": 3, "ale": 2, "coat": 1, "skillet": 1}).WithWear(map[sim.ItemKind]int{"coat": 240}).WithSpares(map[sim.ItemKind][]int{"skillet": {3}}).
			WithBought(map[sim.ItemKind]sim.Purchase{"ale": {Seller: "John Ellis", At: roomExpiry}}),
		Coins: 42,
		// LLM-1192: a restart does not make worn goods new.
		RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
			{RoomID: 5, Source: sim.AccessSourceLedger}: {
				RoomID: 5, Source: sim.AccessSourceLedger, LedgerID: 12,
				ExpiresAt: &roomExpiry, Active: true, CreatedAt: created,
			},
		},
		VisitorState: &sim.VisitorState{
			VisitedBusinesses: []sim.StructureID{"str-a", "str-b"},
			// LLM-545 shared-word memory rides the plan jsonb.
			PayloadSharedWith: []sim.ActorID{"hannah", "john"},
			// LLM-455 merchant errand rides the plan jsonb.
			Trade: &sim.TradeErrand{Direction: sim.TradeDirectionBuy, Good: "cheese", Counterparty: "str-a", Settled: true},
			// LLM-644 trip budget rides the plan jsonb. Deliberately distinct
			// from Coins so a codec that conflated the two would fail here.
			SpendBudget: 17,
			// LLM-1588 wages set aside for two hires.
			WagesHeld: map[sim.LaborID]int{154: 8, 155: 4},
		},
	}

	js, err := encodeVisitorPlan(a)
	if err != nil {
		t.Fatalf("encodeVisitorPlan: %v", err)
	}
	lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(js), lv); err != nil {
		t.Fatalf("applyVisitorPlan: %v", err)
	}

	if len(lv.VisitorState.VisitedBusinesses) != 2 ||
		lv.VisitorState.VisitedBusinesses[0] != "str-a" || lv.VisitorState.VisitedBusinesses[1] != "str-b" {
		t.Errorf("VisitedBusinesses = %v; want [str-a str-b]", lv.VisitorState.VisitedBusinesses)
	}
	if len(lv.VisitorState.PayloadSharedWith) != 2 ||
		lv.VisitorState.PayloadSharedWith[0] != "hannah" || lv.VisitorState.PayloadSharedWith[1] != "john" {
		t.Errorf("PayloadSharedWith = %v; want [hannah john]", lv.VisitorState.PayloadSharedWith)
	}
	if lv.Coins != 42 {
		t.Errorf("Coins = %d; want 42", lv.Coins)
	}
	if lv.VisitorState.SpendBudget != 17 {
		t.Errorf("SpendBudget = %d; want 17", lv.VisitorState.SpendBudget)
	}
	if !maps.Equal(lv.VisitorState.WagesHeld, a.VisitorState.WagesHeld) {
		t.Errorf("WagesHeld = %v; want %v", lv.VisitorState.WagesHeld, a.VisitorState.WagesHeld)
	}
	if lv.VisitorState.Trade == nil {
		t.Fatal("Trade errand did not round-trip through the plan jsonb")
	}
	if lv.VisitorState.Trade.Direction != sim.TradeDirectionBuy || lv.VisitorState.Trade.Good != "cheese" ||
		lv.VisitorState.Trade.Counterparty != "str-a" || !lv.VisitorState.Trade.Settled {
		t.Errorf("Trade round-trip = %+v; want buy cheese @ str-a settled", lv.VisitorState.Trade)
	}
	if lv.Goods.Count("cheese") != 3 || lv.Goods.Count("ale") != 2 {
		t.Errorf("Inventory = %v; want cheese:3 ale:2", lv.Goods.Counts())
	}
	if lv.Goods.Row("coat").Left != 240 || !slices.Equal(lv.Goods.Row("skillet").Spares, []int{3}) {
		t.Errorf("wear = %v / %v; want coat:240 and skillet:[3]", lv.Goods.Row("coat"), lv.Goods.Row("skillet"))
	}
	if b := lv.Goods.Row("ale").Bought; b.Seller != "John Ellis" || !b.At.Equal(roomExpiry) {
		t.Errorf("the ale was bought of %+v, want of John Ellis", b)
	}
	g := lv.RoomAccess[sim.RoomAccessKey{RoomID: 5, Source: sim.AccessSourceLedger}]
	if g == nil || g.LedgerID != 12 || !g.Active || g.ExpiresAt == nil || !g.ExpiresAt.Equal(roomExpiry) {
		t.Errorf("restored grant = %+v; want active ledger grant ledger=12 expiry=%v", g, roomExpiry)
	}
}

// TestVisitorPlanPeddlerErrandRoundTrip — the shortage peddler's errand fields
// (LLM-656) ride the plan jsonb: the Peddler flag and the short keeper's id, so a
// mid-visit redeploy resumes him as a peddler for one keeper, not as a factor
// bound to a building.
func TestVisitorPlanPeddlerErrandRoundTrip(t *testing.T) {
	a := &sim.Actor{
		ID:    "vstr-ped",
		Coins: 38,
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"meat": 4}),
		VisitorState: &sim.VisitorState{
			Trade: &sim.TradeErrand{Direction: sim.TradeDirectionSell, Good: "meat", Counterparty: "tavern",
				Keeper: "john", Peddler: true, ShipmentQty: 4, Delivered: 1},
			SpendBudget: 38,
		},
	}
	js, err := encodeVisitorPlan(a)
	if err != nil {
		t.Fatalf("encodeVisitorPlan: %v", err)
	}
	lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(js), lv); err != nil {
		t.Fatalf("applyVisitorPlan: %v", err)
	}
	tr := lv.VisitorState.Trade
	if tr == nil || !tr.Peddler || tr.Keeper != "john" || tr.Good != "meat" || tr.Counterparty != "tavern" ||
		tr.ShipmentQty != 4 || tr.Delivered != 1 {
		t.Errorf("peddler errand round-trip = %+v; want sell meat @ tavern for john, peddler, 4 shipped / 1 delivered", tr)
	}
}

// TestVisitorPlanReceivedFromRoundTrip — the LLM-875 provenance rows ride the
// plan jsonb, so a mid-visit deploy keeps the keeper's "the same five he had off
// you" line. Out-of-band junk (a blank id or kind, a non-positive count) is
// dropped on the way in and the rest kept.
func TestVisitorPlanReceivedFromRoundTrip(t *testing.T) {
	a := &sim.Actor{
		ID: "vstr-0000fac0",
		VisitorState: &sim.VisitorState{
			ReceivedFrom: map[sim.ActorID]map[sim.ItemKind]int{
				"josiah": {"wheat": 5, "cheese": 2},
				"hannah": {"firewood": 1},
			},
		},
	}
	js, err := encodeVisitorPlan(a)
	if err != nil {
		t.Fatalf("encodeVisitorPlan: %v", err)
	}
	lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(js), lv); err != nil {
		t.Fatalf("applyVisitorPlan: %v", err)
	}
	got := lv.VisitorState.ReceivedFrom
	if len(got) != 2 || got["josiah"]["wheat"] != 5 || got["josiah"]["cheese"] != 2 || got["hannah"]["firewood"] != 1 {
		t.Errorf("ReceivedFrom round-trip = %v; want josiah{wheat:5 cheese:2} hannah{firewood:1}", got)
	}

	lv2 := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	raw := []byte(`{"received_from":{"":{"wheat":3},"josiah":{"":4,"wheat":0,"cheese":-2,"flour":6},"mary":{"salt":0}}}`)
	if err := applyVisitorPlan(raw, lv2); err != nil {
		t.Fatalf("applyVisitorPlan(junk): %v", err)
	}
	got2 := lv2.VisitorState.ReceivedFrom
	if len(got2) != 1 || len(got2["josiah"]) != 1 || got2["josiah"]["flour"] != 6 {
		t.Errorf("sanitized ReceivedFrom = %v; want only josiah{flour:6}", got2)
	}

	// No rows: the field is omitted, keeping every other visitor's document as it was.
	empty, err := encodeVisitorPlan(&sim.Actor{ID: "vstr-0000eeee", VisitorState: &sim.VisitorState{}})
	if err != nil {
		t.Fatalf("encodeVisitorPlan(empty): %v", err)
	}
	if strings.Contains(empty, "received_from") {
		t.Errorf("empty provenance encoded as %s; want the field omitted", empty)
	}
}

// TestVisitorPlanPayloadSharedWithSanitized — the LLM-545 decode posture for
// out-of-band plan data: duplicates and blank ids are dropped on the way in (the
// engine-side writer keeps the set unique, so they can only come from an edited
// row), a JSON null field decodes to an empty set, and a structurally corrupt
// array (non-string element) fails the whole plan apply like any other corrupt
// plan. Unknown-but-well-formed actor ids are RETAINED — perception intersects
// against the live snapshot before rendering, so they stay harmless.
func TestVisitorPlanPayloadSharedWithSanitized(t *testing.T) {
	lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	raw := []byte(`{"payload_shared_with":["hannah","","hannah","john","hannah"]}`)
	if err := applyVisitorPlan(raw, lv); err != nil {
		t.Fatalf("applyVisitorPlan: %v", err)
	}
	got := lv.VisitorState.PayloadSharedWith
	if len(got) != 2 || got[0] != "hannah" || got[1] != "john" {
		t.Errorf("PayloadSharedWith = %v; want deduped [hannah john] with blanks dropped", got)
	}

	lv2 := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(`{"payload_shared_with":null}`), lv2); err != nil {
		t.Fatalf("applyVisitorPlan(null field): %v", err)
	}
	if lv2.VisitorState.PayloadSharedWith != nil {
		t.Errorf("null field decoded to %v; want empty", lv2.VisitorState.PayloadSharedWith)
	}

	lv3 := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(`{"payload_shared_with":[42]}`), lv3); err == nil {
		t.Error("non-string array element must fail the plan apply like any corrupt plan")
	}

	// An oversized array (only reachable from an edited/corrupt row — the writer
	// caps at sim.MaxPayloadSharedWith) is truncated at the cap, not rejected:
	// the rest of the plan is independently valid. Blanks and duplicates are
	// interleaved so the ordering is pinned: dedup/drop first, THEN cap — junk
	// entries never consume cap slots, and the retained set is the first cap
	// distinct ids in stored order.
	big, err := json.Marshal(struct {
		IDs []string `json:"payload_shared_with"`
	}{IDs: func() []string {
		var ids []string
		for i := 0; i < sim.MaxPayloadSharedWith+10; i++ {
			ids = append(ids, fmt.Sprintf("actor-%03d", i), "", fmt.Sprintf("actor-%03d", i))
		}
		return ids
	}()})
	if err != nil {
		t.Fatalf("marshal oversized plan: %v", err)
	}
	lv4 := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan(big, lv4); err != nil {
		t.Fatalf("applyVisitorPlan(oversized): %v", err)
	}
	kept := lv4.VisitorState.PayloadSharedWith
	if len(kept) != sim.MaxPayloadSharedWith {
		t.Fatalf("oversized array retained %d ids; want truncation at the cap (%d)", len(kept), sim.MaxPayloadSharedWith)
	}
	for i, id := range kept {
		if want := sim.ActorID(fmt.Sprintf("actor-%03d", i)); id != want {
			t.Fatalf("kept[%d] = %q; want %q — dedup/blank-drop must run before the cap, preserving first-seen order", i, id, want)
		}
	}
}

// TestVisitorPlanEmpty — an absent / empty plan (an old-engine row, or a
// freshly-spawned visitor before its first checkpoint) applies as a clean no-op,
// leaving the LoadedVisitor at its zero plan.
func TestVisitorPlanEmpty(t *testing.T) {
	lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{Phase: sim.VisitorPhasePresent}}
	if err := applyVisitorPlan(nil, lv); err != nil {
		t.Fatalf("applyVisitorPlan(nil): %v", err)
	}
	if err := applyVisitorPlan([]byte("{}"), lv); err != nil {
		t.Fatalf("applyVisitorPlan({}): %v", err)
	}
	if lv.Coins != 0 || lv.Goods.Len() != 0 || lv.RoomAccess != nil ||
		lv.VisitorState.VisitedBusinesses != nil {
		t.Errorf("empty plan mutated the visitor: coins=%d inv=%v room=%v visited=%v",
			lv.Coins, lv.Goods.Rows(), lv.RoomAccess, lv.VisitorState.VisitedBusinesses)
	}

	// An actor carrying nothing encodes to a minimal object that round-trips clean.
	empty := &sim.Actor{ID: "vstr-0000eeee", VisitorState: &sim.VisitorState{}}
	js, err := encodeVisitorPlan(empty)
	if err != nil {
		t.Fatalf("encodeVisitorPlan(empty): %v", err)
	}
	lv2 := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(js), lv2); err != nil {
		t.Fatalf("applyVisitorPlan(empty): %v", err)
	}
	if lv2.Coins != 0 || lv2.Goods.Len() != 0 || len(lv2.RoomAccess) != 0 {
		t.Errorf("empty actor did not round-trip clean: %+v", lv2)
	}
}

// A hold of nothing or less, or one without the budget that it came out of, is not one that
// the engine wrote (LLM-1588).
func TestVisitorPlanWagesHeldDecode(t *testing.T) {
	for js, want := range map[string]map[sim.LaborID]int{
		`{"coins": 42, "spend_budget": 34, "wages_held": {"3": 8, "4": 0, "5": -2}}`: {3: 8},
		`{"coins": 42, "wages_held": {"3": 8}}`:                                      nil,
	} {
		lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
		if err := applyVisitorPlan([]byte(js), lv); err != nil {
			t.Fatalf("applyVisitorPlan(%s): %v", js, err)
		}
		if !maps.Equal(lv.VisitorState.WagesHeld, want) {
			t.Errorf("%s: WagesHeld = %v; want %v", js, lv.VisitorState.WagesHeld, want)
		}
	}
}

// TestVisitorPlanSpendBudgetDecode — the LLM-644 decode matrix for the trip
// budget. Absent (a pre-LLM-644 row) rehydrates with budget = wallet, the old
// uncapped behavior, so one in-flight legacy visit finishes as it began. An
// explicit 0 stays 0 — a spent-out factor must not refill by riding a deploy
// (the pointer-typed JSON field exists exactly so 0 and absent stay distinct).
// A negative value (out-of-band edit) clamps to 0.
func TestVisitorPlanSpendBudgetDecode(t *testing.T) {
	cases := []struct {
		name string
		plan string
		want int
	}{
		{"absent defaults to wallet", `{"coins": 42}`, 42},
		{"explicit zero stays zero", `{"coins": 42, "spend_budget": 0}`, 0},
		{"explicit value kept", `{"coins": 42, "spend_budget": 9}`, 9},
		{"negative clamps to zero", `{"coins": 42, "spend_budget": -5}`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
			if err := applyVisitorPlan([]byte(tc.plan), lv); err != nil {
				t.Fatalf("applyVisitorPlan: %v", err)
			}
			if lv.VisitorState.SpendBudget != tc.want {
				t.Errorf("SpendBudget = %d; want %d", lv.VisitorState.SpendBudget, tc.want)
			}
		})
	}

	// A spent budget survives the encode side too: 0 must be written
	// explicitly, not dropped by omitempty into the legacy-default path.
	spent := &sim.Actor{ID: "vstr-0000ffff", Coins: 42, VisitorState: &sim.VisitorState{SpendBudget: 0}}
	js, err := encodeVisitorPlan(spent)
	if err != nil {
		t.Fatalf("encodeVisitorPlan: %v", err)
	}
	lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(js), lv); err != nil {
		t.Fatalf("applyVisitorPlan: %v", err)
	}
	if lv.VisitorState.SpendBudget != 0 {
		t.Errorf("spent budget round-trip = %d; want 0 (encode must write the field explicitly)", lv.VisitorState.SpendBudget)
	}
}

// TestVisitorPlanCarterRouteRoundTrip — the carter's route (sim/carter.go) rides
// the plan jsonb: the Carter flag and every leg with its done mark, so a
// mid-visit redeploy resumes him on the same leg with the same stops ahead.
func TestVisitorPlanCarterRouteRoundTrip(t *testing.T) {
	a := &sim.Actor{
		ID: "vstr-0000cart", Goods: sim.GoodsOf(map[sim.ItemKind]int{"wheat": 25}), Coins: 20,
		VisitorState: &sim.VisitorState{
			SpendBudget: 45,
			Trade: &sim.TradeErrand{Direction: sim.TradeDirectionSell, Carter: true,
				Good: "wheat", Counterparty: "mill", Keeper: "joseph", ShipmentQty: 25, Delivered: 5,
				Legs: []sim.CarterLeg{
					{Buy: true, Good: "wheat", Qty: 25, Counterparty: "farm", Keeper: "liz", Unit: 1, Done: true},
					{Good: "wheat", Qty: 25, Counterparty: "mill", Keeper: "joseph", Unit: 1},
				}},
		},
	}
	js, err := encodeVisitorPlan(a)
	if err != nil {
		t.Fatalf("encodeVisitorPlan: %v", err)
	}
	lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(js), lv); err != nil {
		t.Fatalf("applyVisitorPlan: %v", err)
	}
	tr := lv.VisitorState.Trade
	if tr == nil || !tr.Carter || tr.Good != "wheat" || tr.Counterparty != "mill" || tr.Keeper != "joseph" || tr.ShipmentQty != 25 || tr.Delivered != 5 {
		t.Fatalf("carter errand round-trip = %+v; want the projected sell leg at the mill intact", tr)
	}
	if len(tr.Legs) != 2 || tr.Legs[0] != a.VisitorState.Trade.Legs[0] || tr.Legs[1] != a.VisitorState.Trade.Legs[1] {
		t.Errorf("legs round-trip = %+v; want %+v", tr.Legs, a.VisitorState.Trade.Legs)
	}
	if leg := tr.CarterLeg(); leg == nil || leg.Buy || leg.Keeper != "joseph" {
		t.Errorf("current leg after the round-trip = %+v; want the sell at the mill", leg)
	}
	// A peddler's document carries no legs and decodes as it did.
	p := &sim.Actor{ID: "vstr-0000ped0", VisitorState: &sim.VisitorState{
		Trade: &sim.TradeErrand{Direction: sim.TradeDirectionSell, Good: "meat", Counterparty: "tavern", Keeper: "john", Peddler: true}}}
	js, err = encodeVisitorPlan(p)
	if err != nil {
		t.Fatalf("encodeVisitorPlan(peddler): %v", err)
	}
	if strings.Contains(js, `"legs"`) || strings.Contains(js, `"carter"`) {
		t.Errorf("a peddler's plan carries carter keys: %s", js)
	}
}

// TestVisitorPlanDropsMalformedCarterLeg — an out-of-band leg with no price or
// no quantity is dropped at decode, never normalized into an executable leg
// that would move residue for free (code_review).
func TestVisitorPlanDropsMalformedCarterLeg(t *testing.T) {
	js := `{"coins":45,"spend_budget":45,"trade":{"direction":"sell","good":"wheat","counterparty":"farm","keeper":"liz","carter":true,
		"legs":[{"buy":true,"good":"wheat","qty":25,"counterparty":"farm","keeper":"liz","unit":0},
		        {"buy":true,"good":"iron","qty":0,"counterparty":"farm","keeper":"liz","unit":3},
		        {"good":"wheat","qty":25,"counterparty":"mill","keeper":"joseph","unit":1}]}}`
	lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
	if err := applyVisitorPlan([]byte(js), lv); err != nil {
		t.Fatalf("applyVisitorPlan: %v", err)
	}
	tr := lv.VisitorState.Trade
	if tr == nil || !tr.Carter || len(tr.Legs) != 1 || tr.Legs[0].Buy || tr.Legs[0].Good != "wheat" || tr.Legs[0].Unit != 1 {
		t.Errorf("legs = %+v, want only the well-formed sell leg", tr.Legs)
	}
}

// LLM-1597: the coins kept for bed and board survive a restart. A row from before the field
// loads with none, and a figure that is no part of the budget is brought into it.
func TestVisitorPlanKeptForBoard(t *testing.T) {
	js, err := encodeVisitorPlan(&sim.Actor{ID: "vstr-0000beef", Coins: 30, VisitorState: &sim.VisitorState{SpendBudget: 25, KeptForBoard: 16}})
	if err != nil {
		t.Fatalf("encodeVisitorPlan: %v", err)
	}
	for plan, want := range map[string]int{
		js:                                  16,
		`{"coins": 42, "spend_budget": 30}`: 0,
		`{"coins": 42, "spend_budget": 9, "kept_for_board": 20}`:  9,
		`{"coins": 42, "spend_budget": 30, "kept_for_board": -4}`: 0,
	} {
		lv := &sim.LoadedVisitor{VisitorState: &sim.VisitorState{}}
		if err := applyVisitorPlan([]byte(plan), lv); err != nil {
			t.Fatalf("applyVisitorPlan(%s): %v", plan, err)
		}
		if lv.VisitorState.KeptForBoard != want {
			t.Errorf("%s: KeptForBoard = %d, want %d", plan, lv.VisitorState.KeptForBoard, want)
		}
	}
}
