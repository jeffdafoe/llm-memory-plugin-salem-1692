package perception

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// wholesale_ask_golden_test.go — LLM-1486: a wholesale maker reads an ask when
// the village is short of his good (wholesaleAskUnit, market_price.go).
//
// The scene is the live 2026-12-22 one. The village price of iron stands at 9
// and folk snap up all there is. Josiah Thorne offers 30 coins for six bars, the
// 5 a bar he has always paid. Malcolm's own line said only that the shop had
// lately paid him 5, so he took it.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "ironmaster_offered_old_rate_iron_short",
			summary: "LLM-1486: live pricing, iron snapped up at a village price of 9. Josiah stands at the Bloomery and " +
				"offers 30 coins for 6 bars, the 5 a bar he has lately paid. The bar iron line under '## What your " +
				"wares fetch' ends its shortage words with 'so ask Josiah Thorne 6 coins each' (9 x 5/7), above the 5 " +
				"it states.",
			build: ironmasterOfferedOldRateIronShort,
		},
	)
}

// ironShort is the live scene with the figures the ask reads left open: what the
// shop has lately paid him a bar (0 = no sales yet), the market price of iron,
// and the pricing switch.
func ironShort(paidUnit int, iron sim.MarketPrice, assist sim.PricingAssist) *sim.Snapshot {
	const huddle = sim.HuddleID("h1")
	published := time.Date(2026, 12, 22, 18, 2, 0, 0, time.UTC)
	malcolm := ironmaster(map[sim.ItemKind]int{"iron": 6, "bog_ore": 4, "firewood": 3})
	malcolm.Coins = 0
	malcolm.CurrentHuddleID = huddle
	malcolm.Acquaintances = map[string]sim.Acquaintance{"Josiah Thorne": {}}
	snap := bloomerySnapshot(malcolm)
	josiah := snap.Actors[bloomeryJosiahID]
	josiah.Pos = malcolm.Pos
	josiah.InsideStructureID = bloomeryScenarioID
	josiah.CurrentHuddleID = huddle
	snap.VillageObjects["general_store"].OwnerActorID = bloomeryJosiahID
	snap.Actors["ezekiel"] = &sim.ActorSnapshot{Kind: sim.KindNPCStateful, DisplayName: "Ezekiel Crane", Role: "blacksmith", State: sim.StateIdle}
	snap.PublishedAt = published
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{
		huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{ironmasterID: {}, bloomeryJosiahID: {}}},
	}
	snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
		19124: {
			ID: 19124, BuyerID: bloomeryJosiahID, SellerID: ironmasterID, ItemKind: "iron", Qty: 6, Amount: 30,
			State: sim.PayLedgerStatePending, HuddleID: huddle,
			CreatedAt: published.Add(-5 * time.Second), ExpiresAt: published.Add(3 * time.Minute),
		},
	}
	sales := func(buyer sim.ActorID, amount, qty int) *sim.RingBuffer[sim.PriceObservation] {
		ring := sim.NewRingBuffer[sim.PriceObservation](8)
		ring.Push(sim.PriceObservation{BuyerID: buyer, Amount: amount, Qty: qty, Consumers: 1, At: published.Add(-20 * time.Hour)})
		return ring
	}
	snap.PriceBook = map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
		{SellerID: bloomeryJosiahID, Item: "iron"}:     sales("ezekiel", 35, 5),
		{SellerID: bloomeryJosiahID, Item: "firewood"}: sales(ironmasterID, 8, 4),
	}
	if paidUnit > 0 {
		snap.PriceBook[sim.PriceBookKey{SellerID: ironmasterID, Item: "iron"}] = sales(bloomeryJosiahID, 4*paidUnit, 4)
	}
	snap.PricingAssist = assist
	snap.Environment.MarketPrices = map[sim.ItemKind]sim.MarketPrice{"iron": iron}
	return snap
}

var ironAtCeiling = sim.MarketPrice{Price: 9, Rule: "market_up", Limit: "ceiling", Movement: sim.MarketMovementSnappedUp}

func ironmasterOfferedOldRateIronShort() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return ironShort(5, ironAtCeiling, sim.PricingAssistLive), ironmasterID, nil
}

// ironLine is Malcolm's bar iron line under "## What your wares fetch".
func ironLine(t *testing.T, snap *sim.Snapshot) string {
	t.Helper()
	page := combinedPrompt(Render(Build(snap, ironmasterID, nil), DefaultRenderConfig()))
	for _, line := range strings.Split(promptSection(page, "## What your wares fetch"), "\n") {
		if strings.HasPrefix(line, "- Bar iron:") {
			return line
		}
	}
	t.Fatalf("no bar iron line on the page:\n%s", page)
	return ""
}

// TestWholesaleAskUnit is the formula at the live figures of 2026-12-23, its two
// bounds, and each case that stays silent.
func TestWholesaleAskUnit(t *testing.T) {
	short := func(price float64) villagePrice {
		return villagePrice{Unit: max(int(math.Round(price)), 1), Price: price, Movement: sim.MarketMovementSnappedUp}
	}
	tier := func(price float64, m sim.MarketMovement) villagePrice {
		vp := short(price)
		vp.Movement = m
		return vp
	}
	cases := []struct {
		name                                 string
		vp                                   villagePrice
		wholesale, retail, makingsUnit, last int
		want                                 int
	}{
		{"iron: 9 x 5/7 = 6.4", short(9), 5, 7, 4, 5, 6},
		{"rounds to the nearest coin, from the unrounded price", short(7.5), 5, 7, 4, 4, 5},
		{"iron near the top of a 6", short(9.09), 5, 7, 4, 5, 6},

		// Paid above the village price today: silent even if folk snap them up.
		{"flour paid 4, village 2.3", short(2.34), 4, 4, 2, 4, 0},
		{"meat paid 3, village 1.8", short(1.75), 2, 4, 0, 3, 0},
		{"carrots paid 1, village 0.7", short(0.73), 1, 1, 0, 1, 0},

		// Bounds.
		{"makings floor lifts the share", short(9), 5, 7, 8, 5, 8},
		{"makings floor beats the shop's coin", short(6), 5, 7, 7, 5, 7},
		{"flour short: a coin is left for the shop", short(6), 4, 4, 2, 4, 5},
		{"a 1-coin good is never talked up to 2", short(1.5), 1, 1, 0, 1, 0},
		{"a coin is left for the shop with a spread too", short(2.49), 5, 7, 0, 1, 0},

		// Silent.
		{"ask equals the last price", short(9), 5, 7, 4, 6, 0},
		{"ask under the last price", short(9), 5, 7, 4, 7, 0},
		{"steady", tier(9, sim.MarketMovementSteady), 5, 7, 4, 5, 0},
		{"slow", tier(9, sim.MarketMovementSlow), 5, 7, 4, 5, 0},
		{"unsold", tier(9, sim.MarketMovementUnsold), 5, 7, 4, 5, 0},
		{"no tier", tier(9, ""), 5, 7, 4, 5, 0},
		{"no village price", villagePrice{}, 5, 7, 4, 5, 0},
		{"no recipe price", short(9), 0, 0, 4, 5, 0},
	}
	for _, c := range cases {
		if got := wholesaleAskUnit(c.vp, c.wholesale, c.retail, c.makingsUnit, c.last); got != c.want {
			t.Errorf("%s: ask = %d, want %d", c.name, got, c.want)
		}
	}
	// A junk price, read the way the prompt reads it, is capped and never wraps.
	junk, ok := liveVillagePrice(ironShort(5, sim.MarketPrice{Price: math.MaxFloat64, Movement: sim.MarketMovementSnappedUp}, sim.PricingAssistLive), "iron")
	if got := wholesaleAskUnit(junk, 5, 7, 4, 5); !ok || got != math.MaxInt32-1 {
		t.Errorf("junk price: ask = %d (priced %v), want %d", got, ok, math.MaxInt32-1)
	}
}

// TestIronShortAsk states the scene's point on the whole line, and that with
// pricing off or in shadow, or in any other tier, the line has no ask.
func TestIronShortAsk(t *testing.T) {
	const before = "- Bar iron: your own produce — it sells in bulk to Josiah Thorne, whose shop stocks it for the village, not to folk directly. " +
		"Folk have lately paid about 7 coins each in the shops, it costs you about 4 coins each to produce, but the shop has lately paid you about 5 coins each"
	const after = ". Send other buyers to Josiah Thorne."

	if got, want := ironLine(t, ironShort(5, ironAtCeiling, sim.PricingAssistLive)), before+"; folk snap up all there is, so ask Josiah Thorne 6 coins each"+after; got != want {
		t.Errorf("iron short:\ngot  %s\nwant %s", got, want)
	}
	for _, assist := range []sim.PricingAssist{sim.PricingAssistOff, sim.PricingAssistShadow, ""} {
		if got := ironLine(t, ironShort(5, ironAtCeiling, assist)); got != before+after {
			t.Errorf("pricing %q changed the line:\ngot  %s\nwant %s", assist, got, before+after)
		}
	}
	steady := ironAtCeiling
	steady.Movement = sim.MarketMovementSteady
	if got := ironLine(t, ironShort(5, steady, sim.PricingAssistLive)); got != before+after {
		t.Errorf("iron selling steadily:\ngot  %s\nwant %s", got, before+after)
	}
	// A new maker with no sales of his own: the ask is held against the
	// catalog rate his line then states.
	if got := ironLine(t, ironShort(0, ironAtCeiling, sim.PricingAssistLive)); !strings.Contains(got, "the fair bulk rate selling to the shop is about 5 coins each; folk snap up all there is, so ask Josiah Thorne 6 coins each.") {
		t.Errorf("no sales on record: %s", got)
	}
}

// TestIronShortAskDoesNotClimb runs a week of sales: three at the old 5, then
// one after another at the 6 he now asks. The ask stays 6 while his middle sale
// is under it, and once his line states 6 the ask is gone and the line is the
// one a short good had before (whole line compared). It never names a 7. When
// the shop pays 5 again it comes back, at 6.
func TestIronShortAskDoesNotClimb(t *testing.T) {
	const (
		lead = "- Bar iron: your own produce — it sells in bulk to Josiah Thorne, whose shop stocks it for the village, not to folk directly. " +
			"Folk have lately paid about 7 coins each in the shops, it costs you about 4 coins each to produce, but the shop has lately paid you about "
		asks  = " coins each; folk snap up all there is, so ask Josiah Thorne 6 coins each. Send other buyers to Josiah Thorne."
		quiet = " coins each; folk snap up all there is. Send other buyers to Josiah Thorne."
	)
	snap := ironShort(0, ironAtCeiling, sim.PricingAssistLive)
	ring := sim.NewRingBuffer[sim.PriceObservation](16)
	snap.PriceBook[sim.PriceBookKey{SellerID: ironmasterID, Item: "iron"}] = ring
	for i, step := range []struct {
		paid int
		want string
	}{
		{5, "5" + asks}, {5, "5" + asks}, {5, "5" + asks},
		{6, "5" + asks}, {6, "5" + asks},
		{6, "6" + quiet}, // three and three: the middle is 5.5, spoken as 6
		{6, "6" + quiet}, {6, "6" + quiet},
		{5, "6" + quiet}, {5, "6" + quiet}, // five and five
		{5, "5" + asks},
	} {
		ring.Push(sim.PriceObservation{BuyerID: bloomeryJosiahID, Amount: step.paid, Qty: 1, Consumers: 1, At: snap.PublishedAt.Add(time.Duration(i-20) * time.Hour)})
		if got := ironLine(t, snap); got != lead+step.want {
			t.Errorf("after sale %d, at %d:\ngot  %s\nwant %s", i+1, step.paid, got, lead+step.want)
		}
	}
	// Paid above the ask already: the line is left alone.
	if got, want := ironLine(t, ironShort(7, ironAtCeiling, sim.PricingAssistLive)), "the shop has lately paid you about 7"+quiet; !strings.HasSuffix(got, want) {
		t.Errorf("paid 7: want the line to end %q, got %s", want, got)
	}
}

// wholesaleAskPattern reads the last price and the ask off a wholesale line.
var wholesaleAskPattern = regexp.MustCompile(`about (\d+) coins? each(?: \([^)]*\))?; folk snap up all there is, so ask .+? (\d+) coins? each\.`)

// TestGoldensWholesaleAskOnlyRaises is the cross-scenario invariant: whatever
// the village price, a wholesale ask is above the last price on its own line,
// and no other movement tier has one.
func TestGoldensWholesaleAskOnlyRaises(t *testing.T) {
	const marker = ", so ask "
	asks := 0
	for _, sc := range perceptionScenarios {
		for _, tier := range []sim.MarketMovement{sim.MarketMovementSnappedUp, sim.MarketMovementSteady, sim.MarketMovementSlow, sim.MarketMovementUnsold, ""} {
			for _, price := range []float64{0.7, 1.5, 3, 6, 9, 40} {
				snap, actorID, warrants := sc.build()
				snap.PricingAssist = sim.PricingAssistLive
				prices := map[sim.ItemKind]sim.MarketPrice{}
				for item := range snap.Recipes {
					prices[item] = sim.MarketPrice{Price: price, Movement: tier}
				}
				snap.Environment.MarketPrices = prices
				page := combinedPrompt(Render(Build(snap, actorID, warrants, sc.opts...), DefaultRenderConfig()))
				for _, line := range strings.Split(promptSection(page, "## What your wares fetch"), "\n") {
					if !strings.Contains(line, "sells in bulk to") || !strings.Contains(line, marker) {
						continue
					}
					where := fmt.Sprintf("%s (tier %q, village price %v)", sc.name, tier, price)
					if tier != sim.MarketMovementSnappedUp {
						t.Errorf("%s: an ask on a good that is not short:\n%s", where, line)
						continue
					}
					m := wholesaleAskPattern.FindStringSubmatch(line)
					if m == nil {
						t.Errorf("%s: cannot read the ask:\n%s", where, line)
						continue
					}
					last, _ := strconv.Atoi(m[1])
					ask, _ := strconv.Atoi(m[2])
					if ask <= last {
						t.Errorf("%s: ask %d is not above the last price %d:\n%s", where, ask, last, line)
					}
					asks++
				}
			}
		}
	}
	if asks == 0 {
		t.Fatal("no scenario showed a wholesale ask — the invariant is vacuous")
	}
}
