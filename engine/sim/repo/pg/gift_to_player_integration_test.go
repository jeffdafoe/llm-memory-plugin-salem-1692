package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// A restart straight after a villager's gift to a player (LLM-1418), against real
// Postgres. The goods are never in both packs or in neither: a stop before the next
// checkpoint puts them back with the giver, a stop after it leaves them with the player.
// Nothing about the gift is left waiting either way.
func TestIntegration_GiftToPlayer_Restart(t *testing.T) {
	const (
		giver  sim.ActorID = "14180000-0000-0000-0000-000000000001"
		player sim.ActorID = "14180000-0000-0000-0000-000000000002"
	)
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	now := time.Now().UTC()
	if _, err := f.Pool.Exec(ctx, `INSERT INTO item_kind (name, display_label, category) VALUES ('bread', 'Bread', 'food') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}

	w := checkpointableWorld(repo)
	w.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{"bread": {Name: "bread", DisplayLabel: "Bread"}}
	w.Actors = map[sim.ActorID]*sim.Actor{
		giver: {ID: giver, DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, LLMAgent: "salem-villager", State: sim.StateIdle,
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 3})},
		player: {ID: player, DisplayName: "Jefferey", Kind: sim.KindPC, LoginUsername: "jeff", State: sim.StateIdle, LastPCSeenAt: &now},
	}
	save := func() {
		t.Helper()
		if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
			t.Fatalf("SaveWorld: %v", err)
		}
	}
	afterRestart := func(when string, wantGiver, wantPlayer int) {
		t.Helper()
		loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
		if err != nil {
			t.Fatalf("LoadWorld: %v", err)
		}
		if g, p := loaded.Actors[giver].Goods.Count("bread"), loaded.Actors[player].Goods.Count("bread"); g != wantGiver || p != wantPlayer {
			t.Errorf("%s: bread giver %d, player %d, want %d and %d", when, g, p, wantGiver, wantPlayer)
		}
		if len(loaded.PayLedger) != 0 {
			t.Errorf("%s: %d gifts wait for an answer, want none", when, len(loaded.PayLedger))
		}
	}

	save()
	if _, err := sim.StartOutdoorHuddle([]sim.ActorID{giver, player}, w.Actors[giver].Pos, 3, nil, now).Fn(w); err != nil {
		t.Fatalf("start the conversation: %v", err)
	}
	res, err := sim.GiveItems(giver, "Jefferey", []sim.PayItemInput{{Item: "bread", Qty: 2}}, "", now).Fn(w)
	if err != nil {
		t.Fatalf("GiveItems: %v", err)
	}
	if _, ok := res.(sim.GiftHandedOver); !ok {
		t.Fatalf("result = %#v, want the gift handed over", res)
	}
	afterRestart("before the next checkpoint", 3, 0)
	save()
	afterRestart("after it", 1, 2)
}
