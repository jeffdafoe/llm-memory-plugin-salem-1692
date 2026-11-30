package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// estate_rate_paid_test.go — LLM-1016: the payer's estate-rate line under the
// purse in "## You".

// TestEstateRatePaidLineForEveryCollection is the cross-scenario invariant: a
// subject whose snapshot carries the day's collection always reads it exactly
// once — the purse line, or, on the turn the collection's change notice shows
// (LLM-1012), the notice line instead — and nobody else reads one. The property
// behind the fix: a purse the constable's rounds made lighter is never left
// without a word for the rest of that day, and is never explained twice.
func TestEstateRatePaidLineForEveryCollection(t *testing.T) {
	const anyLine = "collected the rate on your estate"
	found, foundNoticeTurn := false, false
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		rendered := Render(Build(snap, actorID, warrants), DefaultRenderConfig())
		got := renderScenario(sc)
		a := snap.Actors[actorID]
		if a != nil && a.EstateRatePaidToday != nil {
			found = true
			purse := sim.EstateRatePaidLine(*a.EstateRatePaidToday)
			// The notice for THIS collection, if the prompt actually wrote it
			// (by id, from what Render reports).
			shown := map[sim.NoticeID]bool{}
			for _, id := range rendered.ShownNotices {
				shown[id] = true
			}
			noticeLine := ""
			for _, n := range a.Notices {
				if c, ok := n.Data.(sim.EstateRateCollectedChange); ok && c.Matches(a.EstateRatePaidToday) && shown[n.ID] {
					noticeLine = c.Line()
				}
			}
			told := strings.Count(got, purse)
			if noticeLine != "" {
				foundNoticeTurn = true
				told += strings.Count(got, noticeLine)
			}
			if told != 1 {
				t.Errorf("scenario %q: this collection is told %d times (purse line or its shown notice), want exactly once", sc.name, told)
			}
			continue
		}
		if strings.Contains(got, anyLine) {
			t.Errorf("scenario %q: estate-rate line rendered with no collection on record", sc.name)
		}
	}
	if !found || !foundNoticeTurn {
		t.Errorf("collection scenarios: any=%v notice turn=%v — the invariant must cover both", found, foundNoticeTurn)
	}
}

// TestEstateRate_PriorDayNoticeAndTodaysLineBothShow (LLM-1012): a notice still
// pending from yesterday's collection is a different collection, so it renders
// AND today's purse line stays. Only the notice for the same collection hides
// the purse line.
func TestEstateRate_PriorDayNoticeAndTodaysLineBothShow(t *testing.T) {
	snap, id, _ := keeperEstateRateNoticeTurn()
	a := snap.Actors[id]
	yesterday := a.EstateRatePaidToday.At.Add(-24 * time.Hour)
	a.Notices = []sim.ChangeNotice{{ID: 7, OccurredAt: yesterday, Data: sim.EstateRateCollectedChange{
		Coins: 18, CollectedBy: "Constable Gideon Marsh", At: yesterday,
	}}}
	got := Render(Build(snap, id, nil), DefaultRenderConfig())
	text := got.Text + got.EphemeralText
	if !strings.Contains(text, sim.EstateRatePaidLine(*a.EstateRatePaidToday)) {
		t.Error("today's purse line was hidden by a notice for a different collection")
	}
	if len(got.ShownNotices) != 1 || got.ShownNotices[0] != 7 || !strings.Contains(text, "18 coins from your purse") {
		t.Errorf("yesterday's notice not shown: ShownNotices=%v", got.ShownNotices)
	}
}

// The line sits directly under the purse line it explains.
func TestRenderActor_EstateRateLineFollowsThePurse(t *testing.T) {
	p := &sim.EstateRatePaid{Coins: 20, CollectedBy: "Constable Gideon Marsh"}
	var b strings.Builder
	renderActor(&b, ActorView{Coins: 480, EstateRatePaid: p})
	want := "Coins in your purse: 480.\n" + sim.EstateRatePaidLine(*p) + "\n"
	if !strings.Contains(b.String(), want) {
		t.Errorf("## You = %q, want it to contain %q", b.String(), want)
	}

	b.Reset()
	renderActor(&b, ActorView{Coins: 480})
	if strings.Contains(b.String(), "rate on your estate") {
		t.Errorf("## You without a collection = %q", b.String())
	}
}
