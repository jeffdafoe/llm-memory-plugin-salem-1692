package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// estate_rate_paid_test.go — LLM-1016: the payer's estate-rate line under the
// purse in "## You".

// TestEstateRatePaidLineForEveryCollection is the cross-scenario invariant: a
// subject whose snapshot carries the day's collection always reads the line, and
// nobody else reads one. The property behind the fix: a purse the constable's
// rounds made lighter is never left without a word for the rest of that day.
func TestEstateRatePaidLineForEveryCollection(t *testing.T) {
	const anyLine = "collected the rate on your estate"
	found := false
	for _, sc := range perceptionScenarios {
		snap, actorID, _ := sc.build()
		got := renderScenario(sc)
		a := snap.Actors[actorID]
		if a != nil && a.EstateRatePaidToday != nil {
			found = true
			want := sim.EstateRatePaidLine(*a.EstateRatePaidToday)
			if !strings.Contains(got, "\n"+want+"\n") {
				t.Errorf("scenario %q: collection on record but the line %q is missing", sc.name, want)
			}
			continue
		}
		if strings.Contains(got, anyLine) {
			t.Errorf("scenario %q: estate-rate line rendered with no collection on record", sc.name)
		}
	}
	if !found {
		t.Error("no scenario carries a collection — the invariant tests nothing")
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
