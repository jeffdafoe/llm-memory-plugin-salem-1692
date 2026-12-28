package perception

import (
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// away_golden_test.go — LLM-1542: what a villager reads of a neighbor who is on a journey.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "away_keeper_known_to_a_neighbor",
			summary: "LLM-1542: Josiah Thorne at his store, alone. John Ellis, who keeps the Tavern, went on a journey " +
				"yesterday morning: '## Away from the village' says since when, and that nobody keeps the Tavern.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, josiah, warrants := keeperAloneAtPostOnShift()
				snap.PublishedAt = sightPublished
				snap.LocalDateStartsAt = sightDayStart
				snap.Structures["tavern"] = plainStructure("tavern", "Tavern")
				snap.Actors[josiah].Acquaintances = map[string]sim.Acquaintance{"John Ellis": {}}
				snap.Away = []sim.AwayPerson{{ID: "john", DisplayName: "John Ellis", Status: sim.AwayTraveling,
					Since: sightPublished.Add(-24 * time.Hour), WorkStructureID: "tavern"}}
				return snap, josiah, warrants
			},
		},
		perceptionScenario{
			name: "away_neighbor_asked_about",
			summary: "LLM-1542: Constable Marsh asks Moses James, in the Inn, about Elizabeth Ellis, who is on a journey. " +
				"Moses reads that she is away and when he last saw her: both are true, and neither sends him to her.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return elizabethAway(sim.AwayTraveling), sightMoses, nil
			},
		},
	)
}

// elizabethAway is the sighting scene with Elizabeth Ellis out of the village.
func elizabethAway(status sim.AwayStatus) *sim.Snapshot {
	snap, _, _ := sightingScenario("seen_yesterday")
	delete(snap.Actors, sightElizabeth)
	snap.Away = []sim.AwayPerson{{ID: sightElizabeth, DisplayName: "Elizabeth Ellis", Status: status,
		Since: sightPublished.Add(-3 * time.Hour), WorkStructureID: "farm"}}
	return snap
}

// TestAwayNeighbors_WhoReadsIt: a resident who knows him by name, and nobody else.
func TestAwayNeighbors_WhoReadsIt(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*sim.Snapshot)
		want   []AwayNeighborView
	}{
		"she knows him": {func(*sim.Snapshot) {}, []AwayNeighborView{{Name: "Elizabeth Ellis", When: SightingWhen{Part: DayPartMorning}, Place: "the Ellis Farm"}}},
		"somebody else works there": {func(s *sim.Snapshot) { s.Actors[sightMarsh].WorkStructureID = "farm" },
			[]AwayNeighborView{{Name: "Elizabeth Ellis", When: SightingWhen{Part: DayPartMorning}}}},
		"no workplace": {func(s *sim.Snapshot) { s.Away[0].WorkStructureID = "" },
			[]AwayNeighborView{{Name: "Elizabeth Ellis", When: SightingWhen{Part: DayPartMorning}}}},
		"never met":                 {func(s *sim.Snapshot) { s.Actors[sightMoses].Acquaintances = nil }, nil},
		"a guest who has gone home": {func(s *sim.Snapshot) { s.Away[0].Status = sim.AwayLeft }, nil},
		"a traveler reads nothing":  {func(s *sim.Snapshot) { s.Actors[sightMoses].VisitorState = &sim.VisitorState{} }, nil},
	} {
		snap := elizabethAway(sim.AwayTraveling)
		c.change(snap)
		if got := buildAwayNeighbors(snap, snap.Actors[sightMoses]); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

// TestAway_HisNameStaysHis: with Elizabeth Ellis away, "Elizabeth" still means her, and not
// the one Elizabeth who is left. A guest who has gone home does not count.
func TestAway_HisNameStaysHis(t *testing.T) {
	named := func(status sim.AwayStatus, text string) (names []string) {
		snap := elizabethAway(status)
		addSightActor(snap, "other", "Elizabeth Scott")
		for _, n := range namedActors(snap, []string{text}) {
			names = append(names, n.name)
		}
		return names
	}
	const alone = "Have you seen Elizabeth about?"
	if got := named(sim.AwayTraveling, alone); len(got) != 0 {
		t.Errorf("%q names %v with two of them in the village's life, want nobody", alone, got)
	}
	if got := named(sim.AwayLeft, alone); !slices.Equal(got, []string{"Elizabeth Scott"}) {
		t.Errorf("%q names %v, want the one who lives here", alone, got)
	}
	if got := named(sim.AwayTraveling, "Have you seen Elizabeth Ellis about?"); !slices.Equal(got, []string{"Elizabeth Ellis"}) {
		t.Errorf("her whole name names %v", got)
	}
}

// TestAway_KeeperCountsTheRoom: the room of a lodger who is away is not free to let.
func TestAway_KeeperCountsTheRoom(t *testing.T) {
	ends := sightPublished.Add(20 * time.Hour)
	snap := elizabethAway(sim.AwayTraveling)
	snap.Structures["inn"].Rooms = []*sim.Room{
		{ID: 2, StructureID: "inn", Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
		{ID: 3, StructureID: "inn", Kind: sim.RoomKindPrivate, Name: "bedroom_2"},
	}
	snap.Actors[sightMoses].WorkStructureID = "inn"
	free := func() int {
		v := buildKeeperLodgingView(snap, snap.Actors[sightMoses], []HuddleMember{{ID: sightMarsh}})
		if v == nil {
			t.Fatal("the keeper reads nothing of his rooms: this shows nothing")
		}
		return v.RoomsAvailable
	}
	if got := free(); got != 2 {
		t.Errorf("%d rooms free with none let, want 2", got)
	}
	key := sim.RoomAccessKey{RoomID: 2, Source: sim.AccessSourceLedger}
	snap.Away[0].RoomAccess = map[sim.RoomAccessKey]*sim.RoomAccess{key: {RoomID: 2, Source: sim.AccessSourceLedger, Active: true, ExpiresAt: &ends}}
	if got := free(); got != 1 {
		t.Errorf("%d rooms free with hers let, want 1", got)
	}
}
