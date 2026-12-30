package sim

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// old_signs_internal_test.go — LLM-1638, the rows L11, L12 and C6b: a sign that was set under another
// coordinator leads nowhere, until the owner says that it is the same village.

const oneCoordinator, anotherCoordinator = "wss://one.example.com/link", "wss://another.example.com/link"

func TestASignOfAnotherCoordinator(t *testing.T) {
	const beverly = "https://beverly.example.com"
	at := func(t *testing.T, w *World, coordinator string) {
		t.Helper()
		awayDo(t, w, SetCoordinator(coordinator, false, time.Now()))
	}
	// signed is Salem at the one coordinator, with an open road to Beverly.
	signed := func(t *testing.T) *World {
		t.Helper()
		w := signWorld(t)
		at(t, w, oneCoordinator)
		w.SetVillageList([]ListedVillage{{VillageID: beverlyID, Name: "Beverly", Address: beverly, Online: true}})
		leadTo(t, w, "post1", beverlyID)
		w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "a")}, true)
		tick(t, w)
		return w
	}
	// leaves ends the link and forgets the coordinator.
	leaves := func(t *testing.T, w *World) {
		t.Helper()
		w.SetVillageRoads(nil, false)
		w.SetVillageList(nil)
		at(t, w, "")
	}
	// is looks at the road, at the wishes, and at what the sign says.
	is := func(t *testing.T, w *World, when string, journey error, wished, open bool, name string) {
		t.Helper()
		w.republish()
		if err := w.JourneyTo(beverlyID); !errors.Is(err, journey) || (err == nil) != (journey == nil) {
			t.Errorf("%s: a journey there: %v, want %v", when, err, journey)
		}
		wishes, known := w.SignedVillages()
		if !known || slices.Contains(wishes, beverlyID) != wished {
			t.Errorf("%s: the wishes are %v", when, wishes)
		}
		if v := w.KnownVillages[beverlyID]; v.Open != open || v.NoRoad || v.Name != name || w.VillageObjects["post1"].DisplayName != name+" road" {
			t.Errorf("%s: the sign %q has %+v", when, w.VillageObjects["post1"].DisplayName, v)
		}
	}
	for name, run := range map[string]func(t *testing.T, w *World){
		"it leaves, and comes back to the same one": func(t *testing.T, w *World) {
			leaves(t, w)
			is(t, w, "at once", ErrRoadImpassable, false, true, "Beverly") // people hear of it later
			wait(t, w, RoadNewsDelay+RoadTickInterval)
			is(t, w, "after it left", ErrRoadImpassable, false, false, "Beverly")
			wait(t, w, 48*time.Hour)
			is(t, w, "two days later", ErrRoadImpassable, false, false, "Beverly")
			at(t, w, oneCoordinator)
			is(t, w, "back again, without a link", ErrRoadImpassable, true, false, "Beverly")
			w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "b")}, true)
			wait(t, w, RoadNewsDelay+RoadTickInterval)
			is(t, w, "and linked", nil, true, true, "Beverly")
		},
		"another one has somebody with that id, and a road that nobody asked for": func(t *testing.T, w *World) {
			leaves(t, w)
			at(t, w, anotherCoordinator)
			w.SetVillageList([]ListedVillage{{VillageID: beverlyID, Name: "Danvers", Address: "https://danvers.example.com", Online: true, Wants: true}})
			w.SetVillageRoads([]VillageRoad{road(beverlyID, "Danvers", true, "x")}, true)
			wait(t, w, time.Hour)
			is(t, w, "nobody has said yes", ErrRoadImpassable, false, false, "Beverly")
			c := w.VillageConnections(w.Published(), w.VillageList(), true)
			if len(c) != 1 || c[0].State != ConnectionOldSign || c[0].Name != "Beverly" || c[0].ListedName != "Danvers" || c[0].Address != "https://danvers.example.com" {
				t.Errorf("the owner reads %+v", c)
			}
			// Another village added to the sign, and the sign moved, are no yes.
			w.SetVillageList([]ListedVillage{{VillageID: beverlyID, Name: "Danvers", Address: "https://danvers.example.com"}, {VillageID: ipswichID, Name: "Ipswich"}})
			leadTo(t, w, "post1", beverlyID, ipswichID)
			awayDo(t, w, SetRoadSign("post2", []string{beverlyID}, true, time.Now()))
			awayDo(t, w, SetRoadSign("post1", []string{beverlyID}, true, time.Now()))
			is(t, w, "the sign is set once more", ErrRoadImpassable, false, false, "Beverly")
			if _, err := OpenOldRoad(beverlyID, beverly, time.Now()).Fn(w); !errors.Is(err, ErrVillageChanged) {
				t.Errorf("a yes to another address: %v", err)
			}
			awayDo(t, w, OpenOldRoad(beverlyID, "https://danvers.example.com", time.Now()))
			wait(t, w, RoadNewsDelay+RoadTickInterval)
			is(t, w, "the owner has said yes", nil, true, true, "Danvers")
			awayDo(t, w, OpenOldRoad(beverlyID, "", time.Now())) // a second click
		},
		"another one does not know it": func(t *testing.T, w *World) {
			leaves(t, w)
			at(t, w, anotherCoordinator)
			w.SetVillageList([]ListedVillage{{VillageID: ipswichID, Name: "Ipswich"}})
			w.SetVillageRoads([]VillageRoad{road(ipswichID, "Ipswich", true, "x")}, true)
			wait(t, w, 48*time.Hour)
			is(t, w, "it is in no list", ErrRoadImpassable, false, false, "Beverly")
			var unknown *UnknownVillageError
			if _, err := OpenOldRoad(beverlyID, "", time.Now()).Fn(w); !errors.As(err, &unknown) {
				t.Errorf("a yes to nobody: %v", err)
			}
			if _, err := OpenOldRoad(ipswichID, "", time.Now()).Fn(w); !errors.Is(err, ErrNoRoadSign) {
				t.Errorf("a yes without a sign: %v", err)
			}
			if v := w.KnownVillages[ipswichID]; v.Coordinator != anotherCoordinator || !v.Open {
				t.Errorf("a village without a sign belongs to the coordinator that lists it: %+v", v)
			}
		},
		"the owner takes the sign away and sets a new one": func(t *testing.T, w *World) {
			leaves(t, w)
			at(t, w, anotherCoordinator)
			w.SetVillageList([]ListedVillage{{VillageID: beverlyID, Name: "Beverly", Address: beverly}})
			leadTo(t, w, "post1")
			leadTo(t, w, "post1", beverlyID)
			w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "x")}, true)
			wait(t, w, RoadNewsDelay+RoadTickInterval)
			is(t, w, "chosen anew", nil, true, true, "Beverly")
		},
		"C6b the database is from the time of the other one": func(t *testing.T, w *World) {
			// The file says another coordinator than the setting, and the setting follows it before the
			// world runs (newVillageLink).
			w.neighbors.now.Store(nil)
			w.SetVillageList(nil)
			w.LoadedAt = time.Now()
			at(t, w, anotherCoordinator)
			w.SetVillageRoads([]VillageRoad{road(beverlyID, "Beverly", true, "x")}, true)
			wait(t, w, RoadNewsDelay+RoadTickInterval)
			is(t, w, "after the restore", ErrRoadImpassable, false, false, "Beverly")
		},
		"it leaves while people travel": func(t *testing.T, w *World) { // L9
			awayDo(t, w, SetCoordinator(oneCoordinator, true, time.Now()))
			is(t, w, "it leaves", ErrRoadImpassable, true, true, "Beverly")
			awayDo(t, w, SetCoordinator(oneCoordinator, false, time.Now()))
			is(t, w, "and not any more", nil, true, true, "Beverly")
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := signed(t)
				is(t, w, "at first", nil, true, true, "Beverly")
				run(t, w)
			})
		})
	}
}

// What was between this village and the villages of the old coordinator is over: nobody who comes with
// one of their ids at the next one hears of it, and none of his messages counts before the owner's yes.
func TestNobodyInheritsTheVisitsOfAnotherVillage(t *testing.T) {
	w := guestTown(t)
	w.Settings.VillageID = beverlyID
	now := time.Now()
	awayDo(t, w, SetCoordinator(oneCoordinator, false, now))
	id := awayDo(t, w, GuestArrives(arrival("Salem", "Jeff Cole", homeJohn, 1), awayNow)).(ActorID)
	awayDo(t, w, GuestLeaves(id, awayNow))
	if a := w.AwayActors[id]; a.Away.Settled || len(a.Visits) != 1 {
		t.Fatalf("at first: %+v, %+v", a.Away, a.Visits)
	}
	awayDo(t, w, SetCoordinator(oneCoordinator, true, now)) // it leaves, and has still a link
	if w.AwayActors[id].Away.Settled {
		t.Error("his home can still hear it")
	}
	awayDo(t, w, SetCoordinator("", false, now))
	if a := w.AwayActors[id]; !a.Away.Settled || len(a.Visits) != 0 || a.Guest == nil {
		t.Errorf("after it left: %+v, %+v", a.Away, a.Visits)
	}

	// Behind an old sign.
	w.Assets["post"] = &Asset{ID: "post", Category: AssetCategorySign}
	w.VillageObjects["sign"] = &VillageObject{ID: "sign", AssetID: "post", DisplayName: "Salem road", LeadsTo: []string{testSalemID}}
	w.KnownVillages = map[string]KnownVillage{testSalemID: {Name: "Salem", Coordinator: oneCoordinator}}
	awayDo(t, w, SetCoordinator(anotherCoordinator, false, now))
	w.SetVillageRoads([]VillageRoad{road(testSalemID, "Salem", true, "x")}, true)
	guest := []byte(`{"trip":"44444444-4444-4444-8444-444444444444","person":"66666666-6666-4666-8666-666666666666","name":"Ann Pike"}`)
	if _, err := HearJourney(testSalemID, journeyGuest, guest, now).Fn(w); err == nil || len(w.journeys.waiting) != 0 {
		t.Errorf("a guest from there: %v, %d wait", err, len(w.journeys.waiting))
	}
	if open := w.roadsPassable(); len(open) != 0 || !w.RoadsOpenNow()[testSalemID] {
		t.Errorf("the roads for a journey: %v", open)
	}
	w.setKnownVillage(testSalemID, KnownVillage{Name: "Salem", Coordinator: anotherCoordinator})
	if step := awayDo(t, w, HearJourney(testSalemID, journeyGuest, guest, now)).(JourneyStep); len(step.Say) != 1 {
		t.Errorf("after the yes: %+v", step)
	}
}
