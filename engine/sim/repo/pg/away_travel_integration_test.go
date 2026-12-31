package pg

import (
	"context"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// away_travel_integration_test.go — LLM-1542, real pg: a person goes away and comes back,
// and the engine dies at each step of it.

// johnsWealth is all that John owns, at home and on the road, and whether he is away.
func johnsWealth(w *sim.World) (coins int, goods map[sim.ItemKind]int, away bool) {
	a := w.Actors[awayJohn]
	if a == nil {
		a, away = w.AwayActors[awayJohn], true
	}
	if a == nil {
		return 0, nil, false
	}
	coins, goods = a.Coins, maps.Clone(a.Goods.Counts())
	if a.Away != nil {
		coins += a.Away.Coins
		for kind, qty := range a.Away.Pack.Kinds() {
			goods[kind] += qty
		}
	}
	return coins, goods, away
}

// TestIntegration_AwayTravel_CrashTable is the crash table of the ticket. A crash goes back
// to the last save: he is then wholly here or wholly away, and he owns the same.
func TestIntegration_AwayTravel_CrashTable(t *testing.T) {
	go_ := func(v *awayVillage) {
		if _, err := sim.SendAway(awayJohn, 15, []sim.ActorInventoryRow{{ItemKind: "flour", Quantity: 5}, {ItemKind: "hammer", Quantity: 1}}, v.now).Fn(v.w); err != nil {
			v.t.Fatal(err)
		}
	}
	back := func(v *awayVillage) {
		if _, err := sim.BringBack(awayJohn, v.now).Fn(v.w); err != nil {
			v.t.Fatal(err)
		}
	}
	save := func(v *awayVillage) { v.save("") }
	crash := func(v *awayVillage) { v.start() }
	for _, c := range []struct {
		name  string
		steps []func(*awayVillage)
		away  bool
	}{
		{"1 crash after he went, before the save", []func(*awayVillage){go_, crash}, false},
		{"2 crash after the save of his going", []func(*awayVillage){go_, save, crash}, true},
		{"3 crash again while he is away", []func(*awayVillage){go_, save, crash, crash, save, crash}, true},
		{"4 crash after he came back, before the save", []func(*awayVillage){go_, save, back, crash}, true},
		{"5 and he is brought back again", []func(*awayVillage){go_, save, back, crash, back, save, crash}, false},
		{"6 crash after the save of his return", []func(*awayVillage){go_, save, back, save, crash}, false},
		{"7 there and back between two saves", []func(*awayVillage){go_, back, save, crash}, false},
		{"8 a second journey", []func(*awayVillage){go_, save, crash, back, save, crash, go_, save, crash}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := newAwayVillage(t)
			coins, goods, _ := johnsWealth(v.w)
			for _, step := range c.steps {
				step(v)
			}
			gotCoins, gotGoods, away := johnsWealth(v.w)
			if away != c.away || gotCoins != coins || !maps.Equal(gotGoods, goods) {
				t.Errorf("away %t with %d coins and %v; want %t, %d and %v", away, gotCoins, gotGoods, c.away, coins, goods)
			}
			// And each part of it where it belongs.
			john, rows := v.w.Actors[awayJohn], 0
			if c.away {
				john, rows = v.w.AwayActors[awayJohn], 2
				pack := map[sim.ItemKind]int{}
				for kind, qty := range john.Away.Pack.Kinds() {
					pack[kind] = qty
				}
				if john.Coins != 45 || john.Away.Coins != 15 || !maps.Equal(john.Goods.Counts(), map[sim.ItemKind]int{"flour": 15}) || !maps.Equal(pack, map[sim.ItemKind]int{"flour": 5, "hammer": 1}) {
					t.Errorf("at home %d coins and %v, on the road %d and %v", john.Coins, john.Goods.Counts(), john.Away.Coins, pack)
				}
			} else if john.Away != nil || v.w.AwayActors[awayJohn] != nil {
				t.Errorf("he is here, with the away record %+v", john.Away)
			}
			if n := v.count(`SELECT count(*) FROM thing WHERE place = 'journey'`); n != rows {
				t.Errorf("%d rows of goods on the road, want %d", n, rows)
			}
			if john.Relationships[awayHannah] == nil || john.Narrative == nil || john.BusinessownerState == nil || john.RestockPolicy == nil {
				t.Errorf("he has relationships %v, story %v, trade %v, stock rules %v", john.Relationships, john.Narrative, john.BusinessownerState, john.RestockPolicy)
			}
		})
	}
}

// TestIntegration_AwayTravel_WhileTheEngineSaves: he goes and comes all the time while saves
// are made. Whatever moment a save takes, it holds one John with all that he owns. Run it
// with -race too.
func TestIntegration_AwayTravel_WhileTheEngineSaves(t *testing.T) {
	v := newAwayVillage(t)
	coins, goods, _ := johnsWealth(v.w)
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan struct{})
	go func() { v.w.Run(ctx); close(ran) }()
	defer func() { cancel(); <-ran }()

	// First the one moment that matters: he goes, or comes, after the save has made its
	// copy of the world and before it writes. The save holds the world of before.
	for _, c := range []struct {
		move sim.Command
		away bool // as the save must have it
	}{
		{sim.SendAway(awayJohn, 15, []sim.ActorInventoryRow{{ItemKind: "flour", Quantity: 5}}, v.now), false},
		{sim.BringBack(awayJohn, v.now), true},
	} {
		if _, err := sim.CheckpointNow(ctx, v.w, func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
			if _, err := v.w.Send(c.move); err != nil {
				return err
			}
			return SaveWorld(ctx, v.repo, cp)
		}); err != nil {
			t.Fatal(err)
		}
		saved, err := LoadWorld(ctx, v.repo, true)
		if err != nil {
			t.Fatal(err)
		}
		if gotCoins, gotGoods, away := johnsWealth(saved); away != c.away || gotCoins != coins || !maps.Equal(gotGoods, goods) {
			t.Errorf("he moved during the save: away %t, %d coins and %v; want %t, %d and %v", away, gotCoins, gotGoods, c.away, coins, goods)
		}
	}

	stop, traveled := make(chan struct{}), make(chan int, 1)
	stopOnce := sync.OnceFunc(func() { close(stop) })
	defer func() { stopOnce(); <-traveled }() // before the world ends, also after a Fatal
	go func() {
		trips := 0
		for {
			select {
			case <-stop:
				traveled <- trips
				close(traveled)
				return
			default:
			}
			// Two operators at once: one of the two commands is refused each time.
			for range 2 {
				_, _ = v.w.Send(sim.SendAway(awayJohn, 15, []sim.ActorInventoryRow{{ItemKind: "flour", Quantity: 5}}, v.now))
			}
			for range 2 {
				_, _ = v.w.Send(sim.BringBack(awayJohn, v.now))
			}
			trips++
		}
	}()
	seen := map[bool]int{}
	for i := 0; i < 200 && (i < 20 || seen[true] == 0 || seen[false] == 0); i++ {
		if _, err := sim.CheckpointNow(ctx, v.w, func(ctx context.Context, cp *sim.CheckpointSnapshot) error { return SaveWorld(ctx, v.repo, cp) }); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
		saved, err := LoadWorld(ctx, v.repo, true)
		if err != nil {
			t.Fatalf("start from save %d: %v", i, err)
		}
		gotCoins, gotGoods, away := johnsWealth(saved)
		seen[away]++
		if gotCoins != coins || !maps.Equal(gotGoods, goods) {
			t.Fatalf("save %d, away %t: %d coins and %v, want %d and %v", i, away, gotCoins, gotGoods, coins, goods)
		}
	}
	stopOnce()
	if trips := <-traveled; trips == 0 || seen[true] == 0 || seen[false] == 0 {
		t.Errorf("%d trips, %d saves with him away and %d with him here: this shows nothing", trips, seen[true], seen[false])
	}
}

// TestIntegration_AwayTravel_HisPlaceIsGone: his shop is taken down while he is away. He
// comes home without a trade, and the village is saved and starts.
func TestIntegration_AwayTravel_HisPlaceIsGone(t *testing.T) {
	v := newAwayVillage(t)
	if _, err := sim.SendAway(awayJohn, 15, nil, v.now).Fn(v.w); err != nil {
		t.Fatal(err)
	}
	// By the engine itself, while it runs.
	delete(v.w.Structures, awayStore)
	delete(v.w.VillageObjects, sim.VillageObjectID(awayStore))
	if _, err := sim.BringBack(awayJohn, v.now.Add(time.Hour)).Fn(v.w); err != nil {
		t.Fatal(err)
	}
	if john := v.w.Actors[awayJohn]; john.WorkStructureID != "" || john.HomeStructureID != awayHouse {
		t.Errorf("work %q and home %q, want none and his house", john.WorkStructureID, john.HomeStructureID)
	}
	v.restart("with him back")
	if v.w.Actors[awayJohn] == nil {
		t.Error("he is not in the village after the start")
	}
}
