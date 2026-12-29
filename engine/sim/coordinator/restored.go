package coordinator

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// restored.go — was this village restored from a backup (LLM-1546)?
//
// Then it has forgotten what happened since the backup. Somebody who left on a journey is at
// home again in it, and he is a guest in the other village too, until his lease there ends.
// Whoever restores a village is asked to wait before he starts it, and a step like that is
// forgotten. So the coordinator holds its roads shut that long, and says why.
//
// Each save of a village has a higher number than the one before it. The number is in the
// same transaction as the village, so a backup has the number of what is in it. An engine
// that starts from a lower number than the last one had was restored.
//
// The numbers of two starts are compared, and not the numbers of two reports: an engine that
// comes back while the coordinator is down has passed the old number when they meet again.
//
// When the coordinator's own database was restored, the numbers in it are old too, and tell
// nothing. Then the roads of all villages stay shut that long (Store.locked).
//
// Accepted: a report comes a few seconds after the save, and the table has it a minute after
// that. A backup from just these moments is not noticed.

// LastRun is what is known of the last run of a village's engine.
type LastRun struct {
	Run  string    // "" if none ever said
	Save int64     // the number of its last save
	Seen time.Time // when it was last connected
	// Hold is until when the roads stay shut after the village went back. It stays when the
	// restored engine starts once more: by then it can have saved past the old number, and is
	// still the village that has forgotten.
	Hold time.Time
}

// wentBack is a sanityCheck. After the wait the village is taken as it is.
func (h *hub) wentBack(v *village, r wire.Report) string {
	last, now := &v.LastRun, h.diary.now()
	if saysRun(r) && last.Run != "" && r.Run != last.Run && *r.LoadedSave < last.Save {
		if until := last.Seen.Add(wire.RestoreWait); until.After(last.Hold) {
			last.Hold = until
		}
	}
	if !now.Before(last.Hold) {
		return ""
	}
	// The moment and not how long it is until then: the engine logs a message that is new.
	opens := last.Hold.UTC().Format("15:04:05")
	if !last.Hold.After(last.Seen.Add(wire.RestoreWait)) {
		return fmt.Sprintf("the village has gone back in time, to before its save %d. Was it restored from a backup? Its roads can open at %s UTC", last.Save, opens)
	}
	// Store.locked has set it, for all villages.
	return fmt.Sprintf("the database of the coordinator is not the one of its last change. Was it restored from a backup? The roads can open at %s UTC", opens)
}

func saysRun(r wire.Report) bool {
	return idShape.MatchString(r.Run) && r.LoadedSave != nil && r.Save != nil
}

// seen writes down that the engine of a village is connected now, unless it must wait. It
// needs the hub's lock.
func (h *hub) seen(l *link) {
	if !saysRun(l.report) || h.wentBack(l.village, l.report) != "" {
		return
	}
	now := LastRun{Run: l.report.Run, Save: *l.report.Save, Seen: h.diary.now(), Hold: l.village.Hold}
	if now.Run == l.village.Run {
		now.Save = max(now.Save, l.village.Save)
	}
	l.village.LastRun = now
}

// queueLastRuns adds the last runs to what the diary writes. They do not go through
// Store.change: a new stamp for each save, and a crash at the wrong moment, would make the
// keys of all villages invalid. It needs the hub's lock.
func (h *hub) queueLastRuns(batch *pgx.Batch) {
	for _, v := range h.villages {
		if v.link != nil {
			h.seen(v.link)
		}
		if v.LastRun.Run != "" {
			// A write that was given up can be done after the next one.
			batch.Queue(`INSERT INTO last_run (village, run, save, seen, hold) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (village) DO UPDATE SET run = EXCLUDED.run, save = EXCLUDED.save, seen = EXCLUDED.seen, hold = EXCLUDED.hold
				WHERE last_run.seen <= EXCLUDED.seen`,
				v.Row, v.LastRun.Run, v.LastRun.Save, v.LastRun.Seen, v.LastRun.Hold)
		}
	}
}
