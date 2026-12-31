package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// bought_of_golden_test.go — LLM-1462: who a carried good was bought of.

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "constable_carries_salt_he_bought",
		summary: "LLM-1462: four days ago the constable bought a sack of salt of Prudence Ward. The live prompt said only " +
			"\"sack of salt (x1)\", and he told the village that it came from the well, then from a salt-peddler. The golden " +
			"pins that the pack line names her and the day, and that it says so once, for the salt and not for the waistcoat " +
			"on his back, which he bought too.",
		build: constableCarriesSaltHeBought,
	})
}

func constableCarriesSaltHeBought() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, gideon, warrants := constableAtAVillagersDoor()
	snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
		"salt":      {Name: "salt", DisplayLabel: "Salt", DisplayLabelSingular: "sack of salt", DisplayLabelPlural: "sacks of salt"},
		"waistcoat": {Name: "waistcoat", DisplayLabel: "Waistcoat", DisplayLabelSingular: "waistcoat", DisplayLabelPlural: "waistcoats", WearMinutes: 600},
	}
	a := snap.Actors[gideon]
	a.Goods = sim.GoodsOf(map[sim.ItemKind]int{"salt": 1, "waistcoat": 1})
	a.Goods = a.Goods.WithBought(map[sim.ItemKind]sim.Purchase{
		"salt":      {Seller: "Prudence Ward", At: snap.PublishedAt.Add(-4*24*time.Hour - 6*time.Hour)},
		"waistcoat": {Seller: "Josiah Thorne", At: snap.PublishedAt.Add(-20 * 24 * time.Hour)},
	})
	return snap, gideon, warrants
}

// packLine is the "You are carrying" line of the constable, after change has altered him.
func packLine(change func(a *sim.ActorSnapshot, snap *sim.Snapshot)) string {
	snap, gideon, warrants := constableCarriesSaltHeBought()
	change(snap.Actors[gideon], snap)
	out := combinedPrompt(Render(Build(snap, gideon, warrants), DefaultRenderConfig()))
	_, rest, _ := strings.Cut(out, "You are carrying: ")
	line, _, _ := strings.Cut(rest, "\n")
	return line
}

func TestPackLine_NamesTheSellerOnlyWhenItMay(t *testing.T) {
	named := ", bought of Prudence Ward on Thursday"
	for name, c := range map[string]struct {
		change func(a *sim.ActorSnapshot, snap *sim.Snapshot)
		want   string
	}{
		"bought": {func(*sim.ActorSnapshot, *sim.Snapshot) {}, "sack of salt (x1" + named + ")"},
		"several, of one seller": {func(a *sim.ActorSnapshot, _ *sim.Snapshot) {
			a.Goods.Restore("salt", sim.StoredGood{Qty: 3, Bought: a.Goods.Row("salt").Bought})
		},
			"sacks of salt (x3" + named + ")"},
		"bought at two times": {func(a *sim.ActorSnapshot, _ *sim.Snapshot) {
			a.Goods.Set("salt", 2)
			a.Goods = a.Goods.WithBought(map[sim.ItemKind]sim.Purchase{"salt": {Seller: "Prudence Ward"}})
		}, "sacks of salt (x2, bought of Prudence Ward)"},
		"no record: made, given, or of two sellers": {func(a *sim.ActorSnapshot, _ *sim.Snapshot) {
			a.Goods = a.Goods.WithBought(map[sim.ItemKind]sim.Purchase{"salt": {}})
		},
			"sack of salt (x1)"},
		"shop stock": {func(a *sim.ActorSnapshot, _ *sim.Snapshot) {
			a.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "salt", Source: sim.RestockSourceBuy, Max: 6}}}
		}, "sack of salt (x1"},
		"a visitor": {func(a *sim.ActorSnapshot, _ *sim.Snapshot) { a.VisitorState = &sim.VisitorState{} }, "sack of salt (x1"},
		"the seller has left the village": {func(_ *sim.ActorSnapshot, snap *sim.Snapshot) { delete(snap.Actors, "prudence") },
			"sack of salt (x1" + named + ")"},
		"a seller's name cannot open a section": {func(a *sim.ActorSnapshot, _ *sim.Snapshot) {
			a.Goods = a.Goods.WithBought(map[sim.ItemKind]sim.Purchase{"salt": {Seller: "Asa\n## You", At: a.Goods.Row("salt").Bought.At}})
		}, "sack of salt (x1, bought of Asa ## You on Thursday)"},
	} {
		t.Run(name, func(t *testing.T) {
			got := packLine(c.change)
			if !strings.Contains(got, c.want) {
				t.Errorf("pack line = %q, want %q in it", got, c.want)
			}
			if !strings.Contains(c.want, "bought of") && strings.Contains(got, "bought of") {
				t.Errorf("pack line = %q, want no seller", got)
			}
			if strings.Contains(got, "Josiah") {
				t.Errorf("pack line = %q: the clothes on his back need no seller", got)
			}
		})
	}
}

func TestBoughtWhen(t *testing.T) {
	// 01:30 UTC on Tuesday is still Monday evening in the village.
	salem := time.FixedZone("EST", -5*3600)
	now := time.Date(2026, 12, 22, 1, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{now, "today"},
		{now.Add(time.Minute), "today"}, // a clock a little ahead
		{now.Add(-20 * time.Hour), "today"},
		{now.Add(-21 * time.Hour), "yesterday"},
		{now.Add(-3 * 24 * time.Hour), "on Friday"},
		{now.Add(-6 * 24 * time.Hour), "on Tuesday"},
		{now.Add(-7 * 24 * time.Hour), "a week ago"}, // not "on Monday": that is today
		{now.Add(-15 * 24 * time.Hour), "two weeks ago"},
		{time.Time{}, ""},
	} {
		if got := boughtWhen(c.at, now, salem); got != c.want {
			t.Errorf("boughtWhen(%s) = %q, want %q", c.at, got, c.want)
		}
	}
	if got := boughtWhen(now, time.Time{}, nil); got != "" {
		t.Errorf("no clock: %q, want nothing", got)
	}
}
