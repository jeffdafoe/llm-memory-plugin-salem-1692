package sim

import (
	"strings"
	"testing"
	"time"
)

// tavern_party_hire_internal_test.go — LLM-1351: no guest of the Tavern party takes
// work for pay until it is over.

var partyHireNow = time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)

// partyHireRoom is partyRoom with Josiah Thorne there too, who keeps a store and is no
// guest. Lewis (a guest) and Anne (here of her own accord) take work for pay.
func partyHireRoom() *World {
	w := partyRoom(partyHireNow)
	josiah := &Actor{ID: "josiah", Kind: KindNPCStateful, WorkStructureID: "store", CurrentHuddleID: "hud"}
	w.Actors["josiah"] = josiah
	placeInside(w, "tavern", "josiah")
	w.Huddles["hud"].Members["josiah"] = struct{}{}
	for id, name := range map[ActorID]string{"john": "John Ellis", "lewis": "Lewis Walker", "anne": "Anne Walker", "moses": "Moses James", "jeff": "Jeff", "josiah": "Josiah Thorne"} {
		w.Actors[id].DisplayName = name
		w.Actors[id].Coins = 50
	}
	w.Actors["lewis"].Attributes[AttrWorker] = nil
	w.Actors["anne"].Attributes = map[string][]byte{AttrWorker: nil}
	delete(w.party.Guests, "anne")
	w.Scenes = map[SceneID]*Scene{"sc": {ID: "sc", OriginAt: partyHireNow, Bound: NewUnboundedBound(), Huddles: map[HuddleID]struct{}{"hud": {}}}}
	w.LaborLedger = map[LaborID]*LaborOffer{}
	RebuildIndicesForTest(w)
	return w
}

func offerPartyJob(w *World, employer ActorID, worker string) (LaborOfferResult, error) {
	res, err := OfferWork(employer, worker, 10, nil, 240, partyHireNow).Fn(w)
	if err != nil {
		return LaborOfferResult{}, err
	}
	return res.(LaborOfferResult), nil
}

func wantPartyRefusal(t *testing.T, what string, err error, names string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "party") || !strings.Contains(err.Error(), names) || !strings.Contains(err.Error(), "next_opening") {
		t.Errorf("%s: err = %v, want a refusal that names the party and next_opening, and says %q", what, err, names)
	}
}

// Who can be hired while the party lasts, and that it is over for work when it is over.
func TestPartyGuestCannotBeHired(t *testing.T) {
	// Lewis and Josiah in a conversation of their own out on the road.
	outside := func(w *World) {
		for _, id := range []ActorID{"lewis", "josiah"} {
			delete(w.Huddles["hud"].Members, id)
			w.Actors[id].InsideStructureID, w.Actors[id].CurrentHuddleID = "", "road"
		}
		w.Huddles["road"] = &Huddle{ID: "road", Members: map[ActorID]struct{}{"lewis": {}, "josiah": {}}}
		w.Scenes["road"] = &Scene{ID: "road", OriginAt: partyHireNow, Bound: NewUnboundedBound(), Huddles: map[HuddleID]struct{}{"road": {}}}
		RebuildIndicesForTest(w)
	}
	for _, tc := range []struct {
		name     string
		change   func(w *World)
		employer ActorID
		worker   string
		refused  bool
	}{
		{"a guest", func(*World) {}, "josiah", "Lewis Walker", true},
		{"a guest still on his way", func(w *World) {
			outside(w)
			w.Actors["lewis"].MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("tavern")}
			tendTavernParty(w, partyHireNow)
		}, "josiah", "Lewis Walker", true},
		{"a guest, for work in the Tavern itself", func(*World) {}, "john", "Lewis Walker", true},
		{"a villager in the room who was not called", func(*World) {}, "josiah", "Anne Walker", false},
		// The party lets go of him on its next tick, within two seconds.
		{"a guest who has just gone out", outside, "josiah", "Lewis Walker", true},
		{"a guest who has gone", func(w *World) {
			outside(w)
			tendTavernParty(w, partyHireNow)
		}, "josiah", "Lewis Walker", false},
		{"the party is over", func(w *World) { endTavernParty(w, partyHireNow) }, "josiah", "Lewis Walker", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := partyHireRoom()
			tc.change(w)
			_, err := offerPartyJob(w, tc.employer, tc.worker)
			if !tc.refused {
				if err != nil {
					t.Fatalf("OfferWork: %v", err)
				}
				return
			}
			wantPartyRefusal(t, "OfferWork", err, tc.worker)
			if len(w.LaborLedger) != 0 {
				t.Errorf("the refused offer is in the ledger: %+v", w.LaborLedger)
			}
		})
	}
}

// TestPartyGuestPromisesWorkForTheMorning — LLM-1352: the deal that Josiah and Lewis wanted
// on 16 December. It can be struck at the party by either side, and Lewis stays there.
func TestPartyGuestPromisesWorkForTheMorning(t *testing.T) {
	for _, byOwner := range []bool{true, false} {
		w := partyHireRoom()
		w.Settings.Location = time.UTC
		opens, closes := 9*60, 21*60
		w.Actors["josiah"].ScheduleStartMin, w.Actors["josiah"].ScheduleEndMin = &opens, &closes
		offer, answerer := OfferWorkStarting("josiah", "Lewis Walker", 10, nil, 240, LaborStartNextOpening, partyHireNow), ActorID("lewis")
		if !byOwner {
			offer, answerer = SolicitWorkStarting("lewis", "Josiah Thorne", 10, nil, 240, LaborStartNextOpening, partyHireNow), "josiah"
		}
		if _, err := offer.Fn(w); err != nil {
			t.Fatalf("byOwner=%v: offer: %v", byOwner, err)
		}
		var o *LaborOffer
		for _, x := range w.LaborLedger {
			o = x
		}
		if _, err := AcceptWork(answerer, o.ID, partyHireNow).Fn(w); err != nil {
			t.Fatalf("byOwner=%v: accept: %v", byOwner, err)
		}
		tendTavernParty(w, partyHireNow)
		lewis := w.Actors["lewis"]
		if o.State != LaborStateBooked || lewis.MoveIntent != nil || lewis.CurrentHuddleID != "hud" || partyPlace(w, "lewis") == "" {
			t.Errorf("byOwner=%v: offer %s, walking %v, conversation %q, at the party %v; want booked and Lewis where he was",
				byOwner, o.State, lewis.MoveIntent != nil, lewis.CurrentHuddleID, partyPlace(w, "lewis") != "")
		}
	}
}

// The other direction: a guest does not ask for work either.
func TestPartyGuestCannotAskForWork(t *testing.T) {
	w := partyHireRoom()
	ask := SolicitWork("lewis", "Josiah Thorne", 10, nil, 240, partyHireNow)
	_, err := ask.Fn(w)
	wantPartyRefusal(t, "SolicitWork", err, "you are")
	if len(w.LaborLedger) != 0 {
		t.Errorf("the refused offer is in the ledger: %+v", w.LaborLedger)
	}
	endTavernParty(w, partyHireNow)
	if _, err := ask.Fn(w); err != nil {
		t.Errorf("after the party: %v", err)
	}
}

// An offer on the table when the worker became a guest is not taken up while the party
// lasts, by whichever side owes the answer. It is not spent either: it can be answered
// if the party is over before the offer runs out, and declined at any time.
func TestPartyGuestsStandingOffer(t *testing.T) {
	for _, tc := range []struct {
		name      string
		offer     func(w *World) error
		responder ActorID
		says      string
	}{
		{"offered to him", func(w *World) error {
			_, err := offerPartyJob(w, "josiah", "Lewis Walker")
			return err
		}, "lewis", "you are"},
		{"asked for by him", func(w *World) error {
			_, err := SolicitWork("lewis", "Josiah Thorne", 10, nil, 240, partyHireNow).Fn(w)
			return err
		}, "josiah", "Lewis Walker"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			standing := func() (*World, *LaborOffer) {
				w := partyHireRoom()
				party := w.party
				w.party = nil
				if err := tc.offer(w); err != nil {
					t.Fatalf("before the party: %v", err)
				}
				w.party = party
				for _, o := range w.LaborLedger {
					return w, o
				}
				t.Fatal("no offer stands")
				return nil, nil
			}
			w, o := standing()
			_, err := AcceptWork(tc.responder, o.ID, partyHireNow).Fn(w)
			wantPartyRefusal(t, "AcceptWork", err, tc.says)
			lewis := w.Actors["lewis"]
			if o.State != LaborStatePending || lewis.MoveIntent != nil || lewis.CurrentHuddleID != "hud" || partyPlace(w, "lewis") == "" {
				t.Errorf("offer %s, Lewis walking %v in conversation %q: want the offer pending and Lewis at the party", o.State, lewis.MoveIntent != nil, lewis.CurrentHuddleID)
			}
			// The very offer that was refused is good again when the party is over.
			endTavernParty(w, partyHireNow)
			if _, err := AcceptWork(tc.responder, o.ID, partyHireNow).Fn(w); err != nil || o.State != LaborStateEnRoute {
				t.Errorf("after the party: %v, offer %s, want en route", err, o.State)
			}

			w, o = standing()
			if _, err := DeclineWork(tc.responder, o.ID, partyHireNow).Fn(w); err != nil || o.State != LaborStateDeclined {
				t.Errorf("DeclineWork: %v, offer %s", err, o.State)
			}

			// Called from elsewhere, he is out of the conversation the offer was made in.
			w, o = standing()
			lewis = w.Actors["lewis"]
			walk := &MoveIntent{Destination: NewStructureEnterDestination("tavern")}
			lewis.InsideStructureID, lewis.CurrentHuddleID, lewis.MoveIntent = "", "", walk
			_, err = AcceptWork(tc.responder, o.ID, partyHireNow).Fn(w)
			wantPartyRefusal(t, "AcceptWork on the way there", err, tc.says)
			if o.State != LaborStatePending || lewis.MoveIntent != walk {
				t.Errorf("on the way there: offer %s, want pending and his walk as it was", o.State)
			}

			// An offer that has run out is over, party or no party.
			w, o = standing()
			if _, err := AcceptWork(tc.responder, o.ID, o.ExpiresAt).Fn(w); err != nil || o.State != LaborStateExpired {
				t.Errorf("past its time: %v, offer %s, want expired", err, o.State)
			}
		})
	}
}
