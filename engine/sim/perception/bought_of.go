package perception

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// bought_of.go — LLM-1462: telling a villager who he bought a carried good of.
//
// Constable Gideon Marsh bought a sack of salt from Prudence Ward, forgot it, made up
// where it came from and saved that as memory. The pack line now names the seller, and
// recall and memorize say the same when a query or a note names the good.
//
// The engine keeps the purchase only while it must be true (sim/bought_from.go). What
// is left to decide here is when to speak:
//   - not for a good of his trade (RestockPolicy.Manages: made, picked, resold or
//     worked with). That is shop stock, and he knows where his stock comes from;
//   - not for a visitor. What a peddler or a factor buys here is his trade.

// RecallPurchase is one carried good that the actor bought, in the parts recall and
// memorize build their sentences from.
type RecallPurchase struct {
	Good    string   // "the sack of salt you carry", "the 2 shovels you carry"
	Pronoun string   // "it" or "them"
	Of      string   // "of Prudence Ward on Friday", or without the day
	Names   []string // what a query or a note may call the good
}

// purchaseOf is "of Prudence Ward on Friday" for a good the actor carries and bought,
// "of Prudence Ward" when he bought it at more than one time, or "" when the engine has
// nothing to say.
func purchaseOf(snap *sim.Snapshot, a *sim.ActorSnapshot, kind sim.ItemKind) string {
	p, ok := a.Goods.BoughtOf(kind)
	if !ok || a.Goods.Count(kind) <= 0 || a.VisitorState != nil || a.RestockPolicy.Manages(kind) {
		return ""
	}
	seller := sanitizeInline(p.Seller)
	if seller == "" {
		return ""
	}
	when := boughtWhen(p.At, snap.PublishedAt, snap.VillageLocation)
	if when == "" {
		return "of " + seller
	}
	return fmt.Sprintf("of %s %s", seller, when)
}

// carriedBoughtOf is the purchase clause of the pack line, or "". The clothes on his
// back get none: the line already says "your own clothes".
func carriedBoughtOf(snap *sim.Snapshot, a *sim.ActorSnapshot, kind sim.ItemKind, reason sim.SpokenForReason) string {
	if reason == sim.SpokenForGarment {
		return ""
	}
	of := purchaseOf(snap, a, kind)
	if of == "" {
		return ""
	}
	return "bought " + of
}

// boughtWhen names the day of a purchase in village time: "today", "yesterday", "on
// Friday" for the days of the past week, and from a week on AgoPhrase ("two weeks
// ago"), because a weekday would then name the wrong week. "" for no one time.
func boughtWhen(at, now time.Time, loc *time.Location) string {
	if at.IsZero() || now.IsZero() {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	// Whole calendar days apart, counted in UTC so a clock change cannot shift it.
	day := func(t time.Time) time.Time {
		y, m, d := t.In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	switch days := int(day(now).Sub(day(at)) / (24 * time.Hour)); {
	case days <= 0:
		return "today"
	case days == 1:
		return "yesterday"
	case days < 7:
		return "on " + at.In(loc).Weekday().String()
	default:
		return AgoPhrase(at, now)
	}
}

// BuildRecallPurchases lists the goods the subject carries that he bought, by display
// label. Pure over the snapshot and deterministic, like BuildRecallFacts.
func BuildRecallPurchases(snap *sim.Snapshot, subjectID sim.ActorID) []RecallPurchase {
	if snap == nil {
		return nil
	}
	a := snap.Actors[subjectID]
	if a == nil {
		return nil
	}
	var kinds []sim.ItemKind
	for kind := range a.Goods.Kinds() {
		if _, known := a.Goods.BoughtOf(kind); known {
			kinds = append(kinds, kind)
		}
	}
	sort.Slice(kinds, func(i, j int) bool {
		li, lj := itemDisplayLabel(snap, kinds[i]), itemDisplayLabel(snap, kinds[j])
		if li != lj {
			return li < lj
		}
		return kinds[i] < kinds[j]
	})
	var out []RecallPurchase
	for _, kind := range kinds {
		of := purchaseOf(snap, a, kind)
		if of == "" {
			continue
		}
		out = append(out, recallPurchase(snap, a, kind, of))
	}
	return out
}

func recallPurchase(snap *sim.Snapshot, a *sim.ActorSnapshot, kind sim.ItemKind, of string) RecallPurchase {
	qty := a.Goods.Count(kind)
	label := itemDisplayLabel(snap, kind)
	names := []string{strings.ReplaceAll(string(kind), "_", " "), label}
	noun := label
	if def := snap.ItemKinds[kind]; def != nil {
		names = append(names, def.DisplayLabelSingular, def.DisplayLabelPlural)
		if cn := def.CountNoun(qty); cn != "" {
			noun = cn
		}
	}
	p := RecallPurchase{Good: fmt.Sprintf("the %s you carry", sanitizeInline(noun)), Pronoun: "it", Of: of, Names: names}
	if qty > 1 {
		p.Good = fmt.Sprintf("the %d %s you carry", qty, sanitizeInline(noun))
		p.Pronoun = "them"
	}
	return p
}
