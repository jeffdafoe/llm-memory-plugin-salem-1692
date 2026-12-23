package roomlayout

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// pieceRoom is a small plan for the plan check's cases (LLM-1385): a table
// with a chair at its west end, the chair's seat, and the table wiped from
// its east end.
const pieceRoom = `{"structure_id": "s", "grid": [".....", ".....", "....."],
	"door": {"square": [0, 2], "at": [8, 46]}, "keeper": {"square": [4, 0], "at": [72, 14]},
	"stations": [{"id": "s", "kind": "seat", "pose": "seat", "square": [1, 1], "at": [24, 30]}],
	"pieces": [{"id": "table", "kind": "table", "squares": [[2, 1]]}, {"id": "chair", "kind": "chair", "squares": [[1, 1]]}],
	"chores": [{"id": "w", "do": "wipe", "who": ["hand"], "square": [3, 1], "at": [56, 30], "facing": "west", "piece": "table"}]}`

func parseRoom(room string) error {
	_, err := Parse([]byte(`{"rooms": [` + room + `]}`))
	return err
}

func TestParseRejectsBadPieces(t *testing.T) {
	if err := parseRoom(pieceRoom); err != nil {
		t.Fatalf("the good plan was rejected: %v", err)
	}
	swap := func(old, new string) string {
		if !strings.Contains(pieceRoom, old) {
			t.Fatalf("%q is not in the plan", old)
		}
		return strings.Replace(pieceRoom, old, new, 1)
	}
	cases := map[string]string{
		"a piece on the wall":        swap(`".....", ".....", "....."`, `".....", "..#..", "....."`),
		"a letter not of the grid":   swap(`".....", ".....", "....."`, `".....", ".....", "...t."`),
		"two pieces on a square":     swap(`"squares": [[1, 1]]`, `"squares": [[1, 1], [2, 1]]`),
		"a kind not known":           swap(`"kind": "table"`, `"kind": "sofa"`),
		"a piece on no square":       swap(`"squares": [[2, 1]]`, `"squares": []`),
		"two pieces of one id":       swap(`{"id": "chair", "kind": "chair"`, `{"id": "table", "kind": "chair"`),
		"a seat on no chair":         swap(`{"id": "chair", "kind": "chair", "squares": [[1, 1]]}`, `{"id": "chair", "kind": "chair", "squares": [[0, 0]]}`),
		"a stand on a chair":         swap(`"kind": "seat", "pose": "seat"`, `"kind": "stand"`),
		"a bench holding none":       swap(`"pieces": [`, `"pieces": [{"id": "bench", "kind": "bench", "squares": [[0, 0]]}, `),
		"a chore on a piece":         swap(`"square": [3, 1], "at": [56, 30]`, `"square": [1, 1], "at": [56, 30]`),
		"a chore not by its piece":   swap(`"square": [3, 1], "at": [56, 30]`, `"square": [4, 1], "at": [72, 30]`),
		"a chore at no such piece":   swap(`"piece": "table"`, `"piece": "dresser"`),
		"a wipe at no piece":         swap(`, "piece": "table"`, ``),
		"a chore drawn on the chair": swap(`"square": [3, 1], "at": [56, 30]`, `"square": [2, 0], "at": [28, 34]`),
	}
	// A chair on two squares, a seat on each.
	two := swap(`"square": [1, 1], "at": [24, 30]}]`,
		`"square": [1, 1], "at": [24, 30]}, {"id": "t", "kind": "seat", "pose": "seat", "square": [1, 0], "at": [24, 14]}]`)
	cases["a chair holding two"] = strings.Replace(two, `"squares": [[1, 1]]`, `"squares": [[1, 1], [1, 0]]`, 1)
	for name, room := range cases {
		err := parseRoom(room)
		if err == nil {
			t.Errorf("%s: parsed without error", name)
			continue
		}
		t.Logf("%s: %v", name, err)
	}
}

// The Tavern's round table was wiped from a square beside its west chair's,
// with the feet drawn on the chair (LLM-1385), and the long table's from just
// over its east chair. The plan check refuses both as they were.
func TestTavernTablesWipedFromBesideThem(t *testing.T) {
	for _, c := range []struct{ now, was string }{
		{`"square": [12, 4], "at": [196, 76], "facing": "south", "piece": "round_table"`, `"square": [10, 5], "at": [174, 93], "facing": "east", "piece": "round_table"`},
		{`"square": [9, 5], "at": [157, 88], "facing": "west", "piece": "long_table"`, `"square": [9, 5], "at": [151, 92], "facing": "west", "piece": "long_table"`},
	} {
		if !bytes.Contains(seed, []byte(c.now)) {
			t.Fatalf("the seed has no chore %s", c.now)
		}
		_, err := Parse(bytes.Replace(seed, []byte(c.now), []byte(c.was), 1))
		if err == nil || !strings.Contains(err.Error(), "on the seat") {
			t.Errorf("the chore as it was (%s) gave %v, want it drawn on a seat", c.was, err)
		}
	}
}

func TestPiecesOnTheFloor(t *testing.T) {
	l := For(tavern)
	// A table is not walked on; a bench is walked over but not stopped on
	// between its sitters; a bench's seat is a place to go.
	table, between, seat := Square{4, 5}, Square{4, 4}, Square{5, 4}
	if l.Open(table) || l.Walkable(table) {
		t.Errorf("the long table %v can be stood on", table)
	}
	if !l.Walkable(between) || !l.PieceOnly(between) || l.Path(l.Door.Square, between) != nil {
		t.Errorf("between the far sitters %v: walkable %v, piece only %v, path %v; want crossed, never gone to",
			between, l.Walkable(between), l.PieceOnly(between), l.Path(l.Door.Square, between))
	}
	if l.PieceOnly(seat) || l.Path(l.Door.Square, seat) == nil {
		t.Errorf("far_2 %v cannot be walked to", seat)
	}
	// Nobody is put on a piece as plain floor, however full the room.
	taken := map[Square]bool{}
	for {
		s, ok := l.Place(RoleGuest, "x", taken)
		if !ok {
			break
		}
		if l.PieceOnly(s) {
			t.Fatalf("a guest was put at %v, on %q", s, l.PieceAt(s).ID)
		}
		taken[s] = true
	}
	// The Meeting House's middle bench on the men's side has benches all round
	// it: its sitters get there over one other bench, and are never cut off.
	mh := For(meetingHouse)
	if p := mh.Path(mh.Door.Square, Square{2, 7}); p == nil || len(seatsCrossed(mh, p)) != 1 {
		t.Errorf("door to west_2_1 = %v, crossing %v; want a way over one bench", p, seatsCrossed(mh, p))
	}
	// Every plan: the kinds go out on the wire as walk, a seat's alone.
	for _, p := range uniquePlans() {
		for _, pc := range p.Pieces {
			if pc.Walk != (pc.Kind == "bench" || pc.Kind == "chair") {
				t.Errorf("%s %s: walk %v", p.label(), pc.ID, pc.Walk)
			}
		}
	}
}

// uniquePlans is every plan of the seed once, in the seed's order.
func uniquePlans() []*Layout {
	var doc struct {
		Rooms []*Layout `json:"rooms"`
	}
	if err := json.Unmarshal(seed, &doc); err != nil {
		panic(err)
	}
	for _, l := range doc.Rooms {
		l.indexPieces()
	}
	return doc.Rooms
}

// roomFixture is what client/tests/fixtures/room_plans.json holds: every plan
// as /api/village/rooms sends it, and the keeper's ways the engine finds in
// them, for the client's keeper_path to find the same (LLM-1385).
type roomFixture struct {
	Plans []*Layout   `json:"plans"`
	Paths []roomWalks `json:"paths"`
}

type roomWalks struct {
	// Plan is the plan's art, else its structure id: what the client keys
	// its room art by.
	Plan string   `json:"plan"`
	From Square   `json:"from"`
	To   Square   `json:"to"`
	Path []Square `json:"path"`
}

// TestRoomPlansClientFixture: client/tests/fixtures/room_plans.json is the
// plans as the client gets them, with the keeper's way from the door and from
// their place to every station and chore. After a plan change, rewrite it
// with UPDATE_ROOM_FIXTURE=1.
func TestRoomPlansClientFixture(t *testing.T) {
	const path = "../../../client/tests/fixtures/room_plans.json"
	fx := roomFixture{Plans: uniquePlans()}
	for _, l := range fx.Plans {
		key := l.Art
		if key == "" {
			key = l.StructureID
		}
		var to []Square
		for _, st := range l.Stations {
			to = append(to, st.Square)
		}
		for _, c := range l.Chores {
			to = append(to, c.Square)
		}
		// And every square of a piece with no station on it (a bench between
		// its sitters, a table): never a walk's end, so the client must
		// refuse them as the engine does.
		for _, p := range l.Pieces {
			for _, s := range p.Squares {
				if l.PieceOnly(s) {
					to = append(to, s)
				}
			}
		}
		from := []Square{l.Door.Square}
		if l.Keeper != nil {
			from = append(from, l.Keeper.Square)
		}
		for _, f := range from {
			done := map[Square]bool{}
			for _, s := range to {
				if done[s] {
					continue
				}
				done[s] = true
				// No way at all is an empty path: the client must find none too.
				p := l.KeeperPath(f, s)
				if p == nil {
					p = []Square{}
				}
				fx.Paths = append(fx.Paths, roomWalks{Plan: key, From: f, To: s, Path: p})
			}
		}
	}
	// The ticket's own case: the Tavern, from the door to the dance floor; and
	// a bench between its sitters, which no walk ends on.
	door := For(tavern).Door.Square
	if !slices.ContainsFunc(fx.Paths, func(w roomWalks) bool {
		return w.Plan == tavern && w.From == door && w.To == (Square{0, 6}) && len(w.Path) > 0
	}) {
		t.Fatal("no way from the Tavern's door to dance_1 in the fixture")
	}
	if !slices.ContainsFunc(fx.Paths, func(w roomWalks) bool { return w.Plan == tavern && w.To == (Square{4, 4}) && len(w.Path) == 0 }) {
		t.Fatal("the Tavern's far bench between its sitters is not in the fixture as no way")
	}
	want, err := json.MarshalIndent(fx, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if os.Getenv("UPDATE_ROOM_FIXTURE") != "" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Fatalf("%s is stale: rerun with UPDATE_ROOM_FIXTURE=1", path)
	}
}
