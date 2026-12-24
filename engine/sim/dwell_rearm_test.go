package sim

import (
	"testing"
	"time"
)

// dwell_rearm_test.go — LLM-281. rearmDwellAtSource re-applies the arrival
// drink (burst + open-ended dwell credit) for a present, red, credit-less actor
// standing on a refresh source's loiter pin, so an actor that never fired an
// ActorArrived (placed / checkpoint-loaded on the pin) — or one whose credit
// terminated at the floor while it stayed put — still recovers instead of
// sitting at the fountain forever. Driven through the public ApplyDwellTick
// command against a hand-built world, reusing intptr from npc_sleep_test.go.

// rearmTestWorld seeds a world with an infinite thirst well and a multi-attribute
// oak (tiredness + hunger, no thirst), both with a zero loiter offset so each
// pin lands on the object's anchor tile. The returned actor is a shared VA parked
// ON the well pin, red on thirst (13 ≥ 12) with no dwell credits — the trapped
// shape from the ticket. Callers mutate the actor/objects to exercise each guard.
func rearmTestWorld() (*World, *Actor, *VillageObject) {
	zero := 0
	// The well mirrors the LIVE post-LLM-254 two-row shape: the infinite
	// in-place drink row PLUS a finite yield-only water-pail row. The pail row
	// makes the object an IsFiniteGatherableSource — exactly the shape that
	// neutered the LLM-281 re-arm on the real Well until the LLM-87 carve-out
	// went row-aware (LLM-288). Keep both rows so that regression stays caught.
	pailStock := 20
	pailMax := 20
	pailPeriod := 6
	well := &VillageObject{
		ID: "well", DisplayName: "Well", AssetID: "well-stone", CurrentState: "default",
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		Pos: WorldPos{X: 100, Y: 100},
		Refreshes: []*ObjectRefresh{
			{
				Attribute:          "thirst",
				Amount:             -8, // arrival burst
				DwellDelta:         intptr(-2),
				DwellPeriodMinutes: intptr(30),
			},
			{
				Amount:             0, // yield-only water-pail forage row (LLM-254)
				AvailableQuantity:  &pailStock,
				MaxQuantity:        &pailMax,
				RefreshMode:        RefreshModePeriodic,
				RefreshPeriodHours: &pailPeriod,
				GatherItem:         "water",
			},
		},
	}
	oak := &VillageObject{
		ID: "oak", DisplayName: "Oak", AssetID: "tree-oak", CurrentState: "default",
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		Pos: WorldPos{X: 500, Y: 500},
		Refreshes: []*ObjectRefresh{
			{Attribute: "tiredness", Amount: -8, DwellDelta: intptr(-1), DwellPeriodMinutes: intptr(20)},
			{Attribute: "hunger", Amount: -4, DwellDelta: intptr(-1), DwellPeriodMinutes: intptr(20)},
		},
	}
	actor := &Actor{
		ID:       "moses",
		Kind:     KindNPCShared,
		LLMAgent: "salem-vendor",
		Needs:    map[NeedKey]int{"hunger": 5, "thirst": 13, "tiredness": 5},
		Pos:      well.Pos.Tile(), // standing on the well pin (Chebyshev 0)
	}
	w := &World{
		Settings: WorldSettings{Location: time.UTC, MaxWarrantsPerActor: 16},
		Actors:   map[ActorID]*Actor{actor.ID: actor},
		VillageObjects: map[VillageObjectID]*VillageObject{
			well.ID: well, oak.ID: oak,
		},
		Assets: map[AssetID]*Asset{
			"well-stone": {ID: "well-stone"},
			"tree-oak":   {ID: "tree-oak"},
		},
	}
	return w, actor, well
}

func thirstCreditFor(actor *Actor, objID VillageObjectID) (*DwellCredit, bool) {
	c, ok := actor.DwellCredits[DwellCreditKey{ObjectID: objID, Attribute: "thirst", Source: DwellSourceObject}]
	return c, ok
}

// TestDwellRearm_ParkedRedCreditlessActor_BurstAndCredit: the core repair. An
// actor parked on the well pin, red on thirst, with NO prior arrival (no credit)
// gets the burst applied (thirst -8) AND an open-ended dwell credit stamped —
// identical to walking up and drinking.
func TestDwellRearm_ParkedRedCreditlessActor_BurstAndCredit(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	now := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 5 {
		t.Errorf("thirst = %d, want 5 (13 - 8 arrival burst)", got)
	}
	c, ok := thirstCreditFor(actor, "well")
	if !ok {
		t.Fatal("no thirst dwell credit stamped after re-arm")
	}
	if !c.LastCreditedAt.Equal(now) {
		t.Errorf("credit LastCreditedAt = %v, want %v", c.LastCreditedAt, now)
	}
	if c.DwellDelta != -2 || c.DwellPeriodMinutes != 30 {
		t.Errorf("credit dwell config = (%d, %d), want (-2, 30)", c.DwellDelta, c.DwellPeriodMinutes)
	}
}

// TestDwellRearm_MixedSource (LLM-288): a MIXED source — the rearm well plus a
// finite gatherable eat+pick hunger row (a bush row) — re-arms need-specifically
// and never auto-draws the bush row. Red on hunger alone: no re-arm (the bush
// row is gather->consume territory, LLM-87). Red on thirst: the burst fires
// through the drink row, hunger stays put, and the bush stock is untouched
// (the row-level NPC filter in applyObjectRefreshEffect).
func TestDwellRearm_MixedSource(t *testing.T) {
	addBushRow := func(well *VillageObject) {
		stock := 2
		max := 4
		period := 6
		well.Refreshes = append(well.Refreshes, &ObjectRefresh{
			Attribute:          "hunger",
			Amount:             -8, // eat+pick: a REAL bush row, not yield-only
			AvailableQuantity:  &stock,
			MaxQuantity:        &max,
			RefreshMode:        RefreshModeContinuous,
			RefreshPeriodHours: &period,
			GatherItem:         "berries",
		})
	}
	now := time.Unix(1_700_000_000, 0).UTC()

	t.Run("red_hunger_alone_no_rearm", func(t *testing.T) {
		w, actor, well := rearmTestWorld()
		addBushRow(well)
		actor.Needs["thirst"] = 5  // under the 12 red-line
		actor.Needs["hunger"] = 20 // red — but only the bush row eases hunger here
		if _, err := ApplyDwellTick(now).Fn(w); err != nil {
			t.Fatalf("ApplyDwellTick: %v", err)
		}
		if got := actor.Needs["hunger"]; got != 20 {
			t.Errorf("hunger = %d, want 20 (bush row must not re-arm for an NPC)", got)
		}
		if got := *well.Refreshes[len(well.Refreshes)-1].AvailableQuantity; got != 2 {
			t.Errorf("bush stock = %d, want 2 (untouched)", got)
		}
	})

	t.Run("red_thirst_drinks_without_drawing_bush", func(t *testing.T) {
		// Thirst red (13, the rearmTestWorld default), hunger sub-red (5): the
		// actionable-red-need pick lands on thirst, the gate passes through the
		// drink row, and the burst must not touch the bush row or its stock.
		// (With BOTH red, hunger is passed over — the bush row is gather
		// territory — and thirst is drunk; see TestDwellRearm_PicksARedNeedTheSourceEases.)
		w, actor, well := rearmTestWorld()
		addBushRow(well)
		if _, err := ApplyDwellTick(now).Fn(w); err != nil {
			t.Fatalf("ApplyDwellTick: %v", err)
		}
		if got := actor.Needs["thirst"]; got != 5 {
			t.Errorf("thirst = %d, want 5 (13 - 8 burst through the drink row)", got)
		}
		if got := actor.Needs["hunger"]; got != 5 {
			t.Errorf("hunger = %d, want 5 (bush row must not ride the thirst burst)", got)
		}
		if got := *well.Refreshes[len(well.Refreshes)-1].AvailableQuantity; got != 2 {
			t.Errorf("bush stock = %d, want 2 (untouched)", got)
		}
	})
}

// TestDwellRearm_ThenDripsToFloor: after the re-arm burst, the open-ended credit
// drains the actor on subsequent ripe ticks until floor-hit clears and deletes
// it — the "drains over time with no prior arrival" coverage the ticket asks for.
func TestDwellRearm_ThenDripsToFloor(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	t0 := time.Unix(1_700_000_000, 0).UTC()

	// t0: burst 13 -> 5, credit stamped (LastCreditedAt = t0).
	if _, err := ApplyDwellTick(t0).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 5 {
		t.Fatalf("after burst thirst = %d, want 5", got)
	}

	// The credit drips -2 every 30 min; walk it down past the floor.
	for i, step := range []struct {
		at        time.Duration
		wantValue int
	}{
		{30 * time.Minute, 3}, // 5 -> 3
		{60 * time.Minute, 1}, // 3 -> 1
		{90 * time.Minute, 0}, // 1 -> 0 (floor-hit terminates the credit)
	} {
		if _, err := ApplyDwellTick(t0.Add(step.at)).Fn(w); err != nil {
			t.Fatalf("ApplyDwellTick step %d: %v", i, err)
		}
		if got := actor.Needs["thirst"]; got != step.wantValue {
			t.Errorf("step %d (t0+%s): thirst = %d, want %d", i, step.at, got, step.wantValue)
		}
	}
	if _, ok := thirstCreditFor(actor, "well"); ok {
		t.Error("thirst credit should be deleted after floor-hit termination")
	}
}

// TestDwellRearm_NoRearmWhileMoving: a mover is passing through, not dwelling —
// it must not re-drink (it will arrive properly when its move completes).
func TestDwellRearm_NoRearmWhileMoving(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	actor.MoveIntent = &MoveIntent{}
	now := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 13 {
		t.Errorf("thirst = %d, want 13 (a mover must not re-drink)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); ok {
		t.Error("a mover must not be granted a dwell credit")
	}
}

// TestDwellRearm_NoRearmWhileBusyAtSource: an in-flight SourceActivity (the ~3s
// drink window) stamps the credit itself on completion — re-arming here would
// double the burst, so it must be skipped while busy.
func TestDwellRearm_NoRearmWhileBusyAtSource(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	now := time.Unix(1_700_000_000, 0).UTC()
	actor.SourceActivity = &SourceActivity{
		Kind: SourceActivityRefresh, ObjectID: "well",
		StartedAt: now, Until: now.Add(3 * time.Second),
	}

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 13 {
		t.Errorf("thirst = %d, want 13 (must not re-drink while busy at the source)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); ok {
		t.Error("must not stamp a credit while a drink window is already in flight")
	}
}

// TestDwellRearm_NoRearmWhenNotRed: thirst below its red threshold is not a
// pressing need — no re-drink (matches the warrant predicate the re-arm shares).
func TestDwellRearm_NoRearmWhenNotRed(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	actor.Needs["thirst"] = 11 // below the 12 red threshold
	now := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 11 {
		t.Errorf("thirst = %d, want 11 (not red → no re-drink)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); ok {
		t.Error("must not re-arm a below-threshold need")
	}
}

// TestDwellRearm_NoRearmAtWrongSource: red on thirst but parked at the oak (which
// eases tiredness + hunger, not thirst). The actor should walk to a well
// (move_to is not no-op'd there), so there is no trap — no re-drink, and the oak
// must not drop thirst.
func TestDwellRearm_NoRearmAtWrongSource(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	oak := w.VillageObjects["oak"]
	actor.Pos = oak.Pos.Tile() // stand at the oak, still red on thirst

	now := time.Unix(1_700_000_000, 0).UTC()
	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 13 {
		t.Errorf("thirst = %d, want 13 (the oak does not quench thirst)", got)
	}
	if _, ok := thirstCreditFor(actor, "oak"); ok {
		t.Error("must not stamp a thirst credit at a source that does not ease thirst")
	}
}

// TestDwellRearm_LiveCreditSuppressesWarrantWhileStillRed: the headline symptom.
// A very thirsty (22) parked actor is still RED after the -8 burst (14 ≥ 12), but
// the freshly-stamped credit makes actorActionableRedNeed skip thirst — so the
// need_threshold warrant that fired every few seconds ("Moses sits at the
// fountain") is silenced by the credit itself, not merely by the value dropping.
func TestDwellRearm_LiveCreditSuppressesWarrantWhileStillRed(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	actor.Needs["thirst"] = 22 // stays red (>= 12) even after the -8 burst
	now := time.Unix(1_700_000_000, 0).UTC()
	nowMinute := localMinuteOfDay(w, now)

	if _, ok := actorActionableRedNeed(w, actor, now, nowMinute); !ok {
		t.Fatal("precondition: a red, credit-less actor should be warrant-actionable before the tick")
	}
	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 14 {
		t.Fatalf("thirst = %d, want 14 (22 - 8 burst, still red)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); !ok {
		t.Fatal("expected a live thirst credit after re-arm")
	}
	if need, ok := actorActionableRedNeed(w, actor, now, nowMinute); ok {
		t.Errorf("actor still warrant-actionable on %q after re-arm — the live credit must suppress it", need)
	}
}

// TestDwellRearm_NoRearmAtOtherOwnedSource: a source owned by someone else is
// off-limits (LLM-50 D2) — mirror the arrival owner-gate, no free drink.
func TestDwellRearm_NoRearmAtOtherOwnedSource(t *testing.T) {
	w, actor, well := rearmTestWorld()
	well.OwnerActorID = "someone-else"
	now := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 13 {
		t.Errorf("thirst = %d, want 13 (no drink at another's source)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); ok {
		t.Error("must not re-drink at a source owned by someone else")
	}
}

// TestDwellRearm_NoReburstWhenStaleCreditHeld: the explicit credit-less guard
// (code_review LLM-281). A dwell period longer than the 60-min needs-tick
// freshness window means a ripe-but-stale credit is NOT skipped by
// actorActionableRedNeed, so without the guard rearmDwellAtSource would re-apply
// the arrival burst on top of the scheduled drip. With the guard the already-held
// credit just drips normally.
func TestDwellRearm_NoReburstWhenStaleCreditHeld(t *testing.T) {
	w, actor, well := rearmTestWorld()
	well.Refreshes[0].DwellPeriodMinutes = intptr(90) // > 60-min freshness window
	now := time.Unix(1_700_000_000, 0).UTC()
	actor.DwellCredits = map[DwellCreditKey]*DwellCredit{
		{ObjectID: "well", Attribute: "thirst", Source: DwellSourceObject}: {
			ObjectID: "well", Attribute: "thirst", Source: DwellSourceObject,
			LastCreditedAt: now.Add(-90 * time.Minute), DwellDelta: -1, DwellPeriodMinutes: 90,
		},
	}

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	// Scheduled drip only: 13 - 1 = 12. A spurious re-burst would give 13 - 8 = 5.
	if got := actor.Needs["thirst"]; got != 12 {
		t.Errorf("thirst = %d, want 12 (drip only; a re-burst of the -8 arrival amount would give 5)", got)
	}
	c, ok := thirstCreditFor(actor, "well")
	if !ok {
		t.Fatal("the held credit should survive")
	}
	if !c.LastCreditedAt.Equal(now) {
		t.Errorf("credit LastCreditedAt = %v, want %v (advanced one period by the drip)", c.LastCreditedAt, now)
	}
}

// TestDwellRearm_NoRearmAtDepletedFiniteSource: a depleted finite row gives
// nothing on arrival (applyObjectRefreshEffect skips it), so the re-drink must
// mirror that — no burst and no zero-stock credit.
func TestDwellRearm_NoRearmAtDepletedFiniteSource(t *testing.T) {
	w, actor, well := rearmTestWorld()
	well.Refreshes[0].AvailableQuantity = intptr(0) // dry
	well.Refreshes[0].MaxQuantity = intptr(5)
	well.Refreshes[0].RefreshMode = RefreshModeContinuous
	well.Refreshes[0].RefreshPeriodHours = intptr(24)
	now := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 13 {
		t.Errorf("thirst = %d, want 13 (a dry well gives nothing)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); ok {
		t.Error("must not stamp a credit at a depleted source")
	}
}

// TestDwellRearm_PicksARedNeedTheSourceEases (LLM-1048): a mender on the well
// pin red on hunger AND thirst. Hunger comes first in Needs order and a well
// has no hunger row; the re-drink must pass over hunger and drink for thirst,
// not give up (Constance Scott stood at the town well for 7.5 hours this way).
func TestDwellRearm_PicksARedNeedTheSourceEases(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	actor.Needs["hunger"] = 20 // red (>= 18), and first in Needs order
	now := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 5 {
		t.Errorf("thirst = %d, want 5 (13 - 8: the well eases thirst though hunger is the first red need)", got)
	}
	if got := actor.Needs["hunger"]; got != 20 {
		t.Errorf("hunger = %d, want 20 (a well eases no hunger)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); !ok {
		t.Error("no thirst dwell credit stamped after the re-drink")
	}
}

// makeBurstOnly strips the dwell off the well's drink row, leaving the mill
// well's live shape: thirst -8 on arrival and no dwell (LLM-1048).
func makeBurstOnly(well *VillageObject) {
	well.Refreshes[0].DwellDelta = nil
	well.Refreshes[0].DwellPeriodMinutes = nil
}

// TestDwellRearm_BurstOnlyRow (LLM-1048): at a well whose drink row has no
// dwell, a red, parked actor still re-drinks — the burst applies, and no credit
// is stamped (there is no drip to arm). With no credit to stop it, the next
// burst waits rearmBurstMinGap: a still-red actor is not re-burst on the next
// minute's tick, and is once the gap has passed.
func TestDwellRearm_BurstOnlyRow(t *testing.T) {
	w, actor, well := rearmTestWorld()
	makeBurstOnly(well)
	actor.Needs["thirst"] = 24 // stays red (>= 12) after one -8 burst
	t0 := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(t0).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 16 {
		t.Fatalf("thirst = %d after the first tick, want 16 (24 - 8 burst)", got)
	}
	if _, ok := thirstCreditFor(actor, "well"); ok {
		t.Error("a burst-only row must not stamp a dwell credit")
	}

	// Still red one minute later: the gap holds the next burst back.
	if _, err := ApplyDwellTick(t0.Add(time.Minute)).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0+1m: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 16 {
		t.Errorf("thirst = %d one minute later, want 16 (no second burst inside rearmBurstMinGap)", got)
	}

	// Once the gap has passed, the still-red actor drinks again.
	if _, err := ApplyDwellTick(t0.Add(rearmBurstMinGap)).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0+gap: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 8 {
		t.Errorf("thirst = %d after the gap, want 8 (16 - 8 second burst)", got)
	}
}

// TestDwellRearm_BurstOnlyRowWithHungerRed (LLM-1048): Lewis Walker's shape —
// the mill well's burst-only thirst row, and hunger red too. Both gates that
// trapped him (first red need only, dwell rows only) must pass.
func TestDwellRearm_BurstOnlyRowWithHungerRed(t *testing.T) {
	w, actor, well := rearmTestWorld()
	makeBurstOnly(well)
	actor.Needs["hunger"] = 20
	now := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 5 {
		t.Errorf("thirst = %d, want 5 (13 - 8 burst at the burst-only well)", got)
	}
}

// TestDwellRearm_BurstOnlyNeverGrazesABush (LLM-1048): a bush row (finite +
// gatherable) carries no dwell, but it is not a burst-only row the re-drink may
// apply — for a PC either. A red PC parked at a bush is not grazed by the
// re-arm; the arrival path (LLM-55) is what eats a bush for a PC.
func TestDwellRearm_BurstOnlyNeverGrazesABush(t *testing.T) {
	w, actor, _ := rearmTestWorld()
	zero := 0
	stock, max, period := 4, 4, 6
	bush := &VillageObject{
		ID: "bush", DisplayName: "Raspberry Bush", AssetID: "tree-oak", CurrentState: "default",
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		Pos: WorldPos{X: 900, Y: 900},
		Refreshes: []*ObjectRefresh{{
			Attribute: "hunger", Amount: -2, AvailableQuantity: &stock, MaxQuantity: &max,
			RefreshMode: RefreshModeContinuous, RefreshPeriodHours: &period, GatherItem: "raspberries",
		}},
	}
	w.VillageObjects[bush.ID] = bush
	actor.Kind = KindPC
	actor.Pos = bush.Pos.Tile()
	actor.Needs = map[NeedKey]int{"hunger": 20}
	now := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(now).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick: %v", err)
	}
	if got := actor.Needs["hunger"]; got != 20 {
		t.Errorf("hunger = %d, want 20 (the re-arm must not graze a bush)", got)
	}
	if stock != 4 {
		t.Errorf("bush stock = %d, want 4 (untouched)", stock)
	}
}

// TestDwellRearm_AppliesOnlyTheChosenNeedsRows (LLM-1048, code_review): the
// re-drink checks one need's credit, gap and rows, so it must apply only that
// need's rows — not the whole object's, as an arrival does.
func TestDwellRearm_AppliesOnlyTheChosenNeedsRows(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()

	t.Run("two_burst_only_rows_each_burst_once", func(t *testing.T) {
		// A source with burst-only hunger and thirst rows, both needs red. Tick 1
		// eats for hunger (first in Needs order) only, and hunger stays red (24 - 4
		// = 20, red at 18). Tick 2, inside hunger's gap, passes over the still-red
		// hunger and drinks for thirst only — hunger must not be re-burst.
		w, actor, well := rearmTestWorld()
		makeBurstOnly(well)
		well.Refreshes = append(well.Refreshes, &ObjectRefresh{Attribute: "hunger", Amount: -4})
		actor.Needs["hunger"] = 24
		actor.Needs["thirst"] = 22
		if _, err := ApplyDwellTick(now).Fn(w); err != nil {
			t.Fatalf("ApplyDwellTick t0: %v", err)
		}
		if h, th := actor.Needs["hunger"], actor.Needs["thirst"]; h != 20 || th != 22 {
			t.Fatalf("after tick 1 hunger, thirst = %d, %d; want 20, 22 (hunger row only)", h, th)
		}
		if _, err := ApplyDwellTick(now.Add(time.Minute)).Fn(w); err != nil {
			t.Fatalf("ApplyDwellTick t0+1m: %v", err)
		}
		if h, th := actor.Needs["hunger"], actor.Needs["thirst"]; h != 20 || th != 14 {
			t.Errorf("after tick 2 hunger, thirst = %d, %d; want 20, 14 (red hunger waits for its gap; thirst row only)", h, th)
		}
	})

	t.Run("dwell_branch_skips_same_need_sibling_rows", func(t *testing.T) {
		// A PC red on thirst at a source with the well's dwell thirst row, a
		// burst-only thirst row, and a finite gatherable thirst row (a bush row).
		// The re-drink takes the dwell branch: only the dwell row applies — the
		// burst-only sibling would skip its gap, and the bush row's stock must stay.
		w, actor, well := rearmTestWorld()
		stock, max, period := 3, 4, 6
		well.Refreshes = append(well.Refreshes,
			&ObjectRefresh{Attribute: "thirst", Amount: -3},
			&ObjectRefresh{
				Attribute: "thirst", Amount: -2, AvailableQuantity: &stock, MaxQuantity: &max,
				RefreshMode: RefreshModeContinuous, RefreshPeriodHours: &period, GatherItem: "berries",
			},
		)
		actor.Kind = KindPC
		actor.Needs["thirst"] = 20
		if _, err := ApplyDwellTick(now).Fn(w); err != nil {
			t.Fatalf("ApplyDwellTick: %v", err)
		}
		if got := actor.Needs["thirst"]; got != 12 {
			t.Errorf("thirst = %d, want 12 (20 - 8 from the dwell row alone)", got)
		}
		if stock != 3 {
			t.Errorf("bush stock = %d, want 3 (the same-need bush row must not be drawn)", stock)
		}
		if _, ok := thirstCreditFor(actor, "well"); !ok {
			t.Error("no thirst credit stamped by the dwell row")
		}
	})

	t.Run("held_credit_is_not_reburst", func(t *testing.T) {
		// The oak eases tiredness and hunger, both with dwell. A tiredness credit
		// is held (stale, so tiredness still counts as red); hunger is red with no
		// credit. The re-drink for hunger must leave tiredness and its credit be.
		w, actor, _ := rearmTestWorld()
		oak := w.VillageObjects["oak"]
		actor.Pos = oak.Pos.Tile()
		actor.Needs = map[NeedKey]int{"hunger": 20, "thirst": 0, "tiredness": 22}
		key := DwellCreditKey{ObjectID: "oak", Attribute: "tiredness", Source: DwellSourceObject}
		stamped := now.Add(-2 * time.Hour)
		actor.DwellCredits = map[DwellCreditKey]*DwellCredit{
			key: {ObjectID: "oak", Attribute: "tiredness", Source: DwellSourceObject,
				LastCreditedAt: stamped, DwellDelta: -1, DwellPeriodMinutes: 240},
		}
		if _, err := ApplyDwellTick(now).Fn(w); err != nil {
			t.Fatalf("ApplyDwellTick: %v", err)
		}
		if got := actor.Needs["hunger"]; got != 16 {
			t.Errorf("hunger = %d, want 16 (20 - 4 oak burst)", got)
		}
		if got := actor.Needs["tiredness"]; got != 22 {
			t.Errorf("tiredness = %d, want 22 (not re-burst; its credit is held)", got)
		}
		if c := actor.DwellCredits[key]; c == nil || !c.LastCreditedAt.Equal(stamped) {
			t.Errorf("tiredness credit = %+v, want it untouched (LastCreditedAt %v)", c, stamped)
		}
	})

	t.Run("pc_at_mixed_well_keeps_bush_stock", func(t *testing.T) {
		// A PC red on thirst at a well that also carries a bush row: the re-drink
		// for thirst must not draw the bush row (a PC's arrival would; the
		// re-arm is only for the need it chose).
		w, actor, well := rearmTestWorld()
		stock, max, period := 3, 4, 6
		well.Refreshes = append(well.Refreshes, &ObjectRefresh{
			Attribute: "hunger", Amount: -2, AvailableQuantity: &stock, MaxQuantity: &max,
			RefreshMode: RefreshModeContinuous, RefreshPeriodHours: &period, GatherItem: "raspberries",
		})
		actor.Kind = KindPC
		if _, err := ApplyDwellTick(now).Fn(w); err != nil {
			t.Fatalf("ApplyDwellTick: %v", err)
		}
		if got := actor.Needs["thirst"]; got != 5 {
			t.Errorf("thirst = %d, want 5 (13 - 8)", got)
		}
		if stock != 3 || actor.Needs["hunger"] != 5 {
			t.Errorf("bush stock = %d, hunger = %d; want 3, 5 (bush row untouched)", stock, actor.Needs["hunger"])
		}
	})
}

// TestDwellRearm_BurstGapIsPerSource (LLM-1048): the gap is kept per (source,
// need), so a burst at one burst-only well does not hold back a burst at
// another. Old entries are pruned when a new one is written.
func TestDwellRearm_BurstGapIsPerSource(t *testing.T) {
	w, actor, well := rearmTestWorld()
	makeBurstOnly(well)
	zero := 0
	second := &VillageObject{
		ID: "well2", DisplayName: "Well", AssetID: "well-stone", CurrentState: "default",
		LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		Pos:       WorldPos{X: 900, Y: 900},
		Refreshes: []*ObjectRefresh{{Attribute: "thirst", Amount: -8}},
	}
	w.VillageObjects[second.ID] = second
	actor.Needs["thirst"] = 24
	t0 := time.Unix(1_700_000_000, 0).UTC()

	if _, err := ApplyDwellTick(t0).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0: %v", err)
	}
	actor.Pos = second.Pos.Tile()
	if _, err := ApplyDwellTick(t0.Add(time.Minute)).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick t0+1m: %v", err)
	}
	if got := actor.Needs["thirst"]; got != 8 {
		t.Errorf("thirst = %d, want 8 (24 - 8 at well, then - 8 at well2)", got)
	}
	if n := len(actor.rearmBursts); n != 2 {
		t.Errorf("rearmBursts holds %d entries, want 2 (both bursts are inside the gap)", n)
	}
	actor.Needs["thirst"] = 24
	if _, err := ApplyDwellTick(t0.Add(time.Minute + rearmBurstMinGap)).Fn(w); err != nil {
		t.Fatalf("ApplyDwellTick after the gap: %v", err)
	}
	if n := len(actor.rearmBursts); n != 1 {
		t.Errorf("rearmBursts holds %d entries after the gap, want 1 (the stale entry is pruned)", n)
	}
}

// TestSourceDwellStarted (LLM-1569): a drink that leaves some thirst says the
// drinker goes on drinking at the well, and the credit's end says they are done.
// A drink that quenches them stamps no credit and says nothing.
func TestSourceDwellStarted(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	for _, tc := range []struct {
		thirst int
		want   int
	}{{13, 1}, {8, 0}} {
		w, actor, well := rearmTestWorld()
		var started []SourceDwellStarted
		var ended []DwellEnded
		w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
			switch e := evt.(type) {
			case *SourceDwellStarted:
				started = append(started, *e)
			case *DwellEnded:
				ended = append(ended, *e)
			}
		}))
		actor.Needs["thirst"] = tc.thirst
		applyObjectRefreshEffect(w, actor.ID, well.ID, well, now)
		if len(started) != tc.want {
			t.Fatalf("thirst %d: %d starts, want %d", tc.thirst, len(started), tc.want)
		}
		if tc.want == 0 {
			continue
		}
		if e := started[0]; e.ActorID != actor.ID || e.ObjectID != well.ID || e.Attribute != "thirst" || !e.At.Equal(now) {
			t.Errorf("start = %+v", e)
		}
		// 5 left, 2 off every 30 minutes: done at the third.
		for i := 1; i <= 3; i++ {
			if _, err := ApplyDwellTick(now.Add(time.Duration(i) * 30 * time.Minute)).Fn(w); err != nil {
				t.Fatal(err)
			}
		}
		if len(started) != 1 || len(ended) != 1 || ended[0].Reason != DwellEndFloorHit || ended[0].Source != DwellSourceObject {
			t.Errorf("after the drip: %d starts, ends %+v; want one start and one floor-hit end", len(started), ended)
		}
	}
}
