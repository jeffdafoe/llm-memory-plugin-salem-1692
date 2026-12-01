package pg

// court_lapsed_order_integration_test.go — LLM-1097, real pg. An order that
// lapses writes an order_lapsed row per party and, when coins went back, the
// seller's refunded row. A magistrate who reads what passed between the buyer
// and the seller (read_record with `with`) must see the lapse from both sides
// and the refund, for a full prepay and for a deposit. The hearing runs through
// the real court runner, the real dealings query and the court renderer; only
// the magistrate's model is scripted. A deposit the seller keeps (he holds the
// goods; the buyer never came) shows as kept, with no refund line.

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/court"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

func TestIntegration_Court_PairedReadShowsALapsedOrder(t *testing.T) {
	for _, tc := range []struct {
		name        string
		amount      int // the agreed price
		deposit     int // 0 = paid in full at the accept
		sellerCoins int // what the seller's purse holds when the order lapses
		sellerHolds int // shovels the seller holds: with a deposit, the buyer's fault and a forfeit
		refund      int // what goes back to the buyer
	}{
		{"full prepay, refunded in full", 6, 0, 20, 0, 6},
		{"deposit, the seller spent most of it", 15, 5, 2, 0, 2},
		{"deposit kept, the buyer never came", 15, 5, 20, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pairedReadOfLapsedOrder(t, tc.amount, tc.deposit, tc.sellerCoins, tc.sellerHolds, tc.refund)
		})
	}
}

// courtNotes is an in-memory bench book for the runner.
type courtNotes struct{}

func (courtNotes) ReadNote(_ context.Context, _, _ string) (string, bool, error) {
	return "", false, nil
}

func (courtNotes) SaveNote(_ context.Context, _, _, _, _, _ string) error { return nil }

func pairedReadOfLapsedOrder(t *testing.T, amount, deposit, sellerCoins, sellerHolds, refund int) {
	f := newFixture(t)
	ctx := t.Context()
	const (
		gideon  = "66666666-6666-6666-6666-666666666666"
		mary    = "77777777-7777-7777-7777-777777777777"
		ezekiel = "88888888-8888-8888-8888-888888888888"
	)
	seedActorForLog(t, ctx, f.Pool, gideon, "Constable Gideon Marsh")
	seedActorForLog(t, ctx, f.Pool, mary, "Mary Ellis")
	seedActorForLog(t, ctx, f.Pool, ezekiel, "Ezekiel Crane")

	paid := amount
	if deposit > 0 {
		paid = deposit
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	// The buyer's `paid` row from the accept, in the shape cascade/action_log.go
	// writes it, so the read shows the payment and then what became of it.
	insertAgentActionRow(t, ctx, f.Pool, mary, "paid", "Mary Ellis", "hud-1",
		`{"recipient":"Ezekiel Crane","recipient_actor_id":"`+ezekiel+`","amount":`+strconv.Itoa(paid)+`,"for":"a shovel"}`,
		now.Add(-3*time.Hour), "ok")

	w := checkpointableWorld(NewRepository(f.Pool))
	w.Settings.Location = time.UTC
	w.Actors[gideon] = &sim.Actor{ID: gideon, DisplayName: "Constable Gideon Marsh", Kind: sim.KindNPCStateful, Role: "constable",
		Attributes: map[string][]byte{sim.AttrConstable: nil}, Inventory: map[sim.ItemKind]int{}}
	w.Actors[mary] = &sim.Actor{ID: mary, DisplayName: "Mary Ellis", Kind: sim.KindNPCStateful, Coins: 30, Inventory: map[sim.ItemKind]int{}}
	// A seller who holds no shovel is at fault and refunds a deposit; one who
	// holds it keeps the deposit (settleExpiredOrder).
	w.Actors[ezekiel] = &sim.Actor{ID: ezekiel, DisplayName: "Ezekiel Crane", Kind: sim.KindNPCStateful, Coins: sellerCoins,
		Inventory: map[sim.ItemKind]int{"shovel": sellerHolds}}
	w.Orders[1] = &sim.Order{
		ID: 1, State: sim.OrderStateReady, BuyerID: mary, SellerID: ezekiel,
		Item: "shovel", Qty: 1, Amount: amount, Deposit: deposit,
		ConsumerIDs: []sim.ActorID{mary},
		CreatedAt:   now.Add(-3 * time.Hour), ExpiresAt: now.Add(-time.Minute),
	}
	w.SetActionLogSink(&crashingSink{pool: f.Pool, keep: -1})
	go w.Run(ctx)

	if _, err := w.Send(sim.EvaluateOrderSweep(now)); err != nil {
		t.Fatalf("EvaluateOrderSweep: %v", err)
	}
	var coins int
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		coins = world.Actors[mary].Coins
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if coins != 30+refund {
		t.Fatalf("buyer coins after the lapse = %d, want %d", coins, 30+refund)
	}

	// The engine's own lines, as the lapse wrote them.
	lapseText := func(actor string) string {
		t.Helper()
		var text string
		if err := f.Pool.QueryRow(ctx,
			`SELECT payload->>'text' FROM agent_action_log WHERE action_type = 'order_lapsed' AND actor_id = $1`, actor,
		).Scan(&text); err != nil {
			t.Fatalf("order_lapsed row for %s: %v", actor, err)
		}
		return text
	}
	sellerLine, buyerLine := lapseText(ezekiel), lapseText(mary)

	if _, err := w.Send(sim.FileCourtCase(gideon, []string{"Mary Ellis", "Ezekiel Crane"},
		"Mary Ellis says Ezekiel Crane took her coins for a shovel and never gave it.", now, true)); err != nil {
		t.Fatalf("FileCourtCase: %v", err)
	}
	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{
			courtCall("c1", "read_record", map[string]string{"person": "Mary Ellis", "with": "Ezekiel Crane"}),
		}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{
			courtCall("c2", "rule", map[string]string{"result": "no_case", "words": "The order lapsed and the coins went back as the record shows. There is no case."}),
		}}},
	)
	runner := court.Register(ctx, w, client, &ActionLogRepo{pool: f.Pool}, courtNotes{})
	if _, err := runner.SitNow(); err != nil {
		t.Fatalf("SitNow: %v", err)
	}
	// The sitting runs in the background; wait for the ruling.
	deadline := time.Now().Add(15 * time.Second)
	for {
		res, err := w.Send(sim.CourtCaseList())
		if err != nil {
			t.Fatal(err)
		}
		if cases := res.([]*sim.CourtCase); len(cases) == 1 && cases[0].Status == sim.CourtCaseStatusRuled {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the court did not rule in time")
		}
		time.Sleep(20 * time.Millisecond)
	}

	reqs := client.Requests()
	if len(reqs) < 2 {
		t.Fatalf("%d model calls, want 2", len(reqs))
	}
	read := ""
	for _, m := range reqs[1].Messages {
		if m.Role == llm.RoleTool && m.ToolCallID == "c1" {
			read = m.Content
		}
	}
	if !strings.HasPrefix(read, "What passed between Mary Ellis and Ezekiel Crane") {
		t.Fatalf("read_record answered %q", read)
	}
	wants := []string{
		"Mary Ellis paid Ezekiel Crane " + strconv.Itoa(paid) + " coins",
		"Ezekiel Crane: " + sellerLine,
		"Mary Ellis: " + buyerLine,
	}
	if refund > 0 {
		wants = append(wants, "Ezekiel Crane gave back "+strconv.Itoa(refund)+" coins to Mary Ellis for the lapsed order of shovel")
	} else if strings.Contains(read, "gave back") {
		t.Errorf("the paired read shows a refund when the deposit was kept:\n%s", read)
	}
	if sellerHolds > 0 && !strings.Contains(sellerLine, "you keep their "+strconv.Itoa(deposit)+"-coin deposit") {
		t.Errorf("seller line %q should say the deposit is kept", sellerLine)
	}
	for _, want := range wants {
		if !strings.Contains(read, want) {
			t.Errorf("the paired read lacks %q:\n%s", want, read)
		}
	}
	if deposit > 0 && !strings.Contains(sellerLine, "deposit") {
		t.Errorf("seller line %q should speak of the deposit", sellerLine)
	}
}

func courtCall(id, name string, args any) llm.RawToolCall {
	raw, _ := json.Marshal(args)
	return llm.RawToolCall{ID: id, Name: name, Arguments: raw}
}
