package court

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// dealings_test.go — LLM-1331: what the people he asks are shown of their own trades.

func paid(at time.Time, who, to sim.ActorID, amount float64) sim.CourtRecordRow {
	return sim.CourtRecordRow{At: at, ActorID: who, Kind: sim.ActionTypePaid, Payload: map[string]any{"recipient_actor_id": string(to), "amount": amount}}
}

func (d *courtDayTest) wantShown(want ...string) {
	d.t.Helper()
	if !slices.Equal(d.shown, want) {
		d.t.Errorf("shown:\n  %s\nwant:\n  %s", strings.Join(d.shown, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestHearingShowsTheirOwnDealings(t *testing.T) {
	const josiah = "Josiah Thorne"
	d, _ := oneMatter(t, func(d *courtDayTest) {
		d.records.trades = []sim.CourtRecordRow{paid(clock(9, 0), "josiah", "gideon", 3), paid(clock(9, 5), "josiah", "lewis", 4)}
	}, callsOn(josiah, "What did you pay him?"), func(d *courtDayTest, r llm.Request) (llm.Response, error) {
		// Between two questions there is one more.
		d.records.mu.Lock()
		d.records.trades = append(d.records.trades, paid(clock(12, 0), "gideon", "josiah", 5))
		d.records.mu.Unlock()
		return asksRoom("Who saw it?")(d, r)
	}, rules())
	const morning, noon = " | Today (Tuesday), 9 in the morning: ", " / Today (Tuesday), noon: "
	d.wantShown("josiah"+morning+"You paid Constable Gideon Marsh 3 coins.",
		"gideon"+morning+"Josiah Thorne paid you 3 coins."+noon+"You paid Josiah Thorne 5 coins.",
		"josiah"+morning+"You paid Constable Gideon Marsh 3 coins."+noon+"Constable Gideon Marsh paid you 5 coins.")
	if d.records.noLimit {
		t.Error("the room could wait for ever for the record")
	}
	if len(d.records.asked) != 2 {
		t.Fatalf("%d looks into the record for two questions", len(d.records.asked))
	}
	if a := d.records.asked[0]; !slices.Equal(a.ids, []sim.ActorID{"gideon", "josiah", "lewis"}) ||
		!a.start.Equal(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)) || a.end.Before(clock(12, 0)) || a.end.After(clock(12, 45)) {
		t.Errorf("he looks for %v from %v to %v", a.ids, a.start, a.end)
	}
}

// Without the record the question is asked all the same.
func TestHearingWithoutTheRecord(t *testing.T) {
	d, c := oneMatter(t, func(d *courtDayTest) {
		d.records.trades = []sim.CourtRecordRow{paid(clock(9, 0), "josiah", "gideon", 3)}
		d.records.noTrades = errors.New("the database is away")
		d.answers["Josiah Thorne"] = []string{"Three coins."}
	}, callsOn("Josiah Thorne", "What did you pay him?"), rules())
	d.wantShown("josiah")
	d.wantTold(`Josiah Thorne: "Three coins."`)
	if c.Status != sim.CourtCaseStatusRuled {
		t.Error("no ruling")
	}
}

// Two matters in one court: the lines follow the one that is heard.
func TestHearingDealingsFollowTheMatter(t *testing.T) {
	d := newCourtDay(t, summon(), summon(),
		callsOn("Josiah Thorne", "The first matter."), rules(),
		callsOn("Josiah Thorne", "The second matter."), rules())
	d.file(clock(9, 0), "One thing.", "Josiah Thorne")
	d.file(clock(9, 1), "Another thing.", "Josiah Thorne", "Lewis Walker")
	d.records.trades = []sim.CourtRecordRow{paid(clock(9, 5), "josiah", "lewis", 4)}
	d.tick()
	d.wantShown("josiah", "josiah | Today (Tuesday), 9:05 in the morning: You paid Lewis Walker 4 coins.")
}
