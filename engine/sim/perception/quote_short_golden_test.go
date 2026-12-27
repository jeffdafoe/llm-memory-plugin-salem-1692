package perception

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_short_golden_test.go — LLM-1598: what somebody reads of an offer that his purse does
// not cover, and LLM-1597: of one that only his bed-and-board coins cover.

const (
	shortCarter = sim.ActorID("vstr-90d2918d")
	shortLewis  = sim.ActorID("lewis")
	shortJohn   = sim.ActorID("john")
	shortTavern = sim.StructureID("tavern")
)

func shortKinds() map[sim.ItemKind]*sim.ItemKindDef {
	eases := func(need sim.NeedKey, n int) []sim.ItemSatisfaction {
		return []sim.ItemSatisfaction{{Attribute: need, Immediate: n}}
	}
	return map[sim.ItemKind]*sim.ItemKindDef{
		"stew":        {Name: "stew", DisplayLabelSingular: "bowl of stew", DisplayLabelPlural: "bowls of stew", Satisfies: eases("hunger", 4)},
		"cider":       {Name: "cider", DisplayLabelSingular: "mug of cider", DisplayLabelPlural: "mugs of cider", Satisfies: eases("thirst", 4)},
		"journeycake": {Name: "journeycake", DisplayLabelSingular: "journeycake", DisplayLabelPlural: "journeycakes", Capabilities: []string{"portable"}, Satisfies: eases("hunger", 4)},
		"nail":        {Name: "nail", DisplayLabelSingular: "nail", DisplayLabelPlural: "nails"},
		"firewood":    {Name: "firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "bundles of firewood"},
	}
}

// shortOffer is one offer that John makes, standing or just now made.
type shortOffer struct {
	lines       []sim.QuoteLine
	amount      int
	eatHere     bool
	makeToOrder bool
	justMade    bool
}

// tavernOffersScenario is a buyer in the Tavern with John Ellis, who has made him offers.
func tavernOffersScenario(buyer sim.ActorID, tune func(*sim.ActorSnapshot), offers ...shortOffer) func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		now := 18*60 + 23
		published := time.Date(2026, 12, 26, 23, 23, 0, 0, time.UTC)
		known := map[string]sim.Acquaintance{"John Ellis": {}, "Lewis Walker": {}, "Master Whitcombe the carter": {}}
		carter := &sim.ActorSnapshot{
			Kind: sim.KindNPCShared, DisplayName: "Master Whitcombe the carter", State: sim.StateIdle,
			Needs: map[sim.NeedKey]int{"hunger": 10, "thirst": 8}, Inventory: map[sim.ItemKind]int{},
			VisitorState: &sim.VisitorState{
				Archetype: sim.CarterArchetype, Origin: "Ipswich", Disposition: "wry", Phase: sim.VisitorPhaseLodging,
			},
		}
		lewis := &sim.ActorSnapshot{
			Kind: sim.KindNPCShared, DisplayName: "Lewis Walker", State: sim.StateIdle, HomeStructureID: "cottage",
			Needs: map[sim.NeedKey]int{"hunger": 10}, Inventory: map[sim.ItemKind]int{},
		}
		john := &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: "John Ellis", Role: "tavernkeeper", State: sim.StateIdle, WorkStructureID: shortTavern,
			Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{"stew": 9, "cider": 9, "journeycake": 9, "nail": 30},
			BusinessownerState: &sim.BusinessownerState{Flavor: "tavernkeeper"},
		}
		actors := map[sim.ActorID]*sim.ActorSnapshot{shortCarter: carter, shortLewis: lewis, shortJohn: john}
		members := map[sim.ActorID]struct{}{}
		for id, a := range actors {
			a.InsideStructureID, a.CurrentHuddleID, a.Acquaintances = shortTavern, "h1", known
			members[id] = struct{}{}
		}
		tune(actors[buyer])
		snap := &sim.Snapshot{
			PublishedAt: published, LocalMinuteOfDay: &now, NeedThresholds: sim.NeedThresholds{}, ItemKinds: shortKinds(), Actors: actors,
			Quotes: map[sim.QuoteID]*sim.SceneQuote{}, Scenes: map[sim.SceneID]*sim.Scene{},
			Huddles:    map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: members}},
			Structures: map[sim.StructureID]*sim.Structure{shortTavern: plainStructure(shortTavern, "Tavern")},
			VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
				"tavern": {ID: "tavern", Tags: []string{sim.TagBusiness, sim.VisitorTagTavern}},
			},
		}
		var warrants []sim.WarrantMeta
		for i, o := range offers {
			id := sim.QuoteID(i + 2)
			snap.Quotes[id] = &sim.SceneQuote{
				ID: id, SceneID: "sc1", SellerID: shortJohn, TargetBuyer: buyer, Lines: o.lines, Amount: o.amount, ConsumeNow: o.eatHere,
				MakeToOrder: o.makeToOrder, State: sim.SceneQuoteStateActive, CreatedAt: published.Add(-time.Minute), ExpiresAt: published.Add(10 * time.Minute),
			}
			if o.justMade {
				warrants = append(warrants, sim.WarrantMeta{TriggerActorID: shortJohn, OccurredAt: published, Reason: sim.SceneQuoteTargetedWarrantReason{
					QuoteID: id, SellerID: shortJohn, Lines: o.lines, Amount: o.amount, ConsumeNow: o.eatHere, MakeToOrder: o.makeToOrder,
				}})
			}
		}
		return snap, buyer, warrants
	}
}

// coinsOf sets a traveler's wallet, what is left of his budget, and what of that he keeps for
// bed and board.
func coinsOf(wallet, budget, kept int) func(*sim.ActorSnapshot) {
	return func(a *sim.ActorSnapshot) {
		a.Coins, a.VisitorState.SpendBudget, a.VisitorState.KeptForBoard = wallet, budget, kept
	}
}

func init() {
	supper := shortOffer{lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}, {ItemKind: "cider", Qty: 1}}, amount: 10, eatHere: true}
	supperNow := supper
	supperNow.justMade = true
	nails := shortOffer{lines: []sim.QuoteLine{{ItemKind: "nail", Qty: 10}}, amount: 10}
	stew := shortOffer{lines: []sim.QuoteLine{{ItemKind: "stew", Qty: 1}}, amount: 6, eatHere: true}
	cakes := shortOffer{lines: []sim.QuoteLine{{ItemKind: "journeycake", Qty: 2}}, amount: 4}
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "carter_spent_out_offered_supper",
			summary: "LLM-1598: the live scene of 2026-12-26 at the Tavern. Master Whitcombe has spent his buying purse, and a " +
				"10-coin supper stands in his name. Live the line told him to call pay_with_item with amount 10, and he was " +
				"refused twelve times. The golden pins that it says he has not the coin, names no call, and lets it pass: he " +
				"has no goods left to trade.",
			build: tavernOffersScenario(shortCarter, coinsOf(20, 0, 0), supper),
		},
		perceptionScenario{
			name: "carter_spent_out_offered_supper_just_now",
			summary: "LLM-1598: the same supper, offered this minute, with a bundle of firewood in his cart. The warrant line " +
				"says the same as the standing one, and names the way that is open to him: goods in trade.",
			build: tavernOffersScenario(shortCarter, func(a *sim.ActorSnapshot) {
				coinsOf(20, 0, 0)(a)
				a.Inventory["firewood"] = 2
			}, supperNow),
		},
		perceptionScenario{
			name: "visitor_bed_and_board_left_offered_goods_and_food",
			summary: "LLM-1597, LLM-1598: a carter with nothing but 16 coins for bed and board, and three offers before him. The " +
				"nails are not for those coins. The stew is, and its line is the ordinary one. The journeycakes are offered to " +
				"carry off, which those coins do not pay for, and the line says that they do if he has them here himself.",
			build: tavernOffersScenario(shortCarter, coinsOf(36, 16, 16), nails, stew, cakes),
		},
		perceptionScenario{
			name: "villager_two_coins_short_of_an_offer",
			summary: "LLM-1598: the rule holds for villagers. Lewis Walker has 8 coins, and a 10-coin supper stands in his name. " +
				"He reads that he has not the coin for it and that he may ask for a part of it with what he has.",
			build: tavernOffersScenario(shortLewis, func(a *sim.ActorSnapshot) { a.Coins = 8 }, supper),
		},
		perceptionScenario{
			name: "villager_short_of_a_lot_made_to_order",
			summary: "LLM-1598: 40 nails to be made for 12 coins, and Lewis Walker has 8. An order takes a part now and the rest " +
				"later, so the line names the deposit that he can pay. It speaks of no goods: an order is for coin alone.",
			build: tavernOffersScenario(shortLewis, func(a *sim.ActorSnapshot) {
				a.Coins = 8
				a.Inventory["firewood"] = 2
			}, shortOffer{lines: []sim.QuoteLine{{ItemKind: "nail", Qty: 40}}, amount: 12, makeToOrder: true}),
		},
	)
}

var (
	// A call that takes a quote, up to the end of the sentence.
	quoteCallPattern = regexp.MustCompile(`pay_with_item with quote_id (\d+)[^.]*`)
	// Any amount that a line gives for a pay call.
	payAmountPattern = regexp.MustCompile(`(?:pay_with_item|pay_wage)[^.]*?\bamount (?:up to )?(\d+)`)
	depositPattern   = regexp.MustCompile(`\bdeposit (\d+)`)
	amountPattern    = regexp.MustCompile(`\bamount (\d+)`)
)

// TestGoldensNeverAskForCoinsHeCannotSpend — LLM-1598, over the whole matrix: no prompt tells
// its subject to pay an amount that he cannot spend. A named quote is held against what he can
// put into that very purchase; for any other call it is all he can spend.
func TestGoldensNeverAskForCoinsHeCannotSpend(t *testing.T) {
	quotes, others := 0, 0
	for _, sc := range perceptionScenarios {
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			a := snap.Actors[actorID]
			if a == nil {
				return
			}
			offers := map[sim.QuoteID]*sim.SceneQuote{}
			for id, q := range snap.Quotes {
				offers[id] = q
			}
			for _, w := range warrants {
				if r, ok := w.Reason.(sim.SceneQuoteTargetedWarrantReason); ok {
					offers[r.QuoteID] = &sim.SceneQuote{Lines: r.Lines, Amount: r.Amount, ConsumeNow: r.ConsumeNow, ConsumerIDs: r.ConsumerIDs}
				}
			}
			for _, line := range strings.Split(renderScenario(sc), "\n") {
				for _, m := range payAmountPattern.FindAllStringSubmatch(line, -1) {
					call := m[0]
					if quoteCallPattern.MatchString(call) {
						continue // below
					}
					others++
					if n, _ := strconv.Atoi(m[1]); n > a.SpendableCoins(sim.CoinForBoard) {
						t.Errorf("he can spend %d, and reads: %s", a.SpendableCoins(sim.CoinForBoard), call)
					}
				}
				for _, m := range quoteCallPattern.FindAllStringSubmatch(line, -1) {
					call := m[0]
					id, _ := strconv.Atoi(m[1])
					q, amount := offers[sim.QuoteID(id)], amountPattern.FindStringSubmatch(call)
					if q == nil || amount == nil {
						t.Errorf("a take of no known offer, or with no amount: %s", call)
						continue
					}
					quotes++
					due, _ := strconv.Atoi(amount[1])
					if dep := depositPattern.FindStringSubmatch(call); dep != nil {
						due, _ = strconv.Atoi(dep[1])
					}
					eat := q.ConsumeNow || strings.Contains(call, "consume_now true")
					for _, ln := range q.Lines {
						eat = eat || snap.ItemKinds[ln.ItemKind].EatHereOnly()
					}
					if can := a.SpendableCoins(sim.SaleCoinUse(snap.ItemKinds, a.Needs, actorID, q.Lines, eat, q.ConsumerIDs)); due > can {
						t.Errorf("he can put %d into it, and reads: %s", can, call)
					}
				}
			}
		})
	}
	if quotes < 8 || others < 1 {
		t.Fatalf("%d takes and %d other payments read in the matrix: the patterns no longer match the lines", quotes, others)
	}
}

// A counter whose price he cannot pay is not there to be taken.
func TestCounterBeyondThePurse(t *testing.T) {
	render := func(coins int) string {
		snap, buyer, _ := tavernOffersScenario(shortLewis, func(a *sim.ActorSnapshot) { a.Coins = coins })()
		snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{7: {
			ID: 7, BuyerID: buyer, SellerID: shortJohn, ItemKind: "stew", Qty: 1, ConsumeNow: true, Amount: 4, CounterAmount: 9,
			State: sim.PayLedgerStateCountered, SceneID: "sc1", HuddleID: "h1", ResolvedAt: snap.PublishedAt.Add(-time.Minute),
		}}
		return combinedPrompt(Render(Build(snap, buyer, nil), DefaultRenderConfig()))
	}
	const take = "To take a counter, make a fresh offer at their terms"
	if short := render(6); strings.Contains(short, take) || !strings.Contains(short, "You have only 6 coins for this, so you cannot take it at that.") ||
		!strings.Contains(short, "in_response_to") {
		t.Errorf("9 asked of 6 coins:\n%s", short)
	}
	if can := render(9); !strings.Contains(can, take) || strings.Contains(can, "cannot take it") {
		t.Errorf("9 asked of 9 coins:\n%s", can)
	}
}
