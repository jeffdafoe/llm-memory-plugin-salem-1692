package sim

import "log"

// held_rows.go — LLM-1697: rows of the action log that must wait for their person.
//
// agent_action_log.actor_id has a foreign key to actor(id). The log is written at once, but
// somebody new (a guest from another village, a new player, a villager whom an operator makes)
// has his row in `actor` only with the next save. Until then the database refuses his rows. So
// they wait here, in memory, and go to the log when a save that has him is done.
//
// If the engine dies before that save, he and his rows are lost together.

// maxHeldRows bounds what waits while no save succeeds. The log drops rows too when the
// database does not take them (repo/pg/action_log.go), and has room for more than this many.
const maxHeldRows = 2048

// heldRows is owned by the world goroutine.
type heldRows struct {
	// saved has everybody with a row in the database, as of the last good save. It is nil in a
	// world without a database: nothing waits there.
	saved   map[ActorID]struct{}
	rows    []DurableActionLogRow // in the order of their Seq
	dropped int
}

func actorsWithRows(everybody ...map[ActorID]*Actor) map[ActorID]struct{} {
	out := map[ActorID]struct{}{}
	for _, people := range everybody {
		for id, a := range people {
			if a != nil && a.HasActorRow() {
				out[id] = struct{}{}
			}
		}
	}
	return out
}

// ActorsAreSaved tells the world who has a row in the database at the start. pg.LoadWorld calls
// it before anything can write to the log.
func (w *World) ActorsAreSaved(loaded map[ActorID]*Actor) {
	w.heldRows.saved = actorsWithRows(loaded)
}

// holdRow keeps a row whose person is not saved yet, and reports whether it did. An id that
// nobody here has is not held: the database refuses it, and the log says so.
func (w *World) holdRow(row DurableActionLogRow) bool {
	h := &w.heldRows
	if h.saved == nil || row.ActorID == "" {
		return false
	}
	if _, ok := h.saved[row.ActorID]; ok {
		return false
	}
	if a := w.anyActor(row.ActorID); a == nil || !a.HasActorRow() {
		return false
	}
	if len(h.rows) >= maxHeldRows {
		h.dropped++
		if h.dropped == 1 || h.dropped%256 == 0 {
			log.Printf("sim: %d row(s) of the action log dropped: too many wait for a save", h.dropped)
		}
		return true
	}
	h.rows = append(h.rows, row)
	return true
}

// releaseRows gives the log what waited for a save that has these people. A person who was
// deleted before he was saved takes his rows with him, as the database does with those of
// anybody who is deleted (ON DELETE CASCADE).
func (w *World) releaseRows(saved map[ActorID]struct{}) {
	h := &w.heldRows
	if h.saved == nil {
		return // no database, and nothing waits
	}
	h.saved = saved
	var wait []DurableActionLogRow
	for _, row := range h.rows {
		if _, ok := saved[row.ActorID]; ok {
			if w.actionLogSink != nil {
				_ = w.actionLogSink.Append(w.LifecycleContext(), row)
			}
		} else if w.anyActor(row.ActorID) != nil {
			wait = append(wait, row) // he came after this save was made, and the next one has him
		}
	}
	h.rows = wait
}
