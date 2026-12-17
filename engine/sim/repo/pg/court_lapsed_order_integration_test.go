package pg

// court_lapsed_order_integration_test.go — LLM-1097, real pg. An order that
// lapses writes an order_lapsed row per party and, when coins went back, the
// seller's refunded row. A magistrate who reads what passed between the buyer
// and the seller (read_record with `with`) must see the lapse from both sides
// and the refund, for a full prepay and for a deposit. The hearing runs through
// the real court runner, the real dealings query and the court renderer; only
// the magistrate's model is scripted. A deposit the seller keeps (he holds the
// goods; the buyer never came) shows as kept, with no refund line.
//
// LLM-1101: the lapse reaches the magistrate as one third-person line built
// from the rows' payload (both parties' rows render to it), never as the
// villagers' own second-person text, and the line already states what went
// back, so the seller's refund row is not shown again.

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
		courtLine   string
	}{
		{"full prepay, refunded in full", 6, 0, 20, 0, 6,
			"Mary Ellis's order of 1 shovel from Ezekiel Crane ran out of time before it was handed over, and the 6 coins paid went back to Mary Ellis"},
		{"deposit, the seller spent most of it", 15, 5, 2, 0, 2,
			"Mary Ellis's order of 1 shovel from Ezekiel Crane ran out of time before it was handed over. Only 2 coins of the 5-coin deposit went back to Mary Ellis"},
		{"deposit kept, the buyer never came", 15, 5, 20, 1, 0,
			"The 1 shovel Mary Ellis ordered from Ezekiel Crane was not collected before the order expired, so Ezekiel Crane kept the 5-coin deposit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pairedReadOfLapsedOrder(t, tc.amount, tc.deposit, tc.sellerCoins, tc.sellerHolds, tc.refund, tc.courtLine)
		})
	}
}

// courtNotes is an in-memory bench book for the runner.
type courtNotes struct{}

func (courtNotes) ReadNote(_ context.Context, _, _ string) (string, bool, error) {
	return "", false, nil
}

func (courtNotes) SaveNote(_ context.Context, _, _, _, _, _ string) error { return nil }

func (courtNotes) SendMail(_ context.Context, _, _, _ string) error { return nil }

func pairedReadOfLapsedOrder(t *testing.T, amount, deposit, sellerCoins, sellerHolds, refund int, courtLine string) {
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
	if sellerHolds > 0 {
		// Finished long enough ago that its time to collect is over (LLM-1362).
		made := now.Add(-2 * time.Hour)
		w.Orders[1].GoodsReadyAt = &made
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

	// LLM-1101: before the render, the paired read itself must return both
	// parties' lapse rows of order 1 and, when coins went back, the seller's
	// refund row, so the one-line and no-refund-line checks below prove the
	// render folded them, not that the query lost them.
	raw, err := (&ActionLogRepo{pool: f.Pool}).LoadDealingsBetween(ctx, mary, ezekiel, "Mary Ellis", "Ezekiel Crane",
		now.Add(-24*time.Hour), now.Add(time.Hour), 100)
	if err != nil {
		t.Fatalf("LoadDealingsBetween: %v", err)
	}
	lapseRoles := map[string]int{}
	refundRows := 0
	for _, e := range raw {
		if oid, _ := e.Payload["order_id"].(float64); oid != 1 {
			continue
		}
		switch e.Kind {
		case sim.ActionTypeOrderLapsed:
			role, _ := e.Payload["role"].(string)
			lapseRoles[role]++
		case sim.ActionTypeRefunded:
			refundRows++
			if amt, _ := e.Payload["amount"].(float64); int(amt) != refund {
				t.Errorf("refunded row amount = %v, want %d", e.Payload["amount"], refund)
			}
		}
	}
	if lapseRoles[sim.OrderRoleSeller] != 1 || lapseRoles[sim.OrderRoleBuyer] != 1 {
		t.Fatalf("the paired read's lapse rows by role = %v, want one seller and one buyer", lapseRoles)
	}
	if wantRefunds := min(refund, 1); refundRows != wantRefunds {
		t.Fatalf("the paired read holds %d refunded rows for the order, want %d", refundRows, wantRefunds)
	}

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
	runner := court.Register(ctx, w, client, &ActionLogRepo{pool: f.Pool}, courtNotes{}, NewCourtCasesRepo(f.Pool), NewCourtRequestsRepo(f.Pool), courtNotes{})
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
	if !strings.Contains(read, "Mary Ellis paid Ezekiel Crane "+strconv.Itoa(paid)+" coins") {
		t.Errorf("the paired read lacks the payment:\n%s", read)
	}
	// Both parties' lapse rows render to the one line, shown once.
	if n := strings.Count(read, courtLine); n != 1 {
		t.Errorf("the paired read shows %q %d times, want once:\n%s", courtLine, n, read)
	}
	// No second-person engine text, and no separate refund line: the lapse line
	// states what went back (and a kept deposit has no refund at all).
	for _, notWant := range []string{sellerLine, buyerLine, " you", "gave back"} {
		if strings.Contains(read, notWant) {
			t.Errorf("the paired read contains %q:\n%s", notWant, read)
		}
	}
	if sellerHolds > 0 && !strings.Contains(sellerLine, "you keep their "+strconv.Itoa(deposit)+"-coin deposit") {
		t.Errorf("seller line %q should say the deposit is kept", sellerLine)
	}
	if deposit > 0 && !strings.Contains(sellerLine, "deposit") {
		t.Errorf("seller line %q should speak of the deposit", sellerLine)
	}
}

func courtCall(id, name string, args any) llm.RawToolCall {
	raw, _ := json.Marshal(args)
	return llm.RawToolCall{ID: id, Name: name, Arguments: raw}
}
