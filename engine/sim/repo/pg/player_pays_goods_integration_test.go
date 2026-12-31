package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// A restart around a deal a player pays in goods and coins (LLM-1445), against real
// Postgres. A standing offer is gone with nothing moved. After the accept, a stop before
// the next checkpoint puts the goods, the coins and the bread back together, and a stop
// after it leaves them all moved. The action log is written apart from the checkpoint, so
// its row of the deal stays in the first case, as for every sale.
func TestIntegration_PlayerPaysInGoods_Restart(t *testing.T) {
	const (
		seller sim.ActorID = "14450000-0000-0000-0000-000000000001"
		player sim.ActorID = "14450000-0000-0000-0000-000000000002"
	)
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	now := time.Now().UTC()
	if _, err := f.Pool.Exec(ctx, `INSERT INTO item_kind (name, display_label, category) VALUES ('bread', 'Bread', 'food'), ('iron', 'Iron', 'material') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}

	w := checkpointableWorld(repo)
	w.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
		"bread": {Name: "bread", DisplayLabel: "Bread"},
		"iron":  {Name: "iron", DisplayLabel: "Iron"},
	}
	w.Actors = map[sim.ActorID]*sim.Actor{
		seller: {ID: seller, DisplayName: "Hannah", Kind: sim.KindNPCShared, LLMAgent: "salem-villager", State: sim.StateIdle,
			Coins: 20, Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 3})},
		player: {ID: player, DisplayName: "Jefferey", Kind: sim.KindPC, LoginUsername: "jeff", State: sim.StateIdle,
			Coins: 10, Goods: sim.GoodsOf(map[sim.ItemKind]int{"iron": 3}), LastPCSeenAt: &now},
	}
	save := func() {
		t.Helper()
		if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
			t.Fatalf("SaveWorld: %v", err)
		}
	}
	type side struct{ coins, iron, bread int }
	afterRestart := func(when string, wantSeller, wantPlayer side) {
		t.Helper()
		loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
		if err != nil {
			t.Fatalf("LoadWorld: %v", err)
		}
		of := func(id sim.ActorID) side {
			a := loaded.Actors[id]
			return side{a.Coins, a.Goods.Count("iron"), a.Goods.Count("bread")}
		}
		if s, p := of(seller), of(player); s != wantSeller || p != wantPlayer {
			t.Errorf("%s: seller %+v, player %+v; want %+v and %+v", when, s, p, wantSeller, wantPlayer)
		}
		if len(loaded.PayLedger) != 0 {
			t.Errorf("%s: %d offers wait for an answer, want none", when, len(loaded.PayLedger))
		}
	}
	beforeSeller, beforePlayer := side{20, 0, 3}, side{10, 3, 0}

	save()
	if _, err := sim.StartOutdoorHuddle([]sim.ActorID{seller, player}, w.Actors[seller].Pos, 3, nil, now).Fn(w); err != nil {
		t.Fatalf("start the conversation: %v", err)
	}
	res, err := sim.PayWithItem(player, "Hannah", "bread", 1, 4, false, nil, []sim.PayItemInput{{Item: "iron", Qty: 2}}, 0, 0, "", now).Fn(w)
	if err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	save()
	afterRestart("while the offer stands", beforeSeller, beforePlayer)
	if _, err := sim.AcceptPay(seller, res.(sim.PayWithItemResult).LedgerID, now).Fn(w); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	afterRestart("before the next checkpoint", beforeSeller, beforePlayer)
	save()
	afterRestart("after it", side{24, 2, 2}, side{6, 1, 1})
}
