package sim

import (
	"strings"
	"testing"
)

// person_name_match_internal_test.go — LLM-1050: a co-present visitor answers
// to his personal name ("Daniel Holcomb") as well as his display name
// ("Daniel Holcomb the carter"), through matchPersonByName.

// nameMatchActor seeds one actor for nameMatchWorld. A non-empty archetype
// makes the actor a visitor (VisitorState set), the way dispatchVisitorSpawn
// marks one.
type nameMatchActor struct {
	id          ActorID
	displayName string
	archetype   string
	huddle      HuddleID
}

func nameMatchWorld(actors ...nameMatchActor) *World {
	w := &World{
		Actors:         make(map[ActorID]*Actor),
		actorsByHuddle: make(map[HuddleID]map[ActorID]struct{}),
	}
	for _, a := range actors {
		actor := &Actor{ID: a.id, DisplayName: a.displayName, CurrentHuddleID: a.huddle}
		if a.archetype != "" {
			actor.VisitorState = &VisitorState{Archetype: a.archetype}
		}
		w.Actors[a.id] = actor
		if w.actorsByHuddle[a.huddle] == nil {
			w.actorsByHuddle[a.huddle] = make(map[ActorID]struct{})
		}
		w.actorsByHuddle[a.huddle][a.id] = struct{}{}
	}
	return w
}

// TestMatchPersonByName_VisitorPersonalNameUnique: the live case. The keeper
// names the carter "Daniel Holcomb"; he is the only one here by that name, so
// pay (findHuddlePeerByDisplayName) and sell target_buyer
// (resolveQuoteTargetBuyer) both resolve him. Case and spacing are tolerated
// as on the display-name pass.
func TestMatchPersonByName_VisitorPersonalNameUnique(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Joseph Scott", huddle: "h1"},
		nameMatchActor{id: "carter", displayName: "Daniel Holcomb the carter", archetype: "carter", huddle: "h1"},
	)

	for _, name := range []string{"Daniel Holcomb", "  daniel holcomb ", "Daniel Holcomb the carter"} {
		id, ok, ambiguous := findHuddlePeerByDisplayName(w, "keeper", "h1", name)
		if !ok || ambiguous || id != "carter" {
			t.Errorf("findHuddlePeerByDisplayName(%q) = (%q, %v, %v), want (carter, true, false)", name, id, ok, ambiguous)
		}
	}

	scene := &Scene{Huddles: map[HuddleID]struct{}{"h1": {}}}
	id, err := resolveQuoteTargetBuyer(w, "keeper", scene, "Daniel Holcomb")
	if err != nil || id != "carter" {
		t.Fatalf("resolveQuoteTargetBuyer = (%q, %v), want carter", id, err)
	}
}

// TestMatchPersonByName_MultiWordArchetype: the personal name is cut at the
// LAST " the ", so a two-word calling ("bar iron-peddler") and a collision
// suffix ("(1234)") both leave the bare name.
func TestMatchPersonByName_MultiWordArchetype(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Hannah Boggs", huddle: "h1"},
		nameMatchActor{id: "silas", displayName: "Silas Withrow the bar iron-peddler", archetype: "bar iron-peddler", huddle: "h1"},
		nameMatchActor{id: "roger", displayName: "Roger Standish the messenger (4821)", archetype: "messenger", huddle: "h1"},
	)
	if id, ok, _ := findHuddlePeerByDisplayName(w, "keeper", "h1", "Silas Withrow"); !ok || id != "silas" {
		t.Errorf("Silas Withrow = (%q, %v), want silas", id, ok)
	}
	if id, ok, _ := findHuddlePeerByDisplayName(w, "keeper", "h1", "Roger Standish"); !ok || id != "roger" {
		t.Errorf("Roger Standish = (%q, %v), want roger", id, ok)
	}
}

// TestMatchPersonByName_TwoVisitorsSamePersonalNameRejects: two visitors who
// answer to the same personal name are ambiguous, not a pick by map order. The
// full display name still picks one of them.
func TestMatchPersonByName_TwoVisitorsSamePersonalNameRejects(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Joseph Scott", huddle: "h1"},
		nameMatchActor{id: "carter", displayName: "Daniel Holcomb the carter", archetype: "carter", huddle: "h1"},
		nameMatchActor{id: "tinker", displayName: "Daniel Holcomb the tinker", archetype: "tinker", huddle: "h1"},
	)

	id, ok, ambiguous := findHuddlePeerByDisplayName(w, "keeper", "h1", "Daniel Holcomb")
	if ok || !ambiguous || id != "" {
		t.Fatalf("findHuddlePeerByDisplayName = (%q, %v, %v), want ambiguous", id, ok, ambiguous)
	}

	scene := &Scene{Huddles: map[HuddleID]struct{}{"h1": {}}}
	if _, err := resolveQuoteTargetBuyer(w, "keeper", scene, "Daniel Holcomb"); err == nil || !strings.Contains(err.Error(), "more than one person named") {
		t.Fatalf("resolveQuoteTargetBuyer err = %v, want 'more than one person named'", err)
	}

	if id, ok, _ := findHuddlePeerByDisplayName(w, "keeper", "h1", "Daniel Holcomb the tinker"); !ok || id != "tinker" {
		t.Errorf("full display name = (%q, %v), want tinker", id, ok)
	}
}

// TestMatchPersonByName_ResidentExactNameWins: a resident whose display name
// equals a visitor's personal name matches on the exact pass, so the visitor
// fallback never runs and the name is not ambiguous.
func TestMatchPersonByName_ResidentExactNameWins(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Joseph Scott", huddle: "h1"},
		nameMatchActor{id: "resident", displayName: "Daniel Holcomb", huddle: "h1"},
		nameMatchActor{id: "carter", displayName: "Daniel Holcomb the carter", archetype: "carter", huddle: "h1"},
	)

	id, ok, ambiguous := findHuddlePeerByDisplayName(w, "keeper", "h1", "Daniel Holcomb")
	if !ok || ambiguous || id != "resident" {
		t.Fatalf("findHuddlePeerByDisplayName = (%q, %v, %v), want (resident, true, false)", id, ok, ambiguous)
	}
}

// TestMatchPersonByName_ResidentNotMatchedOnPersonalName: the fallback is for
// visitors only. A resident whose own display name has " the " in it is not
// cut down to the part before it.
func TestMatchPersonByName_ResidentNotMatchedOnPersonalName(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Joseph Scott", huddle: "h1"},
		nameMatchActor{id: "resident", displayName: "Goodwife Abbot the Elder", huddle: "h1"},
	)
	if id, ok, ambiguous := findHuddlePeerByDisplayName(w, "keeper", "h1", "Goodwife Abbot"); ok || ambiguous {
		t.Fatalf("resident cut to personal name = (%q, %v, %v), want no match", id, ok, ambiguous)
	}
}

// TestMatchPersonByName_OutsideSceneNeverResolves: a visitor in another huddle
// (pay family) or in a huddle the scene does not observe (sell) is not a
// candidate, so his personal name gets the normal "no one named" miss.
func TestMatchPersonByName_OutsideSceneNeverResolves(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Joseph Scott", huddle: "h1"},
		nameMatchActor{id: "carter", displayName: "Daniel Holcomb the carter", archetype: "carter", huddle: "h2"},
	)

	if id, ok, ambiguous := findHuddlePeerByDisplayName(w, "keeper", "h1", "Daniel Holcomb"); ok || ambiguous {
		t.Errorf("findHuddlePeerByDisplayName = (%q, %v, %v), want no match", id, ok, ambiguous)
	}

	scene := &Scene{Huddles: map[HuddleID]struct{}{"h1": {}}}
	if _, err := resolveQuoteTargetBuyer(w, "keeper", scene, "Daniel Holcomb"); err == nil || !strings.Contains(err.Error(), "no one named") {
		t.Fatalf("resolveQuoteTargetBuyer err = %v, want 'no one named'", err)
	}
}

// TestMatchPersonByName_CallerExcluded: the pay-family resolver leaves out the
// caller, so a visitor naming himself by his personal name is a miss, as a
// self-pay by display name already was.
func TestMatchPersonByName_CallerExcluded(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Joseph Scott", huddle: "h1"},
		nameMatchActor{id: "carter", displayName: "Daniel Holcomb the carter", archetype: "carter", huddle: "h1"},
	)
	if id, ok, ambiguous := findHuddlePeerByDisplayName(w, "carter", "h1", "Daniel Holcomb"); ok || ambiguous {
		t.Fatalf("self by personal name = (%q, %v, %v), want no match", id, ok, ambiguous)
	}
}

// TestMatchPersonByName_SceneWideExactWins: sell target_buyer searches every
// huddle the scene observes. An exact display name in one huddle beats a
// visitor's personal name in another, and two exact matches across huddles
// are ambiguous instead of falling through to the visitor. The same actor
// listed under two huddles is still one person.
func TestMatchPersonByName_SceneWideExactWins(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Joseph Scott", huddle: "h1"},
		nameMatchActor{id: "carter", displayName: "Daniel Holcomb the carter", archetype: "carter", huddle: "h1"},
		nameMatchActor{id: "resident", displayName: "Daniel Holcomb", huddle: "h2"},
	)
	scene := &Scene{Huddles: map[HuddleID]struct{}{"h1": {}, "h2": {}}}

	id, err := resolveQuoteTargetBuyer(w, "keeper", scene, "Daniel Holcomb")
	if err != nil || id != "resident" {
		t.Fatalf("exact in other huddle = (%q, %v), want resident", id, err)
	}

	// A stale index entry: the resident also listed under h1.
	w.actorsByHuddle["h1"]["resident"] = struct{}{}
	if id, err := resolveQuoteTargetBuyer(w, "keeper", scene, "Daniel Holcomb"); err != nil || id != "resident" {
		t.Fatalf("resident listed twice = (%q, %v), want resident", id, err)
	}

	w.Actors["resident2"] = &Actor{ID: "resident2", DisplayName: "Daniel Holcomb", CurrentHuddleID: "h2"}
	w.actorsByHuddle["h2"]["resident2"] = struct{}{}
	if _, err := resolveQuoteTargetBuyer(w, "keeper", scene, "Daniel Holcomb"); err == nil || !strings.Contains(err.Error(), "more than one person named") {
		t.Fatalf("two exact matches err = %v, want 'more than one person named'", err)
	}
}

// TestMatchPersonByName_VisitorSellerAsConsumerRejects: the consumer
// resolvers keep the seller as a candidate, so a visitor seller named by his
// personal name in the consumer list hits the seller-as-consumer reject, not
// a "no one named" miss.
func TestMatchPersonByName_VisitorSellerAsConsumerRejects(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "carter", displayName: "Daniel Holcomb the carter", archetype: "carter", huddle: "h1"},
		nameMatchActor{id: "buyer", displayName: "Hannah Boggs", huddle: "h1"},
	)

	if _, err := resolveQuoteConsumers(w, w.Actors["carter"], []string{"Daniel Holcomb"}); err == nil || !strings.Contains(err.Error(), "seller can't be a consumer") {
		t.Errorf("resolveQuoteConsumers err = %v, want seller-as-consumer reject", err)
	}
	if _, err := resolvePayConsumers(w, w.Actors["buyer"], "carter", []string{"Daniel Holcomb"}); err == nil || !strings.Contains(err.Error(), "seller can't be a consumer") {
		t.Errorf("resolvePayConsumers err = %v, want seller-as-consumer reject", err)
	}
}

// TestMatchPersonByName_Consumers: the consumer lists (sell consumers,
// pay_with_item consumers) go through the same matcher, so a visitor at the
// table can be named by his personal name there too.
func TestMatchPersonByName_Consumers(t *testing.T) {
	w := nameMatchWorld(
		nameMatchActor{id: "keeper", displayName: "Joseph Scott", huddle: "h1"},
		nameMatchActor{id: "buyer", displayName: "Hannah Boggs", huddle: "h1"},
		nameMatchActor{id: "carter", displayName: "Daniel Holcomb the carter", archetype: "carter", huddle: "h1"},
	)

	got, err := resolveQuoteConsumers(w, w.Actors["keeper"], []string{"Daniel Holcomb"})
	if err != nil || len(got) != 1 || got[0] != "carter" {
		t.Fatalf("resolveQuoteConsumers = (%v, %v), want [carter]", got, err)
	}
	got, err = resolvePayConsumers(w, w.Actors["buyer"], "keeper", []string{"Daniel Holcomb"})
	if err != nil || len(got) != 1 || got[0] != "carter" {
		t.Fatalf("resolvePayConsumers = (%v, %v), want [carter]", got, err)
	}
}
