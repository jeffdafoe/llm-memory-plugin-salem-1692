package pg

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1331: the rows behind what each villager reads of their own trades before the court.
func TestLoadDealings(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	const (
		hannah = "11111111-1111-1111-1111-111111111111"
		josiah = "22222222-2222-2222-2222-222222222222"
		anne   = "33333333-3333-3333-3333-333333333333"
	)
	for id, name := range map[string]string{hannah: "Hannah Boggs", josiah: "Josiah Thorne", anne: "Anne Walker"} {
		seedActorForLog(t, ctx, f.Pool, id, name)
	}
	at := func(h int) time.Time { return loadDayStart.Add(time.Duration(h) * time.Hour) }
	row := func(h int, who, kind, payload, result string) {
		t.Helper()
		insertAgentActionRow(t, ctx, f.Pool, who, kind, "somebody", "", payload, at(h), result)
	}
	row(11, josiah, "labored", `{"employer_actor_id":"`+hannah+`","amount":6,"labor_id":3}`, "ok") // the newest first: the read puts them in order
	row(9, hannah, "paid", `{"recipient_actor_id":"`+josiah+`","amount":52,"for":"5x flour","ledger_id":1}`, "ok")
	row(9, josiah, "delivered", `{"recipient_actor_id":"`+hannah+`","item":"flour","qty":5}`, "ok")
	// Left out: talk, an offer, the seller's copy of a sale, a payment that failed, a
	// person nobody asked for, a traveler's row without an id, and what lies outside.
	row(9, hannah, "spoke", `{"text":"Good morning"}`, "ok")
	row(9, hannah, "offered", `{"seller":"Josiah Thorne","amount":52}`, "ok")
	row(9, josiah, "settled", `{"counterparty_actor_id":"`+hannah+`","amount":52}`, "ok")
	row(10, hannah, "paid", `{"recipient_actor_id":"`+josiah+`","amount":7}`, "failed")
	row(10, anne, "paid", `{"recipient_actor_id":"`+josiah+`","amount":8}`, "ok")
	row(10, "", "paid", `{"recipient_actor_id":"`+josiah+`","amount":9}`, "ok")
	row(-1, hannah, "paid", `{"recipient_actor_id":"`+josiah+`","amount":10}`, "ok")
	row(24, hannah, "paid", `{"recipient_actor_id":"`+josiah+`","amount":11}`, "ok")

	repo := &ActionLogRepo{pool: f.Pool}
	got, err := repo.LoadDealings(ctx, []sim.ActorID{hannah, josiah, "vstr-0000beef"}, loadDayStart, at(24))
	if err != nil {
		t.Fatalf("LoadDealings: %v", err)
	}
	want := []sim.CourtRecordRow{{At: at(9), ActorID: hannah, Kind: "paid"}, {At: at(9), ActorID: josiah, Kind: "delivered"}, {At: at(11), ActorID: josiah, Kind: "labored"}}
	if len(got) != len(want) {
		t.Fatalf("got %d rows: %+v", len(got), got)
	}
	for i, g := range got {
		if !g.At.Equal(want[i].At) || g.ActorID != want[i].ActorID || g.Kind != want[i].Kind {
			t.Errorf("row %d = %+v, want %+v", i, g, want[i])
		}
	}
	if got[0].Payload["amount"] != float64(52) || got[0].Payload["for"] != "5x flour" {
		t.Errorf("the payload = %+v", got[0].Payload)
	}
	if got, err := repo.LoadDealings(ctx, []sim.ActorID{"vstr-0000beef"}, loadDayStart, at(24)); err != nil || len(got) != 0 {
		t.Errorf("for a traveler alone: %v, %v", got, err)
	}
}

// LLM-1601: a villager's own rows that can be a trade, both sides of it, and no others.
func TestLoadOwnTrades(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	const (
		ezekiel = "11111111-1111-1111-1111-111111111111"
		josiah  = "22222222-2222-2222-2222-222222222222"
	)
	seedActorForLog(t, ctx, f.Pool, ezekiel, "Ezekiel Crane")
	seedActorForLog(t, ctx, f.Pool, josiah, "Josiah Thorne")
	at := func(h int) time.Time { return loadDayStart.Add(time.Duration(h) * time.Hour) }
	row := func(h int, who, kind, payload, result string) {
		t.Helper()
		insertAgentActionRow(t, ctx, f.Pool, who, kind, "somebody", "", payload, at(h), result)
	}
	row(15, ezekiel, "settled", `{"settlement":"carter_buy","counterparty":"Master Whitcombe the carter","text":"sold"}`, "ok")
	row(9, ezekiel, "paid", `{"recipient_actor_id":"`+josiah+`","amount":35,"for":"5x iron","ledger_id":1}`, "ok")
	// Left out: the carter's own row, somebody else's, another kind, a sale that a crash
	// undid, and what lies outside.
	row(15, "", "paid", `{"recipient_actor_id":"`+ezekiel+`","amount":11}`, "ok")
	row(9, josiah, "settled", `{"counterparty_actor_id":"`+ezekiel+`","text":"sold"}`, "ok")
	row(10, ezekiel, "delivered", `{"recipient_actor_id":"`+josiah+`","item":"nail","qty":2}`, "ok")
	row(10, ezekiel, "settled", `{"counterparty_actor_id":"`+josiah+`","text":"undone"}`, "undone")
	row(-1, ezekiel, "paid", `{"recipient_actor_id":"`+josiah+`","amount":10}`, "ok")
	row(24, ezekiel, "paid", `{"recipient_actor_id":"`+josiah+`","amount":11}`, "ok")

	repo := &ActionLogRepo{pool: f.Pool}
	got, err := repo.LoadOwnTrades(ctx, ezekiel, loadDayStart, at(24))
	if err != nil {
		t.Fatalf("LoadOwnTrades: %v", err)
	}
	if len(got) != 2 || !got[0].At.Equal(at(9)) || got[0].Kind != sim.ActionTypePaid || !got[1].At.Equal(at(15)) || got[1].Payload["text"] != "sold" {
		t.Errorf("got %+v", got)
	}
	if got, err := repo.LoadOwnTrades(ctx, "vstr-0000beef", loadDayStart, at(24)); err != nil || len(got) != 0 {
		t.Errorf("for a traveler: %v, %v", got, err)
	}
}
