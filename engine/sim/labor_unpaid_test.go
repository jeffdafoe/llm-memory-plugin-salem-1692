package sim

import (
	"math"
	"testing"
	"time"
)

// labor_unpaid_test.go — LLM-1014. Who is told about an unpaid finish, and
// with what line. The sweep-driven coverage (both rows, both beats, the
// Completed path unchanged) is in cascade/action_log_labor_unpaid_test.go and
// handlers/labor_settle_reactor_test.go.

func unpaidResolved() *LaborResolved {
	return &LaborResolved{
		LaborID: 3, WorkerID: "anne", EmployerID: "prudence", Reward: 5,
		TerminalState: LaborTerminalStateFailedUnavailable, WorkPerformed: true,
		At: time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC),
	}
}

func unpaidTestWorld() *World {
	w := &World{}
	w.Actors = map[ActorID]*Actor{
		"anne":     {ID: "anne", DisplayName: "Anne Hale", Kind: KindNPCStateful},
		"prudence": {ID: "prudence", DisplayName: "Prudence Ward", Kind: KindNPCStateful},
	}
	return w
}

func TestLaborUnpaidNotices_BothPartiesPresent(t *testing.T) {
	got := LaborUnpaidNotices(unpaidTestWorld(), unpaidResolved())
	if len(got) != 2 {
		t.Fatalf("notices = %+v, want 2", got)
	}
	if n := got[0]; n.PartyID != "anne" || n.Role != "worker" || n.CounterpartyID != "prudence" ||
		n.Text != "You finished the work for Prudence Ward, but Prudence Ward could not pay the 5 coins agreed for it." {
		t.Errorf("worker notice = %+v", n)
	}
	if n := got[1]; n.PartyID != "prudence" || n.Role != "employer" || n.CounterpartyID != "anne" ||
		n.Text != "Anne Hale finished the work for you, but you could not pay the 5 coins agreed for it." {
		t.Errorf("employer notice = %+v", n)
	}
}

// With the employer gone the worker is still told, by the fallback name.
func TestLaborUnpaidNotices_EmployerGone(t *testing.T) {
	w := unpaidTestWorld()
	delete(w.Actors, "prudence")
	got := LaborUnpaidNotices(w, unpaidResolved())
	if len(got) != 1 || got[0].PartyID != "anne" || got[0].CounterpartyName != "" || got[0].CounterpartyID != "" ||
		got[0].Text != "You finished the work for your employer, but your employer could not pay the 5 coins agreed for it." {
		t.Errorf("notices = %+v, want the worker only, with the fallback name and no counterparty id", got)
	}
}

// An employer who could cover the wage did not fail to pay: the sweep resolved
// unpaid on a worker-side receive guard (a purse that would overflow). Neither
// line is true, so nobody is told.
func TestLaborUnpaidNotices_EmployerCouldCoverTellsNobody(t *testing.T) {
	w := unpaidTestWorld()
	w.Actors["prudence"].Coins = 50
	if got := LaborUnpaidNotices(w, unpaidResolved()); len(got) != 0 {
		t.Errorf("notices = %+v, want none", got)
	}
}

// A departed employer recognized as a visitor only by VisitorState (its id is
// not in the visitor mint shape) must not leave its id on the worker's row.
func TestRecordLaborUnpaid_DepartedEmployerLeavesNoID(t *testing.T) {
	w := unpaidTestWorld()
	delete(w.Actors, "prudence")
	sink := &recordingActionLogSink{}
	w.SetActionLogSink(sink)

	RecordLaborUnpaid(w, unpaidResolved())

	rows := durableOfType(sink.rows, ActionTypeLaborUnpaid)
	if len(rows) != 1 || rows[0].ActorID != "anne" {
		t.Fatalf("rows = %+v, want the worker's row only", rows)
	}
	if _, ok := rows[0].Payload["counterparty_actor_id"]; ok {
		t.Errorf("payload = %+v, want no counterparty_actor_id for a counterparty who is gone", rows[0].Payload)
	}
}

// The ring entry reaches the party's own consolidation and no one else's: not
// the other party's, and not a third villager's in the same huddle.
func TestRecordLaborUnpaid_ReachesOnlyEachPartysConsolidation(t *testing.T) {
	w := unpaidTestWorld()
	w.Actors["anne"].CurrentHuddleID = "hud-busy"
	w.Actors["silas"] = &Actor{ID: "silas", DisplayName: "Silas", Kind: KindNPCShared, CurrentHuddleID: "hud-busy"}
	res := unpaidResolved()
	res.At = time.Now().UTC()
	RecordLaborUnpaid(w, res)

	cutoff := res.At.Add(-time.Hour)
	for id, want := range map[ActorID]string{
		"anne":     "You finished the work for Prudence Ward, but Prudence Ward could not pay the 5 coins agreed for it.",
		"prudence": "Anne Hale finished the work for you, but you could not pay the 5 coins agreed for it.",
	} {
		got := snapshotEventsForActor(w, id, cutoff)
		if len(got) != 1 || got[0].ActionType != ActionTypeLaborUnpaid || got[0].Text != want {
			t.Errorf("%s consolidation events = %+v, want only %q", id, got, want)
		}
		if !actorHasEventSince(w, id, cutoff) {
			t.Errorf("actorHasEventSince(%s) = false, want the line to count as activity", id)
		}
	}
	if other := snapshotEventsForActor(w, "silas", cutoff); len(other) != 0 {
		t.Errorf("silas consolidation events = %+v, want none", other)
	}
}

// With the worker gone the shortfall was not the employer's, so nobody is told.
func TestLaborUnpaidNotices_WorkerGone(t *testing.T) {
	w := unpaidTestWorld()
	delete(w.Actors, "anne")
	if got := LaborUnpaidNotices(w, unpaidResolved()); len(got) != 0 {
		t.Errorf("notices = %+v, want none", got)
	}
}

// Every other terminal, including the accept-time FailedUnavailable with no
// work done, is not an unpaid finish.
func TestLaborUnpaidNotices_OnlyTheUnpaidFinish(t *testing.T) {
	w := unpaidTestWorld()
	for _, c := range []struct {
		state LaborTerminalState
		work  bool
	}{
		{LaborTerminalStateCompleted, true},
		{LaborTerminalStateFailedUnavailable, false},
		{LaborTerminalStateDeclined, false},
		{LaborTerminalStateExpired, false},
	} {
		res := unpaidResolved()
		res.TerminalState, res.WorkPerformed = c.state, c.work
		if res.UnpaidFinish() {
			t.Errorf("%s/%t: UnpaidFinish() = true", c.state, c.work)
		}
		if got := LaborUnpaidNotices(w, res); len(got) != 0 {
			t.Errorf("%s/%t: notices = %+v, want none", c.state, c.work, got)
		}
	}
}

// A visitor party is told at its next turn (the warrant subscriber reads the
// notices) but gets no ring entry or durable row: its durable actor id is
// blanked. The other party's row keeps the visitor's name but not its id.
func TestRecordLaborUnpaid_VisitorEmployerGetsNoRow(t *testing.T) {
	w := unpaidTestWorld()
	w.Actors["prudence"].VisitorState = &VisitorState{}
	sink := &recordingActionLogSink{}
	w.SetActionLogSink(sink)

	RecordLaborUnpaid(w, unpaidResolved())

	ring := ringOfType(w, ActionTypeLaborUnpaid)
	if len(ring) != 1 || ring[0].ActorID != "anne" {
		t.Fatalf("ring = %+v, want the worker's entry only", ring)
	}
	rows := durableOfType(sink.rows, ActionTypeLaborUnpaid)
	if len(rows) != 1 || rows[0].ActorID != "anne" {
		t.Fatalf("rows = %+v, want the worker's row only", rows)
	}
	p := rows[0].Payload
	if p["counterparty"] != "Prudence Ward" {
		t.Errorf("payload counterparty = %v, want the visitor's name", p["counterparty"])
	}
	if _, ok := p["counterparty_actor_id"]; ok {
		t.Errorf("payload = %+v, want no counterparty_actor_id for a visitor", p)
	}
	if _, ok := p["reward_items"]; ok {
		t.Errorf("payload = %+v, want no reward_items for a coins-only wage", p)
	}
}

// TestLaborUnpaidNotice_MatchesRowText (LLM-1012): in every who-is-told case,
// the parties told are exactly the ones named here, each gets one durable
// labor_unpaid row (written by the real RecordLaborUnpaid) and one change
// notice, and the notice says exactly what the row says. A second delivery of
// the same resolution records no second notice.
func TestLaborUnpaidNotice_MatchesRowText(t *testing.T) {
	const (
		workerLine   = "You finished the work for Prudence Ward, but Prudence Ward could not pay the 5 coins agreed for it."
		employerLine = "Anne Hale finished the work for you, but you could not pay the 5 coins agreed for it."
		fallback     = "You finished the work for your employer, but your employer could not pay the 5 coins agreed for it."
	)
	cases := []struct {
		name    string
		arrange func(w *World)
		want    map[ActorID]string
	}{
		{"both present", func(w *World) {}, map[ActorID]string{"anne": workerLine, "prudence": employerLine}},
		{"employer gone", func(w *World) { delete(w.Actors, "prudence") }, map[ActorID]string{"anne": fallback}},
		// Absence cannot show whether the work finished, and the employer's
		// holdings did not change: nobody is told (LLM-1014).
		{"worker gone", func(w *World) { delete(w.Actors, "anne") }, map[ActorID]string{}},
		// The employer could pay; the worker's purse would overflow on receipt,
		// so the settle resolved unpaid on the worker-side guard. Neither line is
		// true: nobody is told.
		{"worker receipt overflow", func(w *World) {
			w.Actors["prudence"].Coins = 50
			w.Actors["anne"].Coins = math.MaxInt
		}, map[ActorID]string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := unpaidTestWorld()
			c.arrange(w)
			sink := &recordingActionLogSink{}
			w.SetActionLogSink(sink)
			res := unpaidResolved()
			RecordLaborUnpaid(w, res)
			RecordLaborUnpaidNotices(w, res)
			RecordLaborUnpaidNotices(w, res)

			rows := map[ActorID]string{}
			for _, r := range durableOfType(sink.rows, ActionTypeLaborUnpaid) {
				if _, dup := rows[r.ActorID]; dup {
					t.Errorf("%s: two labor_unpaid rows", r.ActorID)
				}
				rows[r.ActorID], _ = r.Payload["text"].(string)
			}
			if len(rows) != len(c.want) {
				t.Errorf("rows for %v, want exactly %v", rows, c.want)
			}
			for id, line := range c.want {
				if rows[id] != line {
					t.Errorf("%s row text = %q, want %q", id, rows[id], line)
				}
			}
			for id, a := range w.Actors {
				var lines []string
				for _, n := range a.Notices {
					if ch, ok := n.Data.(LaborUnpaidChange); ok {
						lines = append(lines, ch.Line())
					}
				}
				line, told := c.want[id]
				switch {
				case told && (len(lines) != 1 || lines[0] != line || rows[id] != line):
					t.Errorf("%s: notices %q, row %q, want both exactly %q", id, lines, rows[id], line)
				case !told && len(lines) != 0:
					t.Errorf("%s: notices %q, want none", id, lines)
				}
			}
		})
	}
}
