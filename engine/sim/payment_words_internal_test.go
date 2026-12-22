package sim

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"
)

// payment_words_internal_test.go — LLM-1425. Every line that names what was paid, given
// or bought: coins alone read as they always did, and goods have the catalog's words.

func wordsCatalog() map[ItemKind]*ItemKindDef {
	good := func(kind ItemKind, singular, plural string) *ItemKindDef {
		return &ItemKindDef{Name: kind, DisplayLabel: string(kind), DisplayLabelSingular: singular, DisplayLabelPlural: plural}
	}
	return map[ItemKind]*ItemKindDef{
		"iron":        good("iron", "bar of iron", "bars of iron"),
		"water":       good("water", "flask of water", "flasks of water"),
		"flour":       good("flour", "sack of flour", "sacks of flour"),
		"meat":        good("meat", "cut of meat", "cuts of meat"),
		"stew":        good("stew", "bowl of stew", "bowls of stew"),
		"milk":        good("milk", "jug of milk", "jugs of milk"),
		"cheese":      good("cheese", "wedge of cheese", "wedges of cheese"),
		"firewood":    good("firewood", "bundle of firewood", "bundles of firewood"),
		"fried_meat":  good("fried_meat", "fried meat", "fried meat"),
		"nights_stay": good("nights_stay", "night's stay", "nights' stay"),
		"bread":       {Name: "bread", DisplayLabel: "Bread"}, // no counted form
	}
}

func goodsOf(pairs ...any) []ItemKindQty {
	var out []ItemKindQty
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, ItemKindQty{Kind: ItemKind(pairs[i].(string)), Qty: pairs[i+1].(int)})
	}
	return out
}

func saleOf(pairs ...any) []QuoteLine {
	var out []QuoteLine
	for _, g := range goodsOf(pairs...) {
		out = append(out, QuoteLine{ItemKind: g.Kind, Qty: g.Qty})
	}
	return out
}

func TestFormatPayment(t *testing.T) {
	kinds := wordsCatalog()
	for _, tc := range []struct {
		name  string
		kinds map[ItemKind]*ItemKindDef
		coins int
		goods []ItemKindQty
		want  string
	}{
		{"nothing", nil, 0, nil, "nothing"},
		{"one coin, no catalog", nil, 1, nil, "1 coin"},
		{"coins, no catalog", nil, 5, nil, "5 coins"},
		{"coins", kinds, 5, nil, "5 coins"},
		{"one good", kinds, 0, goodsOf("iron", 1), "1 bar of iron"},
		{"several of a good", kinds, 0, goodsOf("iron", 2), "2 bars of iron"},
		{"goods and coins", kinds, 42, goodsOf("water", 6), "6 flasks of water and 42 coins"},
		{"several goods", kinds, 0, goodsOf("iron", 1, "water", 2), "1 bar of iron and 2 flasks of water"},
		{"several goods and a coin", kinds, 1, goodsOf("iron", 1, "water", 2), "1 bar of iron, 2 flasks of water, and 1 coin"},
		{"no counted form", kinds, 0, goodsOf("bread", 2), "2 bread"},
		{"not in the catalog", kinds, 3, goodsOf("horn_comb", 2), "2 horn comb and 3 coins"},
		{"no catalog", nil, 0, goodsOf("horn_comb", 1), "1 horn comb"},
	} {
		if got := FormatPayment(tc.kinds, tc.coins, tc.goods); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The remembered facts of a deal, from both sides.
func TestPayFacts_NameGoodsInCatalogWords(t *testing.T) {
	k := wordsCatalog()
	const hannah, josiah = "Hannah Boggs", "Josiah Thorne"
	iron, ironAndWater := goodsOf("iron", 1), goodsOf("iron", 2, "water", 1)
	flour, lot := saleOf("flour", 1), saleOf("flour", 5, "meat", 2)
	for _, tc := range []struct{ name, got, want string }{
		// No goods in the sentence: as before, to the byte.
		{"accepted, coins", payAcceptedFactText(k, hannah, josiah, 5, 5, nil, nil, 0, "", true), "I paid Josiah Thorne 5 coins."},
		{"accepted, a coin, with words", payAcceptedFactText(k, hannah, josiah, 1, 1, nil, nil, 0, " my thanks ", false), "Hannah Boggs paid me 1 coin for my thanks."},
		{"declined, coins", payDeclinedFactText(k, hannah, josiah, 5, nil, nil, "too low", true), "Josiah Thorne declined my offer of 5 coins. Reason: too low."},
		{"countered, coins", payCounteredFactText(k, hannah, josiah, 5, nil, 7, nil, nil, "a fair price", false), "I countered Hannah Boggs's offer of 5 coins with 7 coins. Note: a fair price."},

		{"accepted, coins for a good", payAcceptedFactText(k, hannah, josiah, 5, 5, nil, flour, 1, "", true), "I paid Josiah Thorne 5 coins for 1 sack of flour."},
		{"accepted, goods", payAcceptedFactText(k, hannah, josiah, 0, 0, iron, flour, 1, "", true), "I paid Josiah Thorne 1 bar of iron for 1 sack of flour."},
		{"accepted, goods and coins for a lot", payAcceptedFactText(k, hannah, josiah, 3, 3, iron, lot, 1, "the winter", false),
			"Hannah Boggs paid me 1 bar of iron and 3 coins for 5 sacks of flour and 2 cuts of meat for the winter."},
		{"accepted, for three people", payAcceptedFactText(k, hannah, josiah, 9, 9, nil, saleOf("stew", 2), 3, "", true), "I paid Josiah Thorne 9 coins for 2 bowls of stew × 3."},
		{"accepted, a lot for three people", payAcceptedFactText(k, hannah, josiah, 9, 9, nil, lot, 3, "", true),
			"I paid Josiah Thorne 9 coins for 5 sacks of flour and 2 cuts of meat, for each of 3 people."},
		{"a deposit", payAcceptedFactText(k, hannah, josiah, 15, 5, iron, flour, 1, "", true),
			"I paid Josiah Thorne a deposit of 5 coins toward the 1 bar of iron and 15 coins agreed for 1 sack of flour."},
		{"declined, buyer", payDeclinedFactText(k, hannah, josiah, 3, ironAndWater, flour, "", true),
			"Josiah Thorne declined my offer of 2 bars of iron, 1 flask of water, and 3 coins for 1 sack of flour."},
		{"declined, seller", payDeclinedFactText(k, hannah, josiah, 0, iron, lot, "no", false),
			"I declined Hannah Boggs's offer of 1 bar of iron for 5 sacks of flour and 2 cuts of meat. Reason: no."},
		{"countered, buyer", payCounteredFactText(k, hannah, josiah, 0, iron, 2, ironAndWater, flour, "", true),
			"Josiah Thorne countered my offer of 1 bar of iron for 1 sack of flour with 2 bars of iron, 1 flask of water, and 2 coins."},
		{"countered, seller", payCounteredFactText(k, hannah, josiah, 4, nil, 0, iron, lot, "or go", false),
			"I countered Hannah Boggs's offer of 4 coins for 5 sacks of flour and 2 cuts of meat with 1 bar of iron. Note: or go."},
	} {
		if tc.got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, tc.got, tc.want)
		}
	}
}

// eightGoods is the longest list that the tools take.
func eightGoods() []ItemKindQty {
	return goodsOf("iron", 12, "water", 12, "flour", 12, "meat", 12, "stew", 12, "milk", 12, "cheese", 12, "firewood", 12)
}

// A stored fact has a length limit, and the words are longer than the keys. The part
// that says what the deal was is never cut: it names fewer goods. Only the other party's
// own words at the end can be cut, and the mark shows it.
func TestPayFacts_LongDealIsNotCut(t *testing.T) {
	k, goods := wordsCatalog(), eightGoods()
	var lot []QuoteLine
	for _, g := range goods {
		lot = append(lot, QuoteLine{ItemKind: g.Kind, Qty: g.Qty})
	}
	const hannah, josiah = "Hannah Boggs", "Josiah Thorne"
	longNote := strings.Repeat("word ", 44)
	for _, note := range []string{"", "too low", longNote} {
		for _, buyerSide := range []bool{true, false} {
			for name, fact := range map[string]string{
				"accepted":  payAcceptedFactText(k, hannah, josiah, 99, 9, goods, lot, 3, note, buyerSide),
				"declined":  payDeclinedFactText(k, hannah, josiah, 99, goods, lot, note, buyerSide),
				"countered": payCounteredFactText(k, hannah, josiah, 99, goods, 99, goods, lot, note, buyerSide),
			} {
				stored := NewSalientFact(time.Now(), InteractionPaid, fact).Text
				if !strings.Contains(stored, "other goods") {
					t.Errorf("%s: %q does not say that there were more goods", name, stored)
				}
				if note != longNote {
					if stored != fact {
						t.Errorf("%s: cut to %q", name, stored)
					}
					continue
				}
				if !strings.Contains(stored, "word word") || !strings.HasSuffix(stored, ElisionMarker) {
					t.Errorf("%s: %q, want the cut in the note, and marked", name, stored)
				}
			}
		}
	}
	// A noun can have 64 letters, and then one good on each side is too much already.
	long := strings.Repeat("é", 62)
	k["long"] = &ItemKindDef{Name: "long", DisplayLabel: "long", DisplayLabelSingular: long, DisplayLabelPlural: long + "s"}
	one := goodsOf("long", 2)
	fact := payCounteredFactText(k, hannah, josiah, 5, one, 7, one, saleOf("long", 2), "too low", true)
	if want := "Josiah Thorne countered my offer of goods and 5 coins for goods with goods and 7 coins. Note: too low."; NewSalientFact(time.Now(), InteractionPaid, fact).Text != want {
		t.Errorf("long nouns: stored %q, want %q", NewSalientFact(time.Now(), InteractionPaid, fact).Text, want)
	}
	// It drops no good that has room.
	if got := payDeclinedFactText(k, hannah, josiah, 0, goods, saleOf("iron", 1), "", true); strings.Contains(got, "other goods") || !strings.Contains(got, "12 bundles of firewood") {
		t.Errorf("eight goods fit here, but the fact drops some: %q", got)
	}
	// Coins alone with a long note: the same cut as before the change.
	before := "Josiah Thorne declined my offer of 5 coins. Reason: " + longNote + "."
	if got := payDeclinedFactText(k, hannah, josiah, 5, nil, nil, longNote, true); got != before {
		t.Errorf("coins alone with a long note: %q, want %q", got, before)
	}
}

// wordsWorld is Lewis, who works, and Hannah, who hires. Both keep facts.
func wordsWorld() *World {
	w := &World{ItemKinds: wordsCatalog(), Actors: map[ActorID]*Actor{
		"lewis":  {ID: "lewis", DisplayName: "Lewis Walker", Kind: KindNPCShared},
		"hannah": {ID: "hannah", DisplayName: "Hannah Boggs", Kind: KindNPCShared, Coins: 2},
	}}
	return w
}

// Every end of a job that the two remember, for each kind of wage.
func TestLaborFacts_NameWageInCatalogWords(t *testing.T) {
	ownerCannotPay := &BookingLapse{Outcome: BookingOwnerCannotPay, Payment: "x", Place: "the Inn"}
	for _, end := range []struct {
		name     string
		terminal LaborTerminalState
		by       ActorID
		lapse    *BookingLapse
		want     string // what Lewis remembers, with the wage at %
	}{
		{"paid", LaborTerminalStateCompleted, "lewis", nil, "I worked for Hannah Boggs and earned % for about 1 hour of work."},
		{"unpaid", LaborTerminalStateFailedUnavailable, "lewis", nil, "I worked for Hannah Boggs for about 1 hour but was never paid the % I was owed."},
		{"asked and declined", LaborTerminalStateDeclined, "lewis", nil, "Hannah Boggs declined my offer to work for them for %."},
		{"offered and declined", LaborTerminalStateDeclined, "hannah", nil, "I declined Hannah Boggs's offer of work for %."},
		{"never began", LaborTerminalStateFailedUnavailable, "lewis", ownerCannotPay, "I had promised to work for Hannah Boggs at the Inn, but when it was to begin Hannah Boggs could not pay the % agreed."},
	} {
		for _, wage := range []struct {
			coins int
			goods []ItemKindQty
			want  string
		}{
			{5, nil, "5 coins"},
			{0, goodsOf("milk", 1), "1 jug of milk"},
			{12, goodsOf("milk", 2), "2 jugs of milk and 12 coins"},
			{1, goodsOf("milk", 1, "iron", 2), "1 jug of milk, 2 bars of iron, and 1 coin"},
			{9, eightGoods(), ""}, // too long: checked below
		} {
			w := wordsWorld()
			offer := &LaborOffer{WorkerID: "lewis", EmployerID: "hannah", InitiatedBy: end.by, Reward: wage.coins, RewardItems: wage.goods, DurationMin: 60, lapse: end.lapse}
			recordLaborInteractions(w, offer, end.terminal, end.lapse == nil, time.Now())
			for _, pair := range [][2]ActorID{{"lewis", "hannah"}, {"hannah", "lewis"}} {
				rel := w.Actors[pair[0]].Relationships[pair[1]]
				if rel == nil || len(rel.SalientFacts) != 1 {
					t.Fatalf("%s: %s remembers %+v, want one fact", end.name, pair[0], rel)
				}
				got := rel.SalientFacts[0].Text
				switch {
				case wage.want == "":
					// The longer sentences drop some goods, the shorter ones have room for all.
					if !strings.HasSuffix(got, ".") || !strings.Contains(got, "12 bars of iron, 12 flasks of water, ") || !strings.Contains(got, "and 9 coins") ||
						strings.Contains(got, "other goods") == strings.Contains(got, "firewood") {
						t.Errorf("%s: %s remembers %q, want a whole sentence with the first goods, the coins, and all of the goods or a word for the rest", end.name, pair[0], got)
					}
				case pair[0] == "lewis" && got != strings.ReplaceAll(end.want, "%", wage.want):
					t.Errorf("%s: Lewis remembers %q, want %q", end.name, got, strings.ReplaceAll(end.want, "%", wage.want))
				case !strings.Contains(got, " "+wage.want):
					t.Errorf("%s: %s remembers %q, want %q in it", end.name, pair[0], got, wage.want)
				}
			}
		}
	}
}

// Two goods with nouns of 64 letters in a wage: the fact is whole.
func TestLaborFacts_LongNouns(t *testing.T) {
	w := wordsWorld()
	long := strings.Repeat("é", 62)
	for _, kind := range []ItemKind{"long", "longer"} {
		w.ItemKinds[kind] = &ItemKindDef{Name: kind, DisplayLabel: string(kind), DisplayLabelSingular: long, DisplayLabelPlural: long + "s"}
	}
	offer := &LaborOffer{WorkerID: "lewis", EmployerID: "hannah", InitiatedBy: "lewis", Reward: 9, RewardItems: goodsOf("long", 2, "longer", 2), DurationMin: 60}
	recordLaborInteractions(w, offer, LaborTerminalStateFailedUnavailable, true, time.Now())
	want := "I worked for Hannah Boggs for about 1 hour but was never paid the 2 " + long + "s, other goods, and 9 coins I was owed."
	if got := w.Actors["lewis"].Relationships["hannah"].SalientFacts[0].Text; got != want {
		t.Errorf("Lewis remembers %q, want %q", got, want)
	}
}

// savedNotices is a store with these rows.
type savedNotices struct {
	ChangeNoticesRepo
	rows []StoredNotice
}

func (s savedNotices) LoadAll(context.Context) ([]StoredNotice, error) { return s.rows, nil }

// loadedNoticeLine is what Lewis reads of a saved unpaid-job notice after a start.
func loadedNoticeLine(t *testing.T, w *World, data string) string {
	t.Helper()
	fresh := wordsWorld()
	fresh.ItemKinds = w.ItemKinds
	fresh.repo.ChangeNotices = savedNotices{rows: []StoredNotice{{ActorID: "lewis", Kind: NoticeKindLaborUnpaid, OccurredAt: time.Now(), Data: data}}}
	if err := fresh.rehydrateNoticesOnLoad(context.Background()); err != nil {
		t.Fatal(err)
	}
	notices := fresh.Actors["lewis"].Notices
	if len(notices) != 1 {
		t.Fatalf("%d notices came back from %s, want 1", len(notices), data)
	}
	return notices[0].Data.Line()
}

// The other lines about a wage, and the two refusals that name goods.
func TestWageLines_NameGoodsInCatalogWords(t *testing.T) {
	w := wordsWorld()
	hannah := w.Actors["hannah"]
	for _, wage := range []struct {
		coins int
		goods []ItemKindQty
		want  string
	}{
		{5, nil, "5 coins"},
		{1, nil, "1 coin"},
		{0, goodsOf("milk", 1), "1 jug of milk"},
		{12, goodsOf("milk", 2), "2 jugs of milk and 12 coins"},
		{0, goodsOf("milk", 1, "iron", 2), "1 jug of milk and 2 bars of iron"},
	} {
		res := &LaborResolved{LaborID: 1, WorkerID: "lewis", EmployerID: "hannah", Reward: wage.coins, RewardItems: wage.goods,
			TerminalState: LaborTerminalStateFailedUnavailable, WorkPerformed: true}
		hannah.Coins = 0 // she cannot pay
		hannah.Notices, w.Actors["lewis"].Notices = nil, nil
		RecordLaborUnpaidNotices(w, res)
		lines := map[string]string{
			LaborSettledWorkerNarration(w, "Hannah Boggs", wage.coins, wage.goods):   "Your work for Hannah Boggs is done — you've been paid %, as agreed.",
			LaborSettledEmployerNarration(w, "Lewis Walker", wage.coins, wage.goods): "Lewis Walker's work for you is done — you've paid % for it, as agreed.",
		}
		for _, n := range LaborUnpaidNotices(w, res) {
			want := "You finished the work for Hannah Boggs, but Hannah Boggs could not pay the % agreed for it."
			if n.PartyID == "hannah" {
				want = "Lewis Walker finished the work for you, but you could not pay the % agreed for it."
			}
			lines[n.Text] = want
			// The notice says the same, now and after a restart. What is saved has the keys.
			notices := w.Actors[n.PartyID].Notices
			if len(notices) != 1 {
				t.Fatalf("%s has %d notices, want 1", n.PartyID, len(notices))
			}
			raw, err := json.Marshal(notices[0].Data)
			if err != nil {
				t.Fatal(err)
			}
			loaded := loadedNoticeLine(t, w, string(raw))
			if a := notices[0].Data.Line(); a != n.Text || loaded != n.Text {
				t.Errorf("the notice says %q, and %q after a restart; the row says %q", a, loaded, n.Text)
			}
		}
		if len(lines) != 4 {
			t.Fatalf("lines = %v, want 4", lines)
		}
		for got, want := range lines {
			if want = strings.ReplaceAll(want, "%", wage.want); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
		if got := laborAcceptTerminal(w, &LaborOffer{WorkerID: "lewis", EmployerID: "hannah", Reward: wage.coins, RewardItems: wage.goods}, LaborTerminalStateExpired, time.Now()).Payment; got != wage.want {
			t.Errorf("the accept_work result says %q, want %q", got, wage.want)
		}
	}

	// A row as the engine before this change wrote it.
	if got, want := loadedNoticeLine(t, w, `{"role":"worker","counterparty_name":"Hannah Boggs","reward":2,"reward_items":[{"kind":"milk","qty":1}]}`),
		"You finished the work for Hannah Boggs, but Hannah Boggs could not pay the 1 jug of milk and 2 coins agreed for it."; got != want {
		t.Errorf("an old notice says %q, want %q", got, want)
	}

	hannah.Coins = 2
	if got, want := offerWorkCannotCoverError(w, hannah, &LaborOffer{RewardItems: goodsOf("milk", 2)}).Error(), "you cannot spare the 2 jugs of milk you offered as pay"; !strings.HasPrefix(got, want) {
		t.Errorf("refusal %q, want %q", got, want)
	}
	if got, want := offerWorkCannotCoverError(w, hannah, &LaborOffer{Reward: 9, RewardItems: goodsOf("milk", 1)}).Error(), "you have only 2 coins and cannot spare the 1 jug of milk you offered as pay"; !strings.HasPrefix(got, want) {
		t.Errorf("refusal %q, want %q", got, want)
	}
	for _, tc := range []struct {
		coins int
		goods []ItemKindQty
		want  string
	}{
		{60, nil, "their counter of 60 coins is for all of it: 5 sacks of flour and 2 cuts of meat."},
		{3, goodsOf("iron", 1), "their counter of 1 bar of iron and 3 coins is for all of it: 5 sacks of flour and 2 cuts of meat."},
	} {
		parent := &PayLedgerEntry{Lines: saleOf("flour", 5, "meat", 2), CounterAmount: tc.coins, CounterPayItems: tc.goods}
		if err := partialAnswerRefusal(w, parent, saleOf("flour", 5), tc.coins, tc.goods); err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("refusal %v, want %q", err, tc.want)
		}
	}
}

// What a payment was for: the stored text stays, and a reader gets the words. Text that
// is no goods passes through.
func TestActionLogEntry_ForWords(t *testing.T) {
	k := wordsCatalog()
	for _, tc := range []struct {
		entry ActionLogEntry
		want  string
	}{
		{ActionLogEntry{Text: "5x flour", Bought: goodsOf("flour", 5)}, "5 sacks of flour"},
		{ActionLogEntry{Text: "meat", Bought: goodsOf("meat", 1)}, "1 cut of meat"},
		{ActionLogEntry{Text: "5x flour, meat", Bought: goodsOf("flour", 5, "meat", 1)}, "5 sacks of flour and 1 cut of meat"},
		{ActionLogEntry{Text: "horn_comb", Bought: goodsOf("horn_comb", 1)}, "1 horn comb"},
		{ActionLogEntry{Text: "a night's lodging"}, "a night's lodging"},
		{ActionLogEntry{Text: "2x flour, as I said"}, "2x flour, as I said"}, // a player's own words
		{ActionLogEntry{}, ""},
	} {
		if got := tc.entry.ForWords(k); got != tc.want {
			t.Errorf("%+v is for %q, want %q", tc.entry, got, tc.want)
		}
	}
}

// A villager copies the words that he reads into a tool call. So the lookups of the
// tools must take every form that a payment can have, and give the same good back.
func TestPaymentWords_AreTakenByTheItemLookup(t *testing.T) {
	w := &World{ItemKinds: wordsCatalog()}
	count := regexp.MustCompile(`^\d+ `)
	for kind := range w.ItemKinds {
		for _, qty := range []int{1, 2} {
			words := count.ReplaceAllString(formatPayment(w.ItemKinds, 0, []ItemKindQty{{Kind: kind, Qty: qty}}), "")
			if got, ok := resolveItemKind(w, words); !ok || got != kind { // pay_with_item, sell, produce
				t.Errorf("resolveItemKind(%q) = %q, %v; want %q", words, got, ok, kind)
			}
			if got, ok := resolveToolItemKind(w, "hannah", "give", words); !ok || got != kind { // the goods paid or given
				t.Errorf("resolveToolItemKind(%q) = %q, %v; want %q", words, got, ok, kind)
			}
		}
	}
	paid, err := resolvePayItems(w, "hannah", "counter_pay", []PayItemInput{{Item: "bars of iron", Qty: 2}, {Item: "flask of water", Qty: 1}})
	if err != nil || len(paid) != 2 || paid[0] != (ItemKindQty{Kind: "iron", Qty: 2}) || paid[1] != (ItemKindQty{Kind: "water", Qty: 1}) {
		t.Errorf("resolvePayItems = %+v, %v; want 2 iron and 1 water", paid, err)
	}
}
