package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// nearby_people_test.go — LLM-1324. Whose relationship files a turn asks for.

func nearbyPeopleOf(subject *sim.ActorSnapshot, peers map[sim.ActorID]*sim.ActorSnapshot, ledger map[sim.ActorID]map[sim.ActorID]*sim.ContactRecord) string {
	members := map[sim.ActorID]struct{}{"subject": {}}
	actors := map[sim.ActorID]*sim.ActorSnapshot{"subject": subject}
	for id, a := range peers {
		a.InsideStructureID, a.CurrentHuddleID = "farm", "h1"
		members[id] = struct{}{}
		actors[id] = a
	}
	p := Build(&sim.Snapshot{
		PublishedAt:   time.Date(2026, 12, 15, 19, 0, 0, 0, time.UTC),
		Actors:        actors,
		Huddles:       map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: members}},
		ContactLedger: ledger,

		PCPresenceStaleAfter: time.Minute,
	}, "subject", nil)
	return strings.Join(p.NearbyPeople, "|")
}

func TestBuildNearbyPeople(t *testing.T) {
	company := func() map[sim.ActorID]*sim.ActorSnapshot {
		return map[sim.ActorID]*sim.ActorSnapshot{
			"b-moses":    {DisplayName: "Moses James", Role: "farmer"},
			"a-stranger": {DisplayName: "Goodman Stark"},
			// A traveler gets a relationship file like anyone else.
			"c-traveler": {DisplayName: "Asa Larkin the factor", VisitorState: &sim.VisitorState{Archetype: "factor", Origin: "Boston"}},
		}
	}
	knows := func() *sim.ActorSnapshot { return acquaintedSubject("Moses James", "Asa Larkin the factor") }

	// The names are plain display names: what the peer is doing is told in
	// "## Around you", and would not match a file.
	busy := company()
	busy["b-moses"].State = sim.StateLaboring
	if got, want := nearbyPeopleOf(knows(), busy, nil), "Moses James|Asa Larkin the factor"; got != want {
		t.Errorf("stateful NPC: %q, want %q", got, want)
	}

	shared := knows()
	shared.Kind = sim.KindNPCShared
	if got := nearbyPeopleOf(shared, company(), nil); got != "" {
		t.Errorf("shared NPC: %q, want none", got)
	}
	// A guest from another village has his files at home (LLM-1549), and a player has none.
	guest := knows()
	guest.Kind, guest.Guest = sim.KindNPCShared, &sim.GuestMark{VillageName: "Ipswich"}
	if got, want := nearbyPeopleOf(guest, company(), nil), "Moses James|Asa Larkin the factor"; !strings.HasPrefix(got, "Moses James") || strings.Count(got, "|") != 1 {
		t.Errorf("guest: %q, want %q and his village", got, want)
	}
	guest.Kind = sim.KindPC
	if got := nearbyPeopleOf(guest, company(), nil); got != "" {
		t.Errorf("a player who visits: %q, want none", got)
	}
	if got := nearbyPeopleOf(knows(), nil, nil); got != "" {
		t.Errorf("alone: %q, want none", got)
	}

	// A name memory-api would refuse costs the NPC that file, not the turn.
	fits, tooLong := strings.Repeat("\U0001F98A", 50), strings.Repeat("\U0001F98A", 51)
	if got := nearbyPeopleOf(acquaintedSubject(fits, tooLong), map[sim.ActorID]*sim.ActorSnapshot{"p1": {DisplayName: tooLong}, "p2": {DisplayName: fits}}, nil); got != fits {
		t.Errorf("long names: %q, want only the one of 100 units", got)
	}

	// A player whose client went quiet is not there to speak to.
	seen, gone := time.Date(2026, 12, 15, 18, 59, 50, 0, time.UTC), time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)
	players := map[sim.ActorID]*sim.ActorSnapshot{
		"p1": {DisplayName: "Jefferey", Kind: sim.KindPC, LastPCSeenAt: &seen},
		"p2": {DisplayName: "Wendy", Kind: sim.KindPC, LastPCSeenAt: &gone},
	}
	if got := nearbyPeopleOf(acquaintedSubject("Jefferey", "Wendy"), players, nil); got != "Jefferey" {
		t.Errorf("players: %q, want only the one still here", got)
	}

	// Within earshot but in no conversation: not yet.
	apart := knows()
	apart.CurrentHuddleID = ""
	apart.ColocatedAudienceIDs = []sim.ActorID{"b-moses"}
	if got := nearbyPeopleOf(apart, company(), nil); got != "" {
		t.Errorf("not in the conversation: %q, want none", got)
	}
}

// In a crowd the people the subject last spoke with stay, the talk going on
// now included, and the order does not change with it.
func TestBuildNearbyPeople_CrowdKeepsLatestTalks(t *testing.T) {
	names := []string{"Peer A", "Peer B", "Peer C", "Peer D", "Peer E", "Peer F"}
	ids := []sim.ActorID{"p1", "p2", "p3", "p4", "p5", "p6"}
	peers := map[sim.ActorID]*sim.ActorSnapshot{}
	for i, id := range ids {
		peers[id] = &sim.ActorSnapshot{DisplayName: names[i]}
	}
	at := func(minutesAgo int) *sim.ContactRecord {
		return &sim.ContactRecord{At: []time.Time{time.Date(2026, 12, 15, 19, -minutesAgo, 0, 0, time.UTC)}}
	}
	ledger := map[sim.ActorID]map[sim.ActorID]*sim.ContactRecord{
		"subject": {"p6": at(0), "p5": at(30), "p3": at(600), "p2": at(60)},
	}
	if got, want := nearbyPeopleOf(acquaintedSubject(names...), peers, ledger), "Peer B|Peer C|Peer E|Peer F"; got != want {
		t.Errorf("crowd: %q, want %q", got, want)
	}
}
