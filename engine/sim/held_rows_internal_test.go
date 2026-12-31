package sim

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// held_rows_internal_test.go — LLM-1697: the rows of somebody whom no save has yet wait for one.

// loggedVillage is a loaded village with Hannah in it, and says who is in its log, as "who:number".
func loggedVillage(t *testing.T) (w *World, does func(ActorID), saves func(*CheckpointSnapshot), logHas func(...string)) {
	t.Helper()
	w = NewWorld(Repository{})
	loaded := map[ActorID]*Actor{"hannah": {ID: "hannah", DisplayName: "Hannah Boggs", Kind: KindNPCShared}}
	w.ActorsAreSaved(loaded)
	w.PlaceLoadedActors(loaded)
	sink := &recordingActionLogSink{}
	w.SetActionLogSink(sink)
	does = func(id ActorID) { w.AppendActionLogDurable(durableRow(id)) }
	saves = func(cp *CheckpointSnapshot) {
		t.Helper()
		if _, err := JourneysSaved(cp, time.Now()).Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	logHas = func(want ...string) {
		t.Helper()
		var got []string
		for _, r := range sink.rows {
			got = append(got, fmt.Sprintf("%s:%d", r.ActorID, r.Seq))
		}
		if !slices.Equal(got, want) {
			t.Errorf("the log has %q, want %q", got, want)
		}
	}
	return w, does, saves, logHas
}

func aGuest(w *World, id ActorID) *Actor {
	a := &Actor{ID: id, DisplayName: "John Ellis of Beverly", Kind: KindNPCShared,
		Guest: &GuestMark{VillageID: beverlyID, VillageName: "Beverly", Trip: lewisTrip}}
	w.Actors[id] = a
	return a
}

func TestHeldRows_WaitForTheSave(t *testing.T) {
	w, does, saves, logHas := loggedVillage(t)
	aGuest(w, "john")
	does("john")
	does("hannah")
	does("john")
	logHas("hannah:2")
	cp := w.BuildCheckpointSnapshot()
	does("john") // while the save is written
	logHas("hannah:2")
	saves(cp)
	logHas("hannah:2", "john:1", "john:3", "john:4")
	does("john")
	saves(w.BuildCheckpointSnapshot())
	logHas("hannah:2", "john:1", "john:3", "john:4", "john:5")
}

func TestHeldRows_HeComesWhileTheSaveIsWritten(t *testing.T) {
	w, does, saves, logHas := loggedVillage(t)
	cp := w.BuildCheckpointSnapshot()
	aGuest(w, "john")
	does("john")
	saves(cp)
	logHas()
	saves(w.BuildCheckpointSnapshot())
	logHas("john:1")
}

func TestHeldRows_HeLeavesBeforeTheSave(t *testing.T) {
	w, does, saves, logHas := loggedVillage(t)
	john := aGuest(w, "john")
	does("john")
	delete(w.Actors, "john")
	john.Away = &AwayRecord{Status: AwayLeft, Since: time.Now()}
	w.AwayActors["john"] = john
	does("john")
	saves(w.BuildCheckpointSnapshot())
	logHas("john:1", "john:2")
}

func TestHeldRows_DeletedBeforeTheSave(t *testing.T) {
	w, does, saves, logHas := loggedVillage(t)
	aGuest(w, "john")
	does("john")
	delete(w.Actors, "john")
	saves(w.BuildCheckpointSnapshot())
	logHas()
	if n := len(w.heldRows.rows); n != 0 {
		t.Errorf("%d rows wait for nobody", n)
	}
}

// A new player is not in the database either.
func TestHeldRows_ANewPlayer(t *testing.T) {
	w, does, saves, logHas := loggedVillage(t)
	res, err := CreatePC("wendy", "Wendy Cole", "", time.Now()).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	id := res.(CreatePCResult).ActorID
	does(id)
	logHas()
	saves(w.BuildCheckpointSnapshot())
	logHas(string(id) + ":1")
}

// Who never gets a row in `actor` waits for nothing, and neither does an id that nobody has:
// the database refuses that one, and the log of the engine says so.
func TestHeldRows_WhoDoesNotWait(t *testing.T) {
	w, does, _, logHas := loggedVillage(t)
	w.Actors["vstr-0123abcd"] = &Actor{ID: "vstr-0123abcd", VisitorState: &VisitorState{}}
	does("vstr-0123abcd")
	does("nobody")
	logHas(":1", "nobody:2")
}

// A world without a database holds nothing, also after a save.
func TestHeldRows_NoDatabase(t *testing.T) {
	w, does, saves, logHas := loggedVillage(t)
	w.heldRows.saved = nil // as in a world that pg.LoadWorld did not make
	saves(w.BuildCheckpointSnapshot())
	aGuest(w, "john")
	does("john")
	logHas("john:1")
}

func TestHeldRows_NoSaveSucceeds(t *testing.T) {
	w, does, saves, _ := loggedVillage(t)
	aGuest(w, "john")
	for range maxHeldRows + 10 {
		does("john")
	}
	if h := w.heldRows; len(h.rows) != maxHeldRows || h.dropped != 10 {
		t.Errorf("%d rows wait and %d are dropped", len(h.rows), h.dropped)
	}
	saves(w.BuildCheckpointSnapshot())
	if n := len(w.heldRows.rows); n != 0 {
		t.Errorf("%d rows wait after the save", n)
	}
}
