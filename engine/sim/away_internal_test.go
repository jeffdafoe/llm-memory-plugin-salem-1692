package sim

import (
	"testing"
	"time"
)

// TestEverybody_OnlyTheRecordDecides: the save refuses a person whose map and record
// contradict each other, and says who it is.
func TestEverybody_OnlyTheRecordDecides(t *testing.T) {
	rec := &AwayRecord{Status: AwayTraveling, Since: time.Now()}
	for name, c := range map[string]struct {
		here, away map[ActorID]*Actor
		ok         bool
	}{
		"one here, one away":      {map[ActorID]*Actor{"a": {ID: "a"}}, map[ActorID]*Actor{"b": {ID: "b", Away: rec}}, true},
		"in both":                 {map[ActorID]*Actor{"a": {ID: "a"}}, map[ActorID]*Actor{"a": {ID: "a", Away: rec}}, false},
		"here with a record":      {map[ActorID]*Actor{"a": {ID: "a", Away: rec}}, nil, false},
		"away without a record":   {nil, map[ActorID]*Actor{"b": {ID: "b"}}, false},
		"nobody at all":           {nil, nil, true},
		"nobody where one is due": {nil, map[ActorID]*Actor{"b": nil}, false},
	} {
		all, err := (&CheckpointSnapshot{Actors: c.here, AwayActors: c.away}).Everybody()
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
		if c.ok && len(all) != len(c.here)+len(c.away) {
			t.Errorf("%s: %d people, want %d", name, len(all), len(c.here)+len(c.away))
		}
	}
}

// TestAway_TheLifeStoryKeepsHim: a neighbor and a husband on a journey are still part of a
// life. A guest who has gone home is not.
func TestAway_TheLifeStoryKeepsHim(t *testing.T) {
	w := NewWorld(Repository{})
	knows := func(ids ...ActorID) map[ActorID]*Relationship {
		out := map[ActorID]*Relationship{}
		for _, id := range ids {
			out[id] = &Relationship{SummaryText: "of " + string(id), SalientFacts: make([]SalientFact, ConsolidationCeiling)}
		}
		return out
	}
	ann := &Actor{ID: "ann", DisplayName: "Ann", Kind: KindNPCShared, HomeStructureID: "house", Relationships: knows("john", "guest")}
	w.Actors["ann"] = ann
	w.AwayActors["john"] = &Actor{ID: "john", DisplayName: "John", HomeStructureID: "house", Away: &AwayRecord{Status: AwayTraveling}}
	w.AwayActors["guest"] = &Actor{ID: "guest", DisplayName: "Josiah of Beverly", HomeStructureID: "house", Away: &AwayRecord{Status: AwayLeft}}

	if got := snapshotPeerSummaries(w, ann); len(got) != 1 || got[0].Name != "John" {
		t.Errorf("the people of her story: %+v, want John alone", got)
	}
	if _, household := snapshotDwellingAndHousehold(w, ann); len(household) != 1 || household[0] != "John" {
		t.Errorf("her household: %v, want John", household)
	}
	res, err := FindConsolidationCandidates(time.Now(), 10).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	names := map[ActorID]string{}
	for _, c := range res.([]ConsolidationCandidate) {
		names[c.PeerID] = c.PeerName
	}
	if names["john"] != "John" || names["guest"] != "Josiah of Beverly" {
		t.Errorf("the impressions are written of %v, want both with their names", names)
	}
}

// TestAwayRecord_CloneSharesNothing: the save reads the clone while the world goes on.
func TestAwayRecord_CloneSharesNothing(t *testing.T) {
	a := &Actor{ID: "a", Away: &AwayRecord{Coins: 5, Pack: []AwayGoods{{Kind: "coat", Qty: 1, Worn: []int{9}}}}}
	cp := CloneActor(a)
	a.Away.Coins, a.Away.Pack[0].Qty, a.Away.Pack[0].Worn[0] = 0, 0, 0
	if got := cp.Away; got.Coins != 5 || got.Pack[0].Qty != 1 || got.Pack[0].Worn[0] != 9 {
		t.Errorf("the clone changed with the original: %+v", got)
	}
}
