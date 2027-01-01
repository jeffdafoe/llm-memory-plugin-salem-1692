package sim_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// watchHut is a bare world with a hut and two players at its ladder, and a clock.
type watchHut struct {
	t      *testing.T
	w      *sim.World
	now    time.Time
	moves  []string
	delays *[]time.Duration
}

func newWatchHut(t *testing.T) *watchHut {
	t.Helper()
	h := &watchHut{t: t, w: newBareWorld(t), now: time.Now().UTC(), delays: sim.CaptureWatchHutTimersForTest(t)}
	zero := 0
	h.w.Assets["a"] = &sim.Asset{ID: "a", Name: "Watch Hut"}
	for id, tags := range map[sim.VillageObjectID][]string{"hut": {sim.TagWatchHut}, "hut2": {sim.TagWatchHut}, "shed": nil} {
		h.w.VillageObjects[id] = &sim.VillageObject{ID: id, AssetID: "a", Tags: tags, LoiterOffsetX: &zero, LoiterOffsetY: &zero,
			Pos: sim.WorldPos{X: 10*sim.TileSize + 1, Y: 10*sim.TileSize + 1}}
	}
	for i, id := range []sim.ActorID{"ann", "ben"} {
		h.w.Actors[id] = &sim.Actor{ID: id, Kind: sim.KindPC, State: sim.StateIdle, Pos: sim.TilePos{X: 10 + i, Y: 10}}
	}
	h.w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
		if ev, ok := e.(*sim.WatchHutChanged); ok {
			h.moves = append(h.moves, string(ev.ActorID)+" "+string(ev.Move))
		}
	}))
	h.seen()
	return h
}

// seen: both players' pages are open at this moment.
func (h *watchHut) seen() {
	for _, a := range h.w.Actors {
		at := h.now
		a.LastPCSeenAt = &at
	}
}

func (h *watchHut) after(d time.Duration) { h.now = h.now.Add(d); h.seen() }

func (h *watchHut) do(act func(sim.ActorID, sim.VillageObjectID, time.Time) sim.Command, who sim.ActorID, want error) {
	h.t.Helper()
	if _, err := act(who, "hut", h.now).Fn(h.w); !errors.Is(err, want) {
		h.t.Errorf("%s: err = %v, want %v", who, err, want)
	}
}

// overNoGame ends a watch without the game, which brings nothing.
func overNoGame(who sim.ActorID, hut sim.VillageObjectID, now time.Time) sim.Command {
	return sim.EndWatchInHut(who, hut, nil, now)
}

func (h *watchHut) fall(at time.Time) {
	h.t.Helper()
	if _, err := sim.FallOutOfWatchHut("hut", "ann", at, h.now).Fn(h.w); err != nil {
		h.t.Fatal(err)
	}
}

func (h *watchHut) moved(want ...string) {
	h.t.Helper()
	if !slices.Equal(h.moves, want) {
		h.t.Errorf("moves = %q, want %q", h.moves, want)
	}
	h.moves = nil
}

func TestWatchHut_OneAtATime(t *testing.T) {
	h := newWatchHut(t)
	h.do(sim.PlayInWatchHut, "ann", nil)
	h.moved("ann up")
	h.do(sim.PlayInWatchHut, "ben", sim.ErrWatchHutInUse)
	h.do(sim.LeaveWatchHut, "ben", nil)
	h.do(overNoGame, "ben", nil)
	h.moved()
	// Hours later she still plays, and nothing has put her out.
	h.after(5 * time.Hour)
	h.do(sim.PlayInWatchHut, "ben", sim.ErrWatchHutInUse)
	if len(*h.delays) != 0 {
		t.Errorf("a fall is waiting while she plays: %v", *h.delays)
	}
	h.do(sim.LeaveWatchHut, "ann", nil)
	h.do(sim.PlayInWatchHut, "ben", nil)
	h.moved("ann down", "ben up")
}

func TestWatchHut_FallsOutAfterTheWatch(t *testing.T) {
	h := newWatchHut(t)
	h.do(sim.PlayInWatchHut, "ann", nil)
	h.do(overNoGame, "ann", nil)
	falls := h.now.Add(sim.WatchHutLinger)
	h.after(time.Second)
	h.do(overNoGame, "ann", nil) // said twice: the first counts
	if len(*h.delays) != 1 {
		t.Fatalf("falls waiting: %v, want one", *h.delays)
	}
	h.do(sim.PlayInWatchHut, "ben", sim.ErrWatchHutInUse) // not yet
	h.after(sim.WatchHutLinger)
	h.fall(falls)
	h.fall(falls)
	h.moved("ann up", "ann fell")
	h.do(sim.PlayInWatchHut, "ben", nil)
	h.moved("ben up")
}

// Another watch: the fall that waited is off.
func TestWatchHut_AnotherWatch(t *testing.T) {
	h := newWatchHut(t)
	h.do(sim.PlayInWatchHut, "ann", nil)
	h.do(overNoGame, "ann", nil)
	falls := h.now.Add(sim.WatchHutLinger)
	h.after(time.Second)
	h.do(sim.PlayInWatchHut, "ann", nil)
	h.after(sim.WatchHutLinger)
	h.fall(falls)
	h.moved("ann up")
}

// Nobody is kept out by a player who is not there any more, and the clients hear of it.
func TestWatchHut_WhoIsGoneHoldsNothing(t *testing.T) {
	for name, gone := range map[string]func(*watchHut){
		"closed the page": func(h *watchHut) { h.w.Actors["ann"].LastPCSeenAt = nil },
		"walked away":     func(h *watchHut) { h.w.Actors["ann"].Pos.X = 40 },
		"went to bed":     func(h *watchHut) { h.w.Actors["ann"].SleepingUntil = &h.now },
		"went indoors":    func(h *watchHut) { h.w.Actors["ann"].InsideStructureID = "inn" },
	} {
		t.Run(name, func(t *testing.T) {
			h := newWatchHut(t)
			h.do(sim.PlayInWatchHut, "ann", nil)
			h.do(overNoGame, "ann", nil)
			falls := h.now.Add(sim.WatchHutLinger)
			gone(h)
			h.do(sim.PlayInWatchHut, "ben", nil)
			h.fall(falls)
			h.moved("ann up", "ann down", "ben up")
		})
	}
	// Nobody waits for the hut: the sweep ends her stay, and coming back does not put her up again.
	s := newWatchHut(t)
	s.do(sim.PlayInWatchHut, "ann", nil)
	sweep := func() {
		if _, err := sim.SweepStalePCPresence(s.now).Fn(s.w); err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	s.moved("ann up")
	s.w.Actors["ann"].Pos.X = 40
	sweep()
	s.w.Actors["ann"].Pos.X = 10
	s.do(sim.PlayInWatchHut, "ben", nil)
	s.moved("ann down", "ben up")
	// She is let go without a fall.
	h := newWatchHut(t)
	h.do(sim.PlayInWatchHut, "ann", nil)
	h.do(overNoGame, "ann", nil)
	h.w.Actors["ann"].Pos.X = 40
	h.fall(h.now.Add(sim.WatchHutLinger))
	h.moved("ann up", "ann down")
}

func TestWatchHut_Refusals(t *testing.T) {
	h := newWatchHut(t)
	if _, err := sim.PlayInWatchHut("ann", "shed", h.now).Fn(h.w); !errors.Is(err, sim.ErrNotWatchHut) {
		t.Errorf("a shed: %v", err)
	}
	h.w.Actors["ann"].Pos.X = 40
	h.do(sim.PlayInWatchHut, "ann", sim.ErrWatchHutOutOfReach)
	h.w.Actors["ann"].Pos.X = 10
	h.do(sim.PlayInWatchHut, "ann", nil)
	if _, err := sim.PlayInWatchHut("ann", "hut2", h.now).Fn(h.w); err != nil {
		t.Error(err)
	}
	h.do(sim.PlayInWatchHut, "ben", nil) // she is up in the other one now
	h.moved("ann up", "ann down", "ann up", "ben up")
}
