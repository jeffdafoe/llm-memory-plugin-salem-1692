package perception

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// deadEndGoldenBase builds the LLM-154 at-location dead-end fixture: a laborer
// (Goodman Silence) at the Tavern, whose only keeper (John Ellis) works there.
// The caller places the customer (inside the interior, or outdoors at the loiter
// slot) and sets the keeper's state, so one fixture drives the shut/open ×
// inside/loitering matrix. An asleep keeper reads the business shut (LLM-126:
// the innkeeper sleeps AT the inn); an awake one tends it. Fixed PublishedAt, no
// orders → byte-stable.
func deadEndGoldenBase(customerInside bool, keeperState sim.ActorState) (*sim.Snapshot, sim.ActorID) {
	const (
		customerID = sim.ActorID("silence")
		keeperID   = sim.ActorID("john_ellis")
		tavern     = sim.StructureID("tavern")
	)
	zero := 0
	now := 13 * 60 // 13:00 — daytime, so no sleep/return-to-post cue competes for the prompt
	published := time.Date(2026, 6, 25, 13, 0, 0, 0, time.UTC)
	tavernPin := sim.WorldPos{X: 120, Y: 120}
	customer := &sim.ActorSnapshot{
		Kind:        sim.KindNPCStateful,
		DisplayName: "Goodman Silence",
		Role:        "laborer",
		State:       sim.StateIdle,
		Coins:       6,
		Needs:       map[sim.NeedKey]int{},
	}
	if customerInside {
		customer.InsideStructureID = tavern
		// Standing in the interior with the keeper asleep there: he is co-present
		// but not addressable — name him so the room doesn't read empty.
		if keeperState == sim.StateSleeping {
			customer.ColocatedSleeperIDs = []sim.ActorID{keeperID}
		}
	} else {
		customer.Pos = tavernPin.Tile() // outdoors, at the Tavern's loiter pin (offset 0)
	}
	keeper := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "John Ellis",
		Role:              "innkeeper",
		State:             keeperState,
		WorkStructureID:   tavern,
		InsideStructureID: tavern,
		Coins:             20,
		Needs:             map[sim.NeedKey]int{},
	}
	nm := now
	snap := &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &nm,
		NeedThresholds:   sim.NeedThresholds{},
		Assets:           emptyAssetSet,
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{customerID: customer, keeperID: keeper},
		Structures: map[sim.StructureID]*sim.Structure{
			tavern: innStructure(tavern, "Tavern"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(tavern): {
				ID:            sim.VillageObjectID(tavern),
				DisplayName:   "Tavern",
				Pos:           tavernPin,
				LoiterOffsetX: &zero,
				LoiterOffsetY: &zero,
			},
		},
	}
	return snap, customerID
}

func customerAtShutBusinessLoitering() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id := deadEndGoldenBase(false, sim.StateSleeping)
	return snap, id, nil
}

func customerAtShutBusinessInside() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id := deadEndGoldenBase(true, sim.StateSleeping)
	return snap, id, nil
}

func customerAtOpenBusiness() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id := deadEndGoldenBase(false, sim.StateIdle)
	return snap, id, nil
}

// TestFindLoiterStructure_EffectivePin (LLM-327) pins the loiter-attribution fix:
// findLoiterStructure must use the EFFECTIVE loiter pin the substrate parks
// visitors on (per-instance → door → footprint fallback via
// sim.EffectiveLoiterOffset), not the raw per-instance offset. A structure with
// no explicit loiter override parks visitors at its door-pin; the old code looked
// at the anchor tile, so an actor standing where move_to actually put it (the
// door, > LoiterAttributionTiles from the anchor) was never attributed — and the
// "outdoors by X" line plus the DeadEndShutBusiness shut cue both silently dropped
// (the live Silence-at-the-closed-Tavern case).
func TestFindLoiterStructure_EffectivePin(t *testing.T) {
	const tavern = sim.StructureID("tavern")
	anchor := sim.WorldPos{X: 320, Y: 320}
	dx, dy := 0, 3 // asset door offset; computeLoiterTile parks visitors at anchor+(0, dy+1)
	snap := &sim.Snapshot{
		Assets: map[sim.AssetID]*sim.Asset{
			"tavern-asset": {ID: "tavern-asset", DoorOffsetX: &dx, DoorOffsetY: &dy},
		},
		Structures: map[sim.StructureID]*sim.Structure{
			tavern: {ID: tavern, DisplayName: "Tavern"},
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(tavern): {
				ID: sim.VillageObjectID(tavern), DisplayName: "Tavern",
				AssetID: "tavern-asset", Pos: anchor, // LoiterOffset nil → door fallback
			},
		},
	}
	pin := anchor.Tile().Add(sim.TileOffset{DX: dx, DY: dy + 1}) // the effective visitor pin

	// Standing at the door-pin (where move_to parks a visitor) → attributed.
	if name, id := findLoiterStructure(snap, &sim.ActorSnapshot{Pos: pin}); id != tavern || name != "Tavern" {
		t.Errorf("at door-pin: got (%q, %q), want (Tavern, tavern) — must attribute via the effective pin", name, id)
	}
	// Standing at the anchor (where the old raw-offset code looked) → NOT attributed:
	// the door-pin is dy+1=4 tiles away, past LoiterAttributionTiles (1).
	if name, id := findLoiterStructure(snap, &sim.ActorSnapshot{Pos: anchor.Tile()}); id != "" || name != "" {
		t.Errorf("at anchor: got (%q, %q), want empty — anchor is out of loiter range of the door-pin", name, id)
	}
}

// TestShutBusinessCueOnlyWhenUntended is the LLM-154 cross-scenario invariant: the
// at-location "is shut — no one is tending it" clause appears in EXACTLY the scenarios
// where the actor stands at a business NOBODY is tending, and never at an attended
// one. The live, situated complement of the ObservedClosed memory invariant
// (TestExperientialShutCueOnlyWhenRemembered). The matrix must exercise both branches
// for the check to mean anything.
//
// "Tending" widened in LLM-527 from the keeper alone to anyone minding the place,
// which moved two scenarios off this list. "laboring_worker_employer_away" is
// Silence at work inside the Tavern with John gone to the General Store: the old
// rule told the very woman working it that it was shut and no one was tending it.
// "constable_at_farm_worked_by_hired_hand" is the onlooker half of the same shape.
func TestShutBusinessCueOnlyWhenUntended(t *testing.T) {
	const marker = "is shut — no one is tending it"
	untended := map[string]bool{
		"customer_at_shut_business_loitering": true,
		"customer_at_shut_business_inside":    true,
		// LLM-463: turned away at the Tavern door with John abed. The live cue and
		// the remembered dead-end line must BOTH be present — the pairing is the
		// point of the scenario, since the live cue alone is what the village had
		// while the trail stayed silent.
		"turned_away_outdoors_at_shut_tavern": true,
		// LLM-771: the same door with the keeper's shift on him. Outside his
		// hours the line names the opening hour instead of "no one is tending it"
		// (TestShutLineNamesHoursOnlyOutsideKeeperHours pins which form).
		"turned_away_at_tavern_before_opening": true,
		"turned_away_at_tavern_after_close":    true,
		"turned_away_at_tavern_in_hours":       true,
		// LLM-611 foil: Josiah stands in the Ellis Farm while Elizabeth is indoors in
		// her farmhouse — that is what "nobody within earshot" looks like from inside
		// someone else's business, so the shut cue is correct here. It is incidental
		// to what that scenario pins (the buy rule's audience gate); the alternative
		// was deleting her from the world, which made a worse foil.
		"keeper_off_post_buying_alone": true,
		// LLM-1010: the brewer is asleep in his own Brewery, so no one is tending it.
		"reseller_at_supplier_seller_asleep": true,
		// LLM-1358: a hired worker waits at the General Store, its keeper in the Tavern.
		"worker_waiting_at_shut_shop": true,
	}
	var sawUntended, sawTended bool
	for _, sc := range perceptionScenarios {
		sc := sc
		got := renderScenario(sc)
		want := untended[sc.name]
		if want {
			sawUntended = true
		} else {
			sawTended = true
		}
		has := strings.Contains(got, marker) ||
			strings.Contains(got, " is shut until ") ||
			strings.Contains(got, " is shut for the day — it opens at ")
		if has != want {
			t.Errorf("scenario %q: shut cue present=%v, want %v", sc.name, has, want)
		}
	}
	if !sawUntended || !sawTended {
		t.Errorf("matrix must exercise both branches: sawUntended=%v sawTended=%v", sawUntended, sawTended)
	}
}

// TestIsShutBusiness pins the live dead-end gate (LLM-154): a business reads shut
// only when it has a worker and no awake worker is tending it, the actor's own
// workplace is never read as shut, and a non-business is never shut. Mirrors the
// sim-side keeperPresentAt gates (StateSleeping disqualifies, StateResting still
// counts, a wandered keeper isn't present — closed_business.go).
func TestIsShutBusiness(t *testing.T) {
	const (
		tavern = sim.StructureID("tavern")
		home   = sim.StructureID("cottage")
	)
	zero := 0
	villageObjects := map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(tavern): {
			ID: sim.VillageObjectID(tavern), DisplayName: "Tavern",
			Pos: sim.WorldPos{X: 50, Y: 50}, LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		},
	}
	mkSnap := func(workers ...*sim.ActorSnapshot) *sim.Snapshot {
		actors := map[sim.ActorID]*sim.ActorSnapshot{}
		for i, w := range workers {
			actors[sim.ActorID(fmt.Sprintf("w%d", i))] = w
		}
		return &sim.Snapshot{
			Actors:         actors,
			Structures:     map[sim.StructureID]*sim.Structure{tavern: innStructure(tavern, "Tavern"), home: plainStructure(home, "Cottage")},
			VillageObjects: villageObjects,
		}
	}
	keeperInside := func(state sim.ActorState) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{WorkStructureID: tavern, InsideStructureID: tavern, State: state}
	}
	customer := &sim.ActorSnapshot{} // a passer-by who works nowhere

	cases := []struct {
		name string
		snap *sim.Snapshot
		a    *sim.ActorSnapshot
		stID sim.StructureID
		want bool
	}{
		{"keeper asleep inside → shut", mkSnap(keeperInside(sim.StateSleeping)), customer, tavern, true},
		{"keeper awake inside → open", mkSnap(keeperInside(sim.StateIdle)), customer, tavern, false},
		{"keeper on break (resting) → open", mkSnap(keeperInside(sim.StateResting)), customer, tavern, false},
		{"keeper awake but wandered off → shut", mkSnap(&sim.ActorSnapshot{WorkStructureID: tavern, State: sim.StateIdle, Pos: sim.WorldPos{X: 9000, Y: 9000}.Tile()}), customer, tavern, true},
		{"no workers (a residence) → not a business", mkSnap(), customer, tavern, false},
		{"actor's own workplace is never shut", mkSnap(keeperInside(sim.StateSleeping)), &sim.ActorSnapshot{WorkStructureID: tavern}, tavern, false},
		{"empty structure id", mkSnap(keeperInside(sim.StateSleeping)), customer, "", false},
		{"nil actor", mkSnap(keeperInside(sim.StateSleeping)), nil, tavern, false},
	}
	for _, c := range cases {
		if got := isShutBusiness(c.snap, c.a, c.stID); got != c.want {
			t.Errorf("%s: isShutBusiness = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestDeadEndClause pins the rendered sentence (LLM-154): named from the inside or
// outdoors structure field, sentence-start capitalized, with the possessive
// proper-name path leaving its article-free name intact. Empty when there is no
// dead end or no place name.
func TestDeadEndClause(t *testing.T) {
	cases := []struct {
		name string
		view SurroundingsView
		want string
	}{
		{"no dead end", SurroundingsView{}, ""},
		{"inside, common-noun place", SurroundingsView{LocationDeadEnd: DeadEndShutBusiness, StructureName: "Tavern"}, "The Tavern is shut — no one is tending it."},
		{"outdoors, common-noun place", SurroundingsView{LocationDeadEnd: DeadEndShutBusiness, NearbyStructureName: "Tavern"}, "The Tavern is shut — no one is tending it."},
		{"possessive proper name keeps no article", SurroundingsView{LocationDeadEnd: DeadEndShutBusiness, StructureName: "Hannah's Inn"}, "Hannah's Inn is shut — no one is tending it."},
		{"dead end but no place name → empty", SurroundingsView{LocationDeadEnd: DeadEndShutBusiness}, ""},
		{"outside hours, before opening", SurroundingsView{LocationDeadEnd: DeadEndShutBusiness, NearbyStructureName: "Tavern", DeadEndShutHours: "until 3 in the afternoon"}, "The Tavern is shut until 3 in the afternoon."},
		{"outside hours, after close", SurroundingsView{LocationDeadEnd: DeadEndShutBusiness, StructureName: "Blacksmith", DeadEndShutHours: "for the day — it opens at 7 in the morning"}, "The Blacksmith is shut for the day — it opens at 7 in the morning."},
	}
	for _, c := range cases {
		if got := deadEndClause(c.view); got != c.want {
			t.Errorf("%s: deadEndClause = %q, want %q", c.name, got, c.want)
		}
	}
}
