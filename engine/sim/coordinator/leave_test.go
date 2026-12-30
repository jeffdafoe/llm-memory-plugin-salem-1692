package coordinator

import (
	"errors"
	"testing"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// leave_test.go — a village leaves (LLM-1638, part 3): the coordinator's end of the rows L1, L7,
// L7c, W2 and W3.

// leaves says that the village leaves, and returns the reason with which its connection ends.
func (v *fakeVillage) leaves() string {
	v.t.Helper()
	if err := v.write(`{"type":"leave"}`); err != nil {
		v.t.Fatal(err)
	}
	return v.endsWith()
}

func (v *fakeVillage) endsWith() string {
	v.t.Helper()
	v.ended()
	var closed websocket.CloseError
	if !errors.As(v.over, &closed) {
		v.t.Fatalf("the connection of %s ends with %v", v.name, v.over)
	}
	return closed.Reason
}

func TestAVillageLeaves(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	salem, beverly := g.connect("Salem"), g.connect("Beverly")
	salem.untilOpen("Beverly")
	g.eventually("Salem is in the list of Beverly", func() bool {
		list := beverly.list.Load()
		return list != nil && len(list.Villages) == 1 && list.Villages[0].Name == "Salem" && list.Villages[0].Address == g.row("Salem").Address
	})
	g.change(func() (string, error) { return g.store.SetOwn(t.Context(), "Beverly") })
	pgtest.Exec(t, g.store.pool.Config().ConnString(), `INSERT INTO village_map SELECT id, 'v', 0, 0, 1, 1, 4, '[]', '', now(), now() FROM village WHERE name = 'Beverly'`)

	if why := beverly.leaves(); why != wire.Left {
		t.Errorf("it ends with %q", why)
	}
	salem.untilShut("Beverly")
	row := g.row("Beverly")
	if row.KeyHash != nil || row.KeyBefore != nil || row.RevokedAt != nil || row.VillageID != beverlyID {
		t.Errorf("after it left: %+v", row)
	}
	var maps int
	if err := g.store.pool.QueryRow(t.Context(), `SELECT count(*) FROM village_map`).Scan(&maps); err != nil || maps != 0 {
		t.Errorf("%d maps are left, %v", maps, err)
	}
	history, err := g.store.History(t.Context(), 1<<60)
	if err != nil || history[0].Action != "left" || history[0].Who != "the village Beverly" || history[0].About != "Beverly" {
		t.Errorf("%v, %+v", err, history[0])
	}

	// L7: it has not heard the answer, and comes again. It is leaving, so it gives no address.
	if _, why := g.dial(g.header("Beverly", beverlyID)); why != wire.WrongKey {
		t.Errorf("its old key: %q", why)
	}
	if g.seen() != "" {
		t.Error("it asks to join again")
	}

	// W3: an engine that was restored with its old file asks like any other, and the code must be
	// compared. It comes back with another key in the same way, and its road is there again.
	town := newTown("Beverly", beverlyID)
	town.address, town.key = row.Address, g.keys["Beverly"]
	code := g.waits(town)
	if g.seen() != "Beverly back" {
		t.Errorf("the owner sees %q", g.seen())
	}
	if err := g.decides(code, false); err != nil {
		t.Fatal(err)
	}
	town.key = wire.NewKey()
	if err := g.decides(g.waits(town), true); err != nil {
		t.Fatal(err)
	}
	g.keys["Beverly"] = town.key
	g.connect("Beverly")
	salem.untilOpen("Beverly")
}

// L7c: the change cannot be stored. The village comes again, and says it again.
func TestALeaveThatCannotBeStored(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	beverly := s.connect("Beverly")
	db := s.store.pool.Config().ConnString()
	pgtest.Exec(t, db, `ALTER TABLE village ADD CONSTRAINT stuck CHECK (key_hash IS NOT NULL)`)
	if why := beverly.leaves(); why != wire.Unavailable {
		t.Errorf("it ends with %q", why)
	}
	again := s.connect("Beverly") // the key is still good
	pgtest.Exec(t, db, `ALTER TABLE village DROP CONSTRAINT stuck`)
	if why := again.leaves(); why != wire.Left {
		t.Errorf("the second time it ends with %q", why)
	}
}

// W2: the owner ends the connection before the village says it. Its row stays revoked.
func TestARevokedVillageLeaves(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	s.connect("Beverly").CloseNow()
	s.eventually("it is away", func() bool { return s.row("Beverly").VillageID != "" })
	old := s.row("Beverly")
	if _, err := s.store.Revoke(t.Context(), "Beverly"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.leave(t.Context(), old.Row, old.KeyHash); !errors.Is(err, errKeyGone) {
		t.Errorf("a key that is gone: %v", err)
	}
	if s.row("Beverly").RevokedAt == nil {
		t.Error("it is not revoked any more")
	}
}

// row is the village in the database.
func (s *service) row(name string) VillageRow {
	s.t.Helper()
	tables, err := s.store.Load(s.t.Context())
	if err != nil {
		s.t.Fatal(err)
	}
	v, ok := tables.Village(name)
	if !ok {
		s.t.Fatalf("there is no %s", name)
	}
	return v
}
