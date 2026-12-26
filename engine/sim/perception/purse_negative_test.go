package perception

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// purse_negative_test.go — LLM-995. A wallet never goes below zero, so the
// purse line has no debt to describe. A negative figure that slipped in by some
// other path reads as an empty purse, for a resident and for a visitor who
// still carries takings: never a bare negative number, never "in debt".
func TestRenderActor_NegativePurseReadsAsEmpty(t *testing.T) {
	cases := []struct {
		name string
		av   ActorView
		want string
	}{
		{"resident, no goods", ActorView{State: sim.StateIdle, Coins: -12},
			"Coins in your purse: 0 — you have no coins to spend, so you cannot pay for anything until you earn some."},
		{"visitor with takings", ActorView{State: sim.StateIdle, Coins: -5, VisitorTakings: 30},
			"Coins in your purse: 30 — but all of it is the trip's takings, bound for home. Your buying purse for this journey is spent"},
	}
	for _, c := range cases {
		var b strings.Builder
		renderActor(&b, c.av)
		out := b.String()
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: purse line missing or wrong:\n%s\nwant it to contain %q", c.name, out, c.want)
		}
		if strings.Contains(out, "Coins in your purse: -") || strings.Contains(out, "of which -") {
			t.Errorf("%s: renders a bare negative purse:\n%s", c.name, out)
		}
		if strings.Contains(out, "debt") {
			t.Errorf("%s: says debt, but a wallet never goes below zero:\n%s", c.name, out)
		}
	}
}

// TestRenderActor_VisitorPurseSumSaturates (LLM-996): a visitor's coins plus
// takings past MaxInt render as MaxInt, never as a wrapped negative purse.
func TestRenderActor_VisitorPurseSumSaturates(t *testing.T) {
	cases := []struct {
		name  string
		av    ActorView
		total string
	}{
		{"just past MaxInt", ActorView{State: sim.StateIdle, Coins: math.MaxInt - 1, VisitorTakings: 5}, strconv.Itoa(math.MaxInt)},
		{"exactly MaxInt", ActorView{State: sim.StateIdle, Coins: math.MaxInt - 5, VisitorTakings: 5}, strconv.Itoa(math.MaxInt)},
		{"ordinary", ActorView{State: sim.StateIdle, Coins: 12, VisitorTakings: 30}, "42"},
	}
	for _, c := range cases {
		var b strings.Builder
		renderActor(&b, c.av)
		out := b.String()
		if !strings.Contains(out, "Coins in your purse: "+c.total+", of which ") {
			t.Errorf("%s: want a purse total of %s:\n%s", c.name, c.total, out)
		}
		if strings.Contains(out, "Coins in your purse: -") {
			t.Errorf("%s: renders a bare negative purse:\n%s", c.name, out)
		}
	}
}

// The purse line with a promised wage in it, with and without takings beside it (LLM-1588).
func TestRenderActor_PromisedWagesInThePurse(t *testing.T) {
	const spent = " You have no coins left to spend on this journey; trade goods you carry if you still want something.\n"
	for _, c := range []struct {
		spendable, wages, takings int
		want                      string
	}{
		{49, 8, 0, "Coins in your purse: 57, of which 49 is left to spend on this trip — the other 8 is set aside for the wages you have promised.\n"},
		{49, 8, 51, "Coins in your purse: 108, of which 49 is left to spend on this trip — 8 is set aside for the wages you have promised, and the other 51 is takings, bound for home.\n"},
		{0, 8, 0, "Coins in your purse: 8 — but all of it is set aside for the wages you have promised." + spent},
		{0, 8, 51, "Coins in your purse: 59 — but 8 is set aside for the wages you have promised, and the other 51 is the trip's takings, bound for home." + spent},
		{-5, math.MaxInt, 51, "Coins in your purse: " + strconv.Itoa(math.MaxInt) + " — but "},
	} {
		var b strings.Builder
		renderActor(&b, ActorView{State: sim.StateIdle, Coins: c.spendable, PromisedWages: c.wages, VisitorTakings: c.takings})
		if !strings.Contains(b.String(), c.want) {
			t.Errorf("%+v rendered:\n%s", c, b.String())
		}
	}
}
