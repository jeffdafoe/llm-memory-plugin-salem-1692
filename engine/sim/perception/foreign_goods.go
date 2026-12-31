package perception

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// foreign_goods.go — LLM-1683. A good of another village has no price here until somebody has
// sold one: the catalog has none for it, and the engine makes none up. A villager who has one, or
// to whom one is offered for his coins, reads just that. Else he takes the first price that he
// hears for the usual one, and the other village is the one that names it.

// buildUnsoldForeignGoods is the goods of other villages that matter to somebody in company, and
// that nobody here has sold yet, by name.
func buildUnsoldForeignGoods(snap *sim.Snapshot, p *Payload, actorSnap *sim.ActorSnapshot, warrants []sim.WarrantMeta) []string {
	if snap == nil || actorSnap == nil || len(p.Surroundings.HuddleMembers) == 0 {
		return nil
	}
	about := map[sim.ItemKind]bool{}
	for kind := range actorSnap.Goods.Kinds() {
		about[kind] = true
	}
	lines := func(ls []sim.QuoteLine) {
		for _, l := range ls {
			about[l.ItemKind] = true
		}
	}
	for _, q := range p.StandingQuotesToMe {
		lines(q.Lines)
	}
	for _, w := range warrants {
		if r, ok := w.Reason.(sim.SceneQuoteTargetedWarrantReason); ok {
			lines(r.Lines)
		}
	}
	for _, o := range PendingPayOffers(*p) {
		for _, g := range o.PayItems { // what somebody would pay him with
			about[g.Kind] = true
		}
	}
	var out []string
	for kind := range about {
		if def := snap.ItemKinds[kind]; def.Learned() && !soldHere(snap, kind) {
			out = append(out, sanitizeInline(sim.WithIndefiniteArticle(def.Singular())))
		}
	}
	slices.Sort(out)
	return out
}

// soldHere reports whether anybody has sold one for coins, as far back as the price book goes.
func soldHere(snap *sim.Snapshot, kind sim.ItemKind) bool {
	for key, sales := range snap.PriceBook {
		if key.Item == kind && sales != nil && slices.ContainsFunc(sales.Snapshot(), func(s sim.PriceObservation) bool { return s.Amount > 0 }) {
			return true
		}
	}
	return false
}

func renderUnsoldForeignGoods(b *strings.Builder, goods []string) {
	if len(goods) == 0 {
		return
	}
	fmt.Fprintf(b, "Nobody has sold %s here yet, so there is no usual price for it: judge for yourself what it is worth to you.\n\n", strings.Join(goods, " or "))
}
