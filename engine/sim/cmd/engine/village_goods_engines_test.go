package main

import (
	"errors"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1683: somebody of Salem goes to Beverly and buys a pie that only Beverly has. He comes home
// with it and sells one, Salem is stopped and started, and the other one goes back to Beverly with
// him, where it is Beverly's own pie. With two real engines, the real coordinator and real time.
// What can go wrong on the way is in TestGoodsOfAVillage.
func TestAPieOfTwoEngines(t *testing.T) {
	t.Parallel()
	two := newTwoVillages(t)
	salem := startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	beverly := startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	made := pie("Eel pie")
	made.OfVillage = true
	if err := beverly.kinds.UpsertItemKind(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	ask(beverly, sim.SetItemKind(made).Fn)
	salem.untilWorldKnows(beverly.id, true)
	beverly.untilWorldKnows(salem.id, true)
	salem.putSign(beverly.id)
	beverly.putSign(salem.id)

	// goes sends somebody with these goods, as soon as Beverly has said what he may bring.
	goes := func(who sim.ActorID, goods ...sim.ActorInventoryRow) sim.ActorID {
		t.Helper()
		var went sim.ActorID
		salem.eventually("he goes", func(w *sim.World) bool {
			for id, a := range w.Actors {
				if who != "" && id != who || a.Coins < 5 {
					continue
				}
				if _, err := sim.StartJourney(id, beverly.id, 1, 5, goods, time.Now()).Fn(w); err == nil {
					went = id
					return true
				} else if errors.Is(err, sim.ErrNoTerms) {
					return false
				}
			}
			return false
		})
		return went
	}
	comes := func(who, guest sim.ActorID) {
		t.Helper()
		ask(salem, func(w *sim.World) (any, error) { return sim.BringBack(who, time.Now()).Fn(w) })
		beverly.goesByTheSign(guest, salem.id)
		salem.eventually("he is home", func(w *sim.World) bool { return w.Actors[who] != nil && w.AwayActors[who] == nil })
	}

	who := goes("")
	guest, err := sim.GuestActorID(salem.id, who)
	if err != nil {
		t.Fatal(err)
	}
	beverly.eventually("he comes in", func(w *sim.World) bool { return w.Actors[guest] != nil })
	ask(beverly, func(w *sim.World) (any, error) {
		w.Actors[guest].Goods.Add(eelPie, 2)
		return true, nil
	})
	comes(who, guest)
	learned := func(w *sim.World) sim.ItemKind {
		for kind, def := range w.ItemKinds {
			if def.Learned() && def.DisplayLabel == "Eel pie of Beverly" && def.Origin.Village == beverly.id && def.Origin.Key == eelPie {
				return kind
			}
		}
		return ""
	}
	buyer := ask(salem, func(w *sim.World) (sim.ActorID, error) {
		kind, john := learned(w), w.Actors[who]
		if kind == "" || john.Goods.Count(kind) != 2 {
			return "", errors.New("he has not brought two pies home")
		}
		for id, a := range w.Actors {
			if id != who && a.LLMAgent != "" {
				lot, _ := john.Goods.Take(kind, 1)
				a.Goods.PutBought(lot, john.DisplayName, time.Now())
				a.Coins, john.Coins = a.Coins-1, john.Coins+1
				return id, nil
			}
		}
		return "", errors.New("nobody to sell to")
	})

	salem.stop()
	salem = startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	salem.untilWorldKnows(beverly.id, true)
	kind := ask(salem, func(w *sim.World) (sim.ItemKind, error) {
		kind := learned(w)
		if w.Actors[buyer].Goods.Count(kind) != 1 || w.Actors[who].Goods.Count(kind) != 1 {
			return "", errors.New("after a restart the pies are not where they were")
		}
		return kind, nil
	})

	goes(who, sim.ActorInventoryRow{ItemKind: string(kind), Quantity: 1})
	beverly.eventually("he is there with Beverly's own pie", func(w *sim.World) bool {
		a := w.Actors[guest]
		return a != nil && a.Goods.Count(eelPie) == 1
	})
	ask(beverly, func(w *sim.World) (any, error) {
		for _, def := range w.ItemKinds {
			if def.Learned() {
				t.Errorf("Beverly has learned its own pie: %+v", def)
			}
		}
		return true, nil
	})
	if left := ask(salem, func(w *sim.World) (int, error) {
		n := w.AwayActors[who].Goods.Count(kind)
		for _, a := range w.Actors {
			n += a.Goods.Count(kind)
		}
		return n, nil
	}); left != 1 {
		t.Errorf("%d pies are in Salem, and there should be the one that was sold", left)
	}
}
