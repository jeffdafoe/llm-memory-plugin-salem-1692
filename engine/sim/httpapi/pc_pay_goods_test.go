package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// LLM-1445: a player pays a villager in goods, through pc/pay and in answer to a
// counter. The rules are sim.PayWithItem's, for everybody; these tests hold them for a
// player, with the words he reads, the frames his client gets and the record.

// goodsWorld is a running world with the player, Hannah and John in one conversation,
// the action log, and the frames its client would get.
type goodsWorld struct {
	*sim.World
	srv    *Server
	mu     sync.Mutex
	frames []WireFrame
	rows   []sim.DurableActionLogRow
}

func (g *goodsWorld) Append(_ context.Context, row sim.DurableActionLogRow) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.rows = append(g.rows, row)
	return nil
}

func newGoodsWorld(t *testing.T) *goodsWorld {
	t.Helper()
	repo, handles := mem.NewRepository()
	kinds := mem.SeedItemKinds()
	add := func(def sim.ItemKindDef) { kinds[def.Name] = &def }
	add(sim.ItemKindDef{Name: "iron", DisplayLabel: "Iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron", Category: sim.ItemCategoryMaterial})
	add(sim.ItemKindDef{Name: "nail", DisplayLabel: "Nail", DisplayLabelSingular: "nail", DisplayLabelPlural: "nails", Category: sim.ItemCategoryMaterial})
	add(sim.ItemKindDef{Name: "shovel", DisplayLabel: "Shovel", DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels", Category: sim.ItemCategoryMaterial})
	add(sim.ItemKindDef{Name: "wool_coat", DisplayLabel: "Wool coat", DisplayLabelSingular: "wool coat", DisplayLabelPlural: "wool coats", Category: "clothing", WearMinutes: 1000})
	add(sim.ItemKindDef{Name: "tent", DisplayLabel: "Tent", DisplayLabelSingular: "tent", DisplayLabelPlural: "tents", Capabilities: []string{sim.CapabilityShelter}})
	add(sim.ItemKindDef{Name: "nights_stay", DisplayLabel: "Night's stay", DisplayLabelSingular: "night's stay", DisplayLabelPlural: "nights' stay", Capabilities: []string{"service", "lodging"}})
	add(sim.ItemKindDef{Name: "wright_repair", DisplayLabel: "Repair", DisplayLabelSingular: "repair", DisplayLabelPlural: "repairs", Capabilities: []string{"service", sim.CapabilityBusinessRepair}})
	handles.ItemKinds.Seed(kinds)
	seller := func(id sim.ActorID, name string, inventory map[sim.ItemKind]int) *sim.Actor {
		return &sim.Actor{ID: id, DisplayName: name, Kind: sim.KindNPCShared, State: sim.StateIdle, LLMAgent: "va-" + string(id),
			Pos: sim.TilePos{X: 3, Y: 4}, CurrentHuddleID: "h1", Coins: 20, Goods: sim.GoodsOf(inventory)}
	}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"pc": {ID: "pc", DisplayName: "Jefferey", Kind: sim.KindPC, State: sim.StateIdle, LoginUsername: "tester",
			Pos: sim.TilePos{X: 3, Y: 4}, CurrentHuddleID: "h1", Coins: 10,
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"iron": 3, "nail": 12, "stew": 1, "wool_coat": 1, "tent": 1, "nights_stay": 1})},
		"hannah": seller("hannah", "Hannah", map[sim.ItemKind]int{"bread": 5, "stew": 5}),
		"john":   seller("john", "John", map[sim.ItemKind]int{"bread": 5}),
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	g := &goodsWorld{World: w, srv: NewServer(w, okAuth{})}
	w.SetActionLogSink(g)
	w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
		if frame, ok := TranslateEvent(evt); ok {
			g.mu.Lock()
			defer g.mu.Unlock()
			g.frames = append(g.frames, frame)
		}
	}))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	cascade.RegisterActionLog(ctx, w)
	go w.Run(ctx)
	g.do(t, func(w *sim.World) error {
		w.Huddles["h1"] = &sim.Huddle{ID: "h1", Members: map[sim.ActorID]struct{}{"pc": {}, "hannah": {}, "john": {}}}
		w.Scenes["sc1"] = &sim.Scene{ID: "sc1", Bound: sim.NewUnboundedBound(), Huddles: map[sim.HuddleID]struct{}{"h1": {}}}
		return nil
	})
	return g
}

func (g *goodsWorld) do(t *testing.T, change func(*sim.World) error) {
	t.Helper()
	if _, err := g.Send(sim.Command{Fn: func(w *sim.World) (any, error) { return nil, change(w) }}); err != nil {
		t.Fatalf("change the world: %v", err)
	}
}

// pay posts to pc/pay and returns the status, the ledger id and the refusal.
func (g *goodsWorld) pay(t *testing.T, body string) (status int, id sim.LedgerID, refusal string) {
	t.Helper()
	rec := post(t, g.srv, "/api/village/pc/pay", body)
	var out struct {
		LedgerID uint64 `json:"ledger_id"`
		Error    string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return rec.Code, sim.LedgerID(out.LedgerID), out.Error
}

// offer is pay for an offer that must stand.
func (g *goodsWorld) offer(t *testing.T, body string) sim.LedgerID {
	t.Helper()
	status, id, refusal := g.pay(t, body)
	if status != http.StatusOK || id == 0 {
		t.Fatalf("pc/pay %s = %d %q, want a standing offer", body, status, refusal)
	}
	return id
}

// holdings is every purse and pack, for "nothing moved".
type holdings map[sim.ActorID]string

func (g *goodsWorld) holdings(t *testing.T) holdings {
	t.Helper()
	out := holdings{}
	g.do(t, func(w *sim.World) error {
		for id, a := range w.Actors {
			out[id] = held(a.Coins, a.Goods.Counts())
		}
		return nil
	})
	return out
}

func held(coins int, inventory map[sim.ItemKind]int) string {
	parts := []string{fmt.Sprintf("%d coins", coins)}
	for _, kind := range slices.Sorted(maps.Keys(inventory)) {
		parts = append(parts, fmt.Sprintf("%s %d", kind, inventory[kind]))
	}
	return strings.Join(parts, ", ")
}

func (g *goodsWorld) wantHoldings(t *testing.T, when string, want holdings) {
	t.Helper()
	got := g.holdings(t)
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: %s holds %s; want %s", when, id, got[id], w)
		}
	}
}

func (g *goodsWorld) wantState(t *testing.T, id sim.LedgerID, want sim.PayLedgerState) {
	t.Helper()
	g.do(t, func(w *sim.World) error {
		if e := w.PayLedger[id]; e == nil || e.State != want {
			t.Errorf("offer %d = %+v, want %s", id, e, want)
		}
		return nil
	})
}

func (g *goodsWorld) accept(t *testing.T, seller sim.ActorID, id sim.LedgerID) {
	t.Helper()
	if _, err := g.Send(sim.AcceptPay(seller, id, time.Now().UTC())); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
}

func (g *goodsWorld) counter(t *testing.T, seller sim.ActorID, id sim.LedgerID, coins int, goods ...sim.PayItemInput) {
	t.Helper()
	if _, err := g.Send(sim.CounterPay(seller, id, coins, goods, "", time.Now().UTC())); err != nil {
		t.Fatalf("CounterPay: %v", err)
	}
}

// frame is the last frame of a type, as the client reads it.
func (g *goodsWorld) frame(t *testing.T, kind string) map[string]any {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, f := range slices.Backward(g.frames) {
		if f.Type == kind {
			return asJSON(t, f.Data)
		}
	}
	t.Fatalf("no %s frame was sent", kind)
	return nil
}

func asJSON(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// wantFields checks fields of a frame or a row, each as its JSON; "" means absent.
func wantFields(t *testing.T, what string, got map[string]any, want map[string]string) {
	t.Helper()
	for field, w := range want {
		v, ok := got[field]
		if !ok {
			if w != "" {
				t.Errorf("%s has no %s, want %s", what, field, w)
			}
			continue
		}
		raw, _ := json.Marshal(v)
		if string(raw) != w {
			t.Errorf("%s %s = %s, want %q", what, field, raw, w)
		}
	}
}

const pcStart = "10 coins, iron 3, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1"

// His own offer, in goods, in goods with coins, and in coins: pending moves nothing, the
// accept moves both sides, and the frames and the record name the goods.
func TestPCPayGoods_OwnOffer(t *testing.T) {
	cases := []struct {
		name, terms               string
		payItems, payment         string
		pc, hannah                string
		offered, paid             string
		durablePayItems, soldText string
	}{
		{"goods alone", `"pay_items":[{"item":"iron","qty":1}]`,
			`[{"item":"iron","qty":1}]`, `"1 bar of iron"`,
			"10 coins, bread 2, iron 2, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1", "20 coins, bread 3, iron 1, stew 5",
			"Jefferey offers Hannah 1 bar of iron for 2 bread.", "Jefferey pays Hannah 1 bar of iron for 2 bread.",
			`[{"item":"iron","qty":1}]`, "1 bar of iron"},
		{"goods and coins", `"amount":4,"pay_items":[{"item":" Iron ","qty":3},{"item":"nail","qty":2}]`,
			`[{"item":"iron","qty":3},{"item":"nail","qty":2}]`, `"3 bars of iron, 2 nails, and 4 coins"`,
			"6 coins, bread 2, nail 10, nights_stay 1, stew 1, tent 1, wool_coat 1", "24 coins, bread 3, iron 3, nail 2, stew 5",
			"Jefferey offers Hannah 3 bars of iron, 2 nails, and 4 coins for 2 bread.", "Jefferey pays Hannah 3 bars of iron, 2 nails, and 4 coins for 2 bread.",
			`[{"item":"iron","qty":3},{"item":"nail","qty":2}]`, "3 bars of iron, 2 nails, and 4 coins"},
		{"coins alone, as before", `"amount":4`,
			"", `"4 coins"`,
			"6 coins, bread 2, iron 3, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1", "24 coins, bread 3, stew 5",
			"Jefferey offers Hannah 4 coins for 2 bread.", "Jefferey pays Hannah 4 coins for 2 bread.",
			"", "4 coins"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newGoodsWorld(t)
			id := g.offer(t, `{"seller":"Hannah","item":"bread","qty":2,`+c.terms+`}`)
			g.wantHoldings(t, "while the offer stands", holdings{"pc": pcStart, "hannah": "20 coins, bread 5, stew 5"})
			wantFields(t, "pay_offer", g.frame(t, "pay_offer"), map[string]string{"pay_items": c.payItems, "payment": c.payment, "goods": `"2 bread"`})

			g.accept(t, "hannah", id)
			g.wantState(t, id, sim.PayLedgerStateAccepted)
			g.wantHoldings(t, "after the accept", holdings{"pc": c.pc, "hannah": c.hannah})
			wantFields(t, "pay_resolved", g.frame(t, "pay_resolved"), map[string]string{
				"pay_items": c.payItems, "payment": c.payment, "terminal_state": `"accepted"`, "goods": `"2 bread"`})

			// The talk panel, from the engine's action log.
			var lines []string
			snap := g.Published()
			for _, e := range snap.ActionLog {
				if _, text, _, ok := renderActionLogEntry(snap, e); ok {
					lines = append(lines, text)
				}
			}
			if !slices.Contains(lines, c.offered) || !slices.Contains(lines, c.paid) {
				t.Errorf("talk panel = %q, want %q and %q", lines, c.offered, c.paid)
			}
			g.wantRecord(t, c.durablePayItems, c.soldText)
		})
	}
}

// wantRecord checks the durable rows of a deal, which the coin record, the day notes and
// the Magistrate read: the player's paid row and the seller's settled row.
func (g *goodsWorld) wantRecord(t *testing.T, payItems, soldText string) {
	t.Helper()
	rows := func() (paid, settled map[string]any) {
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, r := range g.rows {
			switch {
			case r.ActorID == "pc" && r.ActionType == sim.ActionTypePaid:
				paid = asJSON(t, r.Payload)
			case r.ActorID == "hannah" && r.ActionType == sim.ActionTypeSettled:
				settled = asJSON(t, r.Payload)
			}
		}
		return paid, settled
	}
	paid, settled := rows() // the sink is fed off the world goroutine
	for i := 0; i < 200 && (paid == nil || settled == nil); i++ {
		time.Sleep(5 * time.Millisecond)
		paid, settled = rows()
	}
	wantFields(t, "the paid row", paid, map[string]string{"pay_items": payItems, "for": `"2x bread"`})
	wantFields(t, "the settled row", settled, map[string]string{"pay_items": payItems})
	if text, _ := settled["text"].(string); !strings.Contains(text, soldText) {
		t.Errorf("the settled row says %q, want it to name %q", text, soldText)
	}
}

// Every offer that must be refused, with the words the player reads. Nothing moves and
// nothing stands.
func TestPCPayGoods_Refusals(t *testing.T) {
	line := func(item string, qty int) string { return fmt.Sprintf(`{"item":%q,"qty":%d}`, item, qty) }
	bread := func(goods ...string) string {
		return `{"seller":"Hannah","item":"bread","qty":1,"pay_items":[` + strings.Join(goods, ",") + `]}`
	}
	var tooMany []string
	for i := range sim.MaxPayWithItemPayItems + 1 {
		tooMany = append(tooMany, line(fmt.Sprintf("good %d", i), 1))
	}
	cases := []struct {
		name, body string
		status     int
		want       string
	}{
		{"nothing offered", `{"seller":"Hannah","item":"bread","qty":1}`, 400, "offer some coins, some goods, or both"},
		{"an empty list", bread(), 400, "offer some coins, some goods, or both"},
		{"coins below zero beside goods", `{"seller":"Hannah","item":"bread","qty":1,"amount":-1,"pay_items":[{"item":"iron","qty":1}]}`, 400, "amount cannot be negative"},
		{"too many lines", bread(tooMany...), 400, "offer at most 8 different goods at once"},
		{"no name", bread(line("  ", 1)), 400, "each of the goods you offer needs a name"},
		{"a long name", bread(line(strings.Repeat("x", 65), 1)), 400, "the name of a good you offer exceeds the length limit"},
		{"a control character", bread(`{"item":"ir\u0000on","qty":1}`), 400, "the name of a good you offer contains a disallowed control character"},
		{"zero of a good", bread(line("iron", 0)), 400, "offer at least 1 of each good"},
		{"less than zero", bread(line("iron", -3)), 400, "offer at least 1 of each good"},
		{"above the largest count", bread(line("iron", math.MaxInt32+1)), 400, "that is more of one good than an offer can hold"},
		{"a count no number holds", bread(`{"item":"iron","qty":99999999999999999999}`), 400, "invalid request body"},
		{"half a good", bread(`{"item":"iron","qty":1.5}`), 400, "invalid request body"},
		{"the largest count", bread(line("iron", math.MaxInt32)), 422, "you carry only 3 bars of iron, and this offer takes 2147483647."},
		{"one more than he has", bread(line("iron", 4)), 422, "you carry only 3 bars of iron, and this offer takes 4."},
		{"a good he does not have", bread(line("shovel", 1)), 422, "you carry no shovels."},
		{"a good that does not exist", bread(line("moonbeam", 1)), 422, `there is no such good as "moonbeam".`},
		{"the same good twice", bread(line("iron", 1), line("IRON", 1)), 422, "your offer names bars of iron twice — put them together."},
		{"coins among the goods", bread(line("coins", 3)), 422, "coins are not goods — count them with the coins you offer."},
		{"his labor", bread(line("work", 1)), 422, "work is not something you can pay with — offer coins, or goods from your pack."},
		{"food eaten where it is served", bread(line("stew", 1)), 422, "you can't pay with stew — it is for eating or drinking where it is served."},
		{"a service", bread(line("nights_stay", 1)), 422, "you can't pay with a night's stay — pay with coins, or goods from your pack."},
		{"his tent", bread(line("tent", 1)), 422, "you can't trade your tent — it is your shelter."},
		{"the coat on his back", bread(line("wool_coat", 1)), 422, "you can't trade the wool coat you carry (your own clothes)."},
		{"goods he has, and one he has not", bread(line("iron", 1), line("shovel", 1)), 422, "you carry no shovels."},
		{"goods he has, and coins he has not", `{"seller":"Hannah","item":"bread","qty":2,"amount":11,"pay_items":[{"item":"iron","qty":1}]}`, 422,
			"you have only 10 coins to spend, and this offer takes 11."},
	}
	g := newGoodsWorld(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, _, refusal := g.pay(t, c.body)
			if status != c.status || refusal != c.want {
				t.Errorf("pc/pay = %d %q, want %d %q", status, refusal, c.status, c.want)
			}
			g.wantNothing(t)
		})
	}
}

// wantNothing holds after a refusal: every purse and pack is as at the start, and no
// offer stands.
func (g *goodsWorld) wantNothing(t *testing.T) {
	t.Helper()
	g.wantHoldings(t, "after a refusal", holdings{"pc": pcStart, "hannah": "20 coins, bread 5, stew 5", "john": "20 coins, bread 5"})
	g.do(t, func(w *sim.World) error {
		if len(w.PayLedger) != 0 {
			t.Errorf("%d offers stand after a refusal, want none", len(w.PayLedger))
		}
		return nil
	})
}

// A refusal must never show a player a tool or an argument of the villagers' tools.
func TestPCPayGoods_RefusalsNameNoTool(t *testing.T) {
	g := newGoodsWorld(t)
	g.offer(t, `{"seller":"Hannah","item":"bread","qty":1,"pay_items":[{"item":"nail","qty":1}]}`)
	refused := func(body, want string) {
		t.Helper()
		if status, _, refusal := g.pay(t, body); status != 422 || refusal != want {
			t.Errorf("pc/pay = %d %q, want 422 %q", status, refusal, want)
		}
	}
	refused(`{"seller":"Hannah","item":"bread","qty":1,"pay_items":[{"item":"iron","qty":1}]}`,
		"you already have an offer for 1 bread before Hannah — wait for their answer before you make another.")
	refused(`{"seller":"Hannah","item":"stew","qty":1,"consume_now":true,"pay_items":[{"item":"iron","qty":1}],"in_response_to":999}`,
		"that counter no longer stands — make a fresh offer.")
	countered := func(id sim.LedgerID, change func(*sim.PayLedgerEntry)) {
		e := &sim.PayLedgerEntry{ID: id, BuyerID: "pc", SellerID: "hannah", ItemKind: "stew", Qty: 1, State: sim.PayLedgerStateCountered, ResolvedAt: time.Now().UTC()}
		change(e)
		g.do(t, func(w *sim.World) error { w.PayLedger[id] = e; return nil })
	}
	countered(901, func(e *sim.PayLedgerEntry) { e.ResolvedAt = e.ResolvedAt.Add(-2 * time.Hour) })
	countered(902, func(e *sim.PayLedgerEntry) { e.BuyerID = "john" })
	countered(903, func(e *sim.PayLedgerEntry) { e.SellerID = "john" })
	countered(904, func(e *sim.PayLedgerEntry) { e.Depth = sim.MaxPayCounterChainDepth })
	countered(905, func(e *sim.PayLedgerEntry) { e.State = sim.PayLedgerStateDeclined })
	for id, want := range map[int]string{
		901: "that counter no longer stands — make a fresh offer.",
		902: "that counter no longer stands — make a fresh offer.",
		903: "that counter came from somebody else — answer the one who made it.",
		904: "the two of you have bargained over this long enough — make a fresh offer.",
		905: "that counter no longer stands — make a fresh offer.",
	} {
		refused(fmt.Sprintf(`{"seller":"Hannah","item":"stew","qty":1,"consume_now":true,"pay_items":[{"item":"iron","qty":1}],"in_response_to":%d}`, id), want)
	}
	g.do(t, func(w *sim.World) error {
		w.Actors["pc"].MoveIntent = &sim.MoveIntent{}
		return nil
	})
	refused(`{"seller":"John","item":"bread","qty":1,"pay_items":[{"item":"iron","qty":1}]}`, "you are walking — make your offer when you have stopped.")
}

// Units owed on an order are not payment, and pc/me says how many of each good are.
func TestPCPayGoods_OwedUnitsAndTradeable(t *testing.T) {
	g := newGoodsWorld(t)
	g.do(t, func(w *sim.World) error {
		w.Orders[900] = &sim.Order{ID: 900, State: sim.OrderStateReady, SellerID: "pc", BuyerID: "john", ConsumerIDs: []sim.ActorID{"john"}, Item: "nail", Qty: 10}
		w.Orders[901] = &sim.Order{ID: 901, State: sim.OrderStateReady, SellerID: "pc", BuyerID: "john", ConsumerIDs: []sim.ActorID{"john"}, Item: "iron", Qty: 3}
		w.Actors["pc"].Goods.Set("mystery", 2) // no longer in the catalog
		w.Actors["pc"].Goods.Set("wool_coat", 2)
		return nil
	})
	want := map[string]int{"iron": 0, "mystery": 0, "nail": 2, "nights_stay": 0, "stew": 0, "tent": 0, "wool_coat": 1}
	var me struct {
		Inventory []struct {
			ItemKind  string `json:"item_kind"`
			Tradeable *int   `json:"tradeable"`
		} `json:"inventory"`
	}
	if err := json.Unmarshal(post(t, g.srv, "/api/village/pc/me", "").Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, row := range me.Inventory {
		if row.Tradeable == nil {
			t.Fatalf("%s has no tradeable", row.ItemKind)
		}
		got[row.ItemKind] = *row.Tradeable
	}
	if !maps.Equal(got, want) {
		t.Errorf("tradeable = %v, want %v", got, want)
	}

	// pc/pay takes exactly what pc/me said, and not one more.
	for kind, n := range want {
		body := `{"seller":"John","item":"bread","qty":1,"pay_items":[{"item":"` + kind + `","qty":%d}]}`
		if status, _, _ := g.pay(t, fmt.Sprintf(body, n+1)); status != 422 {
			t.Errorf("%d %s: status %d, want 422", n+1, kind, status)
		}
		if n == 0 {
			continue
		}
		id := g.offer(t, fmt.Sprintf(body, n))
		if _, err := g.Send(sim.DeclinePay("john", id, "", time.Now().UTC())); err != nil {
			t.Fatal(err)
		}
	}
	for body, want := range map[string]string{
		`{"seller":"John","item":"bread","qty":1,"pay_items":[{"item":"nail","qty":3}]}`: "you can trade only 2 of the 12 nails you carry — the rest is held for a buyer's order.",
		`{"seller":"John","item":"bread","qty":1,"pay_items":[{"item":"iron","qty":1}]}`: "you can't trade the bars of iron you carry (held for a buyer's order).",
	} {
		if _, _, refusal := g.pay(t, body); refusal != want {
			t.Errorf("refusal = %q, want %q", refusal, want)
		}
	}
}

// The pack that pc/item/use answers with says it too.
func TestPCItemUse_CarriesTradeable(t *testing.T) {
	g := newGoodsWorld(t)
	g.do(t, func(w *sim.World) error {
		a := w.Actors["pc"]
		a.Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": 3, "wool_coat": 1})
		a.Needs = map[sim.NeedKey]int{"hunger": 20}
		return nil
	})
	rec := post(t, g.srv, "/api/village/pc/item/use", `{"item_kind":"bread","action":"eat"}`)
	var out pcItemUseResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || len(out.Inventory) != 2 {
		t.Fatalf("pc/item/use = %d %s (%v)", rec.Code, rec.Body.String(), err)
	}
	if bread, coat := out.Inventory[0], out.Inventory[1]; bread.Tradeable != 2 || coat.Tradeable != 0 {
		t.Errorf("tradeable: bread %d, coat %d; want 2 and 0", bread.Tradeable, coat.Tradeable)
	}
}

// A posted price, a room for a later night, a made-to-order good and the wright's work
// are coins only. A room for tonight takes goods.
func TestPCPayGoods_CoinOnlySales(t *testing.T) {
	const iron = `"pay_items":[{"item":"iron","qty":1}]`
	t.Run("a posted price", func(t *testing.T) {
		g := newGoodsWorld(t)
		res, err := g.Send(sim.SceneQuoteCreate("hannah", []sim.QuoteLineInput{{ItemName: "bread", Qty: 1}}, 4, false, "", nil, time.Now().UTC()))
		if err != nil {
			t.Fatal(err)
		}
		status, _, refusal := g.pay(t, fmt.Sprintf(`{"seller":"Hannah","item":"bread","qty":1,"amount":4,%s,"quote_id":%d}`, iron, res.(sim.SceneQuoteCreateResult).QuoteID))
		if want := "that price is asked in coins — pay it in coins, or make an offer of your own to pay with goods."; status != 422 || refusal != want {
			t.Errorf("= %d %q, want 422 %q", status, refusal, want)
		}
		g.wantNothing(t)
		// His own offer with goods never takes the quote, even at its price.
		id := g.offer(t, `{"seller":"Hannah","item":"bread","qty":1,"amount":4,`+iron+`}`)
		g.wantState(t, id, sim.PayLedgerStatePending)
		g.wantHoldings(t, "while it stands", holdings{"pc": pcStart})
	})
	t.Run("a room", func(t *testing.T) {
		g := newGoodsWorld(t)
		g.do(t, func(w *sim.World) error {
			w.Structures["inn"] = &sim.Structure{ID: "inn", DisplayName: "The Inn", Rooms: []*sim.Room{{ID: 1, StructureID: "inn", Kind: sim.RoomKindPrivate, Name: "bedroom_1"}}}
			w.Actors["hannah"].WorkStructureID = "inn"
			return nil
		})
		status, _, refusal := g.pay(t, `{"seller":"Hannah","item":"nights_stay","qty":1,"ready_in_days":2,`+iron+`}`)
		if want := "a room for a later night is paid in coins only. A room for tonight can be paid with goods."; status != 422 || refusal != want {
			t.Errorf("= %d %q, want 422 %q", status, refusal, want)
		}
		g.wantNothing(t)
		g.offer(t, `{"seller":"Hannah","item":"nights_stay","qty":1,`+iron+`}`)
	})
	t.Run("a made-to-order good", func(t *testing.T) {
		g := newGoodsWorld(t)
		g.do(t, func(w *sim.World) error {
			w.Recipes["shovel"] = &sim.ItemRecipe{OutputItem: "shovel", OutputQty: 1, RateQty: 1, RatePerHours: 4, WholesalePrice: 1, RetailPrice: 7}
			w.Actors["hannah"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "shovel", Source: sim.RestockSourceProduce, Max: 5}}}
			return nil
		})
		id := g.offer(t, `{"seller":"Hannah","item":"shovel","qty":1,"amount":4,`+iron+`}`)
		if _, err := g.Send(sim.AcceptPay("hannah", id, time.Now().UTC())); err == nil {
			t.Error("the seller took an order paid in goods")
		}
		g.wantState(t, id, sim.PayLedgerStatePending)
		g.wantHoldings(t, "after the seller tried to accept", holdings{"pc": pcStart, "hannah": "20 coins, bread 5, stew 5"})
		g.do(t, func(w *sim.World) error {
			if len(w.Orders) != 0 {
				t.Errorf("%d orders, want none", len(w.Orders))
			}
			return nil
		})
	})
	t.Run("the wright's work", func(t *testing.T) {
		g := newGoodsWorld(t)
		status, _, refusal := g.pay(t, `{"seller":"Hannah","item":"wright_repair","qty":1,"amount":4,`+iron+`}`)
		if want := "the wright's work is paid in coins only."; status != 422 || refusal != want {
			t.Errorf("= %d %q, want 422 %q", status, refusal, want)
		}
		g.wantNothing(t)
	})
}

// The seller counters, and the player answers exactly what was asked. Every side of the
// counter reaches him on the frame and on pc/quotes.
func TestPCPayGoods_CounterAnswered(t *testing.T) {
	iron := sim.PayItemInput{Item: "iron", Qty: 1}
	cases := []struct {
		name, first         string
		coins               int
		goods               []sim.PayItemInput
		fields              map[string]string
		answer, pc, hannah  string
		wrong, wrongRefusal string
	}{
		{"coins, countered with goods and coins", `"amount":4`, 4, []sim.PayItemInput{iron},
			map[string]string{"original_pay_items": "", "original_payment": `"4 coins"`, "counter_pay_items": `[{"item":"iron","qty":1}]`, "counter_payment": `"1 bar of iron and 4 coins"`},
			`"amount":4,"pay_items":[{"item":"iron","qty":1}]`,
			"6 coins, bread 1, iron 2, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1", "24 coins, bread 4, iron 1, stew 5", "", ""},
		{"coins, countered with goods he lacks, which he then gets", `"amount":4`, 0, []sim.PayItemInput{{Item: "shovel", Qty: 1}},
			map[string]string{"original_pay_items": "", "original_payment": `"4 coins"`, "counter_pay_items": `[{"item":"shovel","qty":1}]`, "counter_payment": `"1 shovel"`},
			`"pay_items":[{"item":"shovel","qty":1}]`,
			"10 coins, bread 1, iron 3, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1", "20 coins, bread 4, shovel 1, stew 5",
			`"pay_items":[{"item":"shovel","qty":1}]`, "you carry no shovels."},
		{"goods, countered with coins", `"pay_items":[{"item":"iron","qty":1}]`, 6, nil,
			map[string]string{"original_pay_items": `[{"item":"iron","qty":1}]`, "original_payment": `"1 bar of iron"`, "counter_pay_items": "", "counter_payment": `"6 coins"`},
			`"amount":6`,
			"4 coins, bread 1, iron 3, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1", "26 coins, bread 4, stew 5", "", ""},
		{"coins, countered with more coins, as before", `"amount":4`, 6, nil,
			map[string]string{"original_pay_items": "", "original_payment": `"4 coins"`, "counter_pay_items": "", "counter_payment": `"6 coins"`},
			`"amount":6`,
			"4 coins, bread 1, iron 3, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1", "26 coins, bread 4, stew 5", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newGoodsWorld(t)
			first := g.offer(t, `{"seller":"Hannah","item":"bread","qty":1,`+c.first+`}`)
			g.counter(t, "hannah", first, c.coins, c.goods...)
			g.wantHoldings(t, "after the counter", holdings{"pc": pcStart, "hannah": "20 coins, bread 5, stew 5"})

			frame := g.frame(t, "pay_countered")
			wantFields(t, "pay_countered", frame, c.fields)
			wantFields(t, "pay_countered", frame, map[string]string{"counter_amount": fmt.Sprint(c.coins)})
			var quotes struct {
				Counters []map[string]any `json:"counters"`
			}
			if err := json.Unmarshal(get(t, g.srv, "/api/village/pc/quotes").Body.Bytes(), &quotes); err != nil || len(quotes.Counters) != 1 {
				t.Fatalf("counters = %v (%v), want one", quotes.Counters, err)
			}
			wantFields(t, "the counters row", quotes.Counters[0], c.fields)
			wantFields(t, "the counters row", quotes.Counters[0], map[string]string{"amount": fmt.Sprint(c.coins)})

			answer := fmt.Sprintf(`{"seller":"Hannah","item":"bread","qty":1,"in_response_to":%d,`, first)
			if c.wrong != "" {
				if status, _, refusal := g.pay(t, answer+c.wrong+`}`); status != 422 || refusal != c.wrongRefusal {
					t.Errorf("= %d %q, want 422 %q", status, refusal, c.wrongRefusal)
				}
				g.do(t, func(w *sim.World) error { w.Actors["pc"].Goods.Set("shovel", 1); return nil })
			}
			second := g.offer(t, answer+c.answer+`}`)
			g.accept(t, "hannah", second)
			g.wantHoldings(t, "after the deal", holdings{"pc": c.pc, "hannah": c.hannah})

			// The counter is answered: it cannot be answered, or paid, twice.
			status, _, refusal := g.pay(t, answer+c.answer+`}`)
			if want := "you have already answered that counter — make a fresh offer to change your answer."; status != 422 || refusal != want {
				t.Errorf("the second answer = %d %q, want 422 %q", status, refusal, want)
			}
			g.wantHoldings(t, "after the second answer", holdings{"pc": c.pc, "hannah": c.hannah})
		})
	}
}

// A seller cannot ask a player for what he cannot trade: the offer stands as it was.
func TestPCPayGoods_CounterForWhatHeKeeps(t *testing.T) {
	g := newGoodsWorld(t)
	id := g.offer(t, `{"seller":"Hannah","item":"bread","qty":1,"amount":4}`)
	for _, kind := range []string{"wool_coat", "tent", "stew", "nights_stay"} {
		if _, err := g.Send(sim.CounterPay("hannah", id, 0, []sim.PayItemInput{{Item: kind, Qty: 1}}, "", time.Now().UTC())); err == nil {
			t.Errorf("she countered for his %s", kind)
		}
	}
	g.wantState(t, id, sim.PayLedgerStatePending)
}

// Every way a standing offer in goods and coins can end without a deal. Neither the
// goods nor the coins move alone, and the frame still says what was offered.
func TestPCPayGoods_EndsWithoutADeal(t *testing.T) {
	now := time.Now().UTC()
	accept := func(at time.Time) func(*goodsWorld, sim.LedgerID) sim.Command {
		return func(_ *goodsWorld, id sim.LedgerID) sim.Command { return sim.AcceptPay("hannah", id, at) }
	}
	cases := []struct {
		name   string
		before func(*sim.World)
		end    func(*goodsWorld, sim.LedgerID) sim.Command
		want   sim.PayLedgerState
	}{
		{"declined", nil, func(_ *goodsWorld, id sim.LedgerID) sim.Command { return sim.DeclinePay("hannah", id, "", now) }, sim.PayLedgerStateDeclined},
		{"ran out, by the sweep", nil, func(*goodsWorld, sim.LedgerID) sim.Command { return sim.EvaluatePayLedgerSweep(now.Add(time.Hour)) }, sim.PayLedgerStateExpired},
		{"ran out, at the accept", nil, accept(now.Add(time.Hour)), sim.PayLedgerStateExpired},
		{"his goods are gone", func(w *sim.World) { w.Actors["pc"].Goods.Set("iron", 1) }, accept(now), sim.PayLedgerStateFailedInsufficientGoods},
		{"his coins are gone", func(w *sim.World) { w.Actors["pc"].Coins = 3 }, accept(now), sim.PayLedgerStateFailedInsufficientFunds},
		{"he left the conversation", func(w *sim.World) { w.Actors["pc"].CurrentHuddleID = "" }, accept(now), sim.PayLedgerStateFailedUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newGoodsWorld(t)
			id := g.offer(t, `{"seller":"Hannah","item":"bread","qty":1,"amount":4,"pay_items":[{"item":"iron","qty":2}]}`)
			if c.before != nil {
				g.do(t, func(w *sim.World) error { c.before(w); return nil })
			}
			before := g.holdings(t)
			if _, err := g.Send(c.end(g, id)); err != nil {
				t.Fatalf("end the offer: %v", err)
			}
			g.wantState(t, id, c.want)
			g.wantHoldings(t, "after it", before)
			wantFields(t, "pay_resolved", g.frame(t, "pay_resolved"), map[string]string{
				"terminal_state": fmt.Sprintf("%q", c.want), "pay_items": `[{"item":"iron","qty":2}]`, "payment": `"2 bars of iron and 4 coins"`})
		})
	}

	t.Run("the seller's stock is gone", func(t *testing.T) {
		g := newGoodsWorld(t)
		id := g.offer(t, `{"seller":"Hannah","item":"bread","qty":1,"amount":4,"pay_items":[{"item":"iron","qty":2}]}`)
		g.do(t, func(w *sim.World) error { w.Actors["hannah"].Goods.Set("bread", 0); return nil })
		if _, err := g.Send(sim.AcceptPay("hannah", id, now)); err == nil {
			t.Error("she sold bread she does not have")
		}
		g.wantState(t, id, sim.PayLedgerStatePending)
		g.wantHoldings(t, "after it", holdings{"pc": pcStart, "hannah": "20 coins, stew 5"})
	})
}

// A player with no client connected is still in the conversation, so the deal he offered
// goes through, as it does in coins.
func TestPCPayGoods_PlayerDisconnected(t *testing.T) {
	g := newGoodsWorld(t)
	id := g.offer(t, `{"seller":"Hannah","item":"bread","qty":1,"amount":4,"pay_items":[{"item":"iron","qty":2}]}`)
	g.do(t, func(w *sim.World) error {
		long := time.Now().Add(-time.Hour)
		w.Actors["pc"].LastPCSeenAt = &long
		return nil
	})
	g.accept(t, "hannah", id)
	g.wantHoldings(t, "after the deal", holdings{
		"pc": "6 coins, bread 1, iron 1, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1", "hannah": "24 coins, bread 4, iron 2, stew 5"})
}

// The same goods offered to two sellers go to the first who accepts.
func TestPCPayGoods_SameGoodsToTwoSellers(t *testing.T) {
	g := newGoodsWorld(t)
	hannah := g.offer(t, `{"seller":"Hannah","item":"bread","qty":1,"pay_items":[{"item":"iron","qty":2}]}`)
	john := g.offer(t, `{"seller":"John","item":"bread","qty":1,"pay_items":[{"item":"iron","qty":2}]}`)
	g.accept(t, "john", john)
	g.accept(t, "hannah", hannah)
	g.wantState(t, john, sim.PayLedgerStateAccepted)
	g.wantState(t, hannah, sim.PayLedgerStateFailedInsufficientGoods)
	g.wantHoldings(t, "after both", holdings{
		"pc":     "10 coins, bread 1, iron 1, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1",
		"john":   "20 coins, bread 4, iron 2",
		"hannah": "20 coins, bread 5, stew 5",
	})
}

// He pays with the good he buys: the seller hands over her own and then takes his.
func TestPCPayGoods_PaysWithTheGoodHeBuys(t *testing.T) {
	g := newGoodsWorld(t)
	g.do(t, func(w *sim.World) error {
		w.Actors["pc"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": 2})
		return nil
	})
	id := g.offer(t, `{"seller":"Hannah","item":"bread","qty":5,"amount":4,"pay_items":[{"item":"bread","qty":2}]}`)
	g.accept(t, "hannah", id)
	g.wantHoldings(t, "after the deal", holdings{"pc": "6 coins, bread 5", "hannah": "24 coins, bread 2, stew 5"})
}

// Requests sent at the same moment: one offer stands, and one answer to a counter.
func TestPCPayGoods_SameMoment(t *testing.T) {
	g := newGoodsWorld(t)
	together := func(body string) (ids []sim.LedgerID) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		for range 8 {
			wg.Go(func() {
				status, id, refusal := g.pay(t, body)
				mu.Lock()
				defer mu.Unlock()
				switch status {
				case http.StatusOK:
					ids = append(ids, id)
				case http.StatusUnprocessableEntity:
				default:
					t.Errorf("pc/pay = %d %q", status, refusal)
				}
			})
		}
		wg.Wait()
		return ids
	}
	offers := together(`{"seller":"Hannah","item":"bread","qty":1,"pay_items":[{"item":"iron","qty":1}]}`)
	if len(offers) != 1 {
		t.Fatalf("%d offers stand, want 1", len(offers))
	}
	g.counter(t, "hannah", offers[0], 2, sim.PayItemInput{Item: "iron", Qty: 1})
	answers := together(fmt.Sprintf(`{"seller":"Hannah","item":"bread","qty":1,"amount":2,"pay_items":[{"item":"iron","qty":1}],"in_response_to":%d}`, offers[0]))
	if len(answers) != 1 {
		t.Fatalf("%d answers stand, want 1", len(answers))
	}
	g.accept(t, "hannah", answers[0])
	g.wantHoldings(t, "after the deal", holdings{
		"pc": "8 coins, bread 1, iron 2, nail 12, nights_stay 1, stew 1, tent 1, wool_coat 1", "hannah": "22 coins, bread 4, iron 1, stew 5"})
}
