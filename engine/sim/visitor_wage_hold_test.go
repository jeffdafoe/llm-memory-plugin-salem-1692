package sim_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// visitor_wage_hold_test.go — LLM-1588: the coin wage of a hire is set aside from what a
// visitor can spend when the hire is agreed, and given back once when the job ends.

// hiredAt is 13:00 UTC, 9 in the morning in the village: a job of four hours ends the same day.
var hiredAt = time.Date(2026, 6, 24, 13, 0, 0, 0, time.UTC)

// visitorHireWorld is a trader with a wallet and what is left of his trip budget, in one
// conversation with two hands and a shopkeeper.
func visitorHireWorld(t *testing.T, wallet, budget int, pack map[sim.ItemKind]int) (*sim.World, func()) {
	t.Helper()
	w, stop := buildLaborWorld(t, "h1", "sc1", []laborActor{
		{id: "anne", displayName: "Anne Walker", huddleID: "h1", worker: true},
		{id: "lewis", displayName: "Lewis Walker", huddleID: "h1", worker: true},
		{id: "josiah", displayName: "Josiah Thorne", huddleID: "h1"},
		{id: "tobias", displayName: "Tobias Hewes", huddleID: "h1", coins: wallet, inventory: pack},
	})
	inWorld(t, w, func(world *sim.World) {
		world.Actors["tobias"].VisitorState = &sim.VisitorState{SpendBudget: budget}
	})
	return w, stop
}

func inWorld(t *testing.T, w *sim.World, fn func(*sim.World)) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { fn(world); return nil, nil }}); err != nil {
		t.Fatalf("world command: %v", err)
	}
}

// wantPurse checks the trader's wallet, what he can spend, and how many wages he holds.
func wantPurse(t *testing.T, w *sim.World, when string, wallet, spendable, holds int) {
	t.Helper()
	inWorld(t, w, func(world *sim.World) {
		a := world.Actors["tobias"]
		if a.Coins != wallet || a.SpendableCoins(sim.CoinForGoods) != spendable || len(a.VisitorState.WagesHeld) != holds {
			t.Errorf("%s: wallet %d, spendable %d, holds %v; want %d, %d and %d hold(s)",
				when, a.Coins, a.SpendableCoins(sim.CoinForGoods), a.VisitorState.WagesHeld, wallet, spendable, holds)
		}
	})
}

// solicitHire is the hire that the worker asks for and the trader accepts.
func solicitHire(t *testing.T, w *sim.World, worker sim.ActorID, reward int) sim.LaborID {
	t.Helper()
	res, err := w.Send(sim.SolicitWork(worker, "Tobias Hewes", reward, nil, 240, hiredAt))
	if err != nil {
		t.Fatalf("SolicitWork: %v", err)
	}
	return acceptHire(t, w, "tobias", res.(sim.LaborSolicitResult).ID)
}

// offerHire is the hire that the trader offers and the worker accepts.
func offerHire(t *testing.T, w *sim.World, worker sim.ActorID, name string, reward int, goods []sim.PayItemInput) sim.LaborID {
	t.Helper()
	res, err := w.Send(sim.OfferWork("tobias", name, reward, goods, 240, hiredAt))
	if err != nil {
		t.Fatalf("OfferWork: %v", err)
	}
	return acceptHire(t, w, worker, res.(sim.LaborOfferResult).ID)
}

func acceptHire(t *testing.T, w *sim.World, acceptor sim.ActorID, id sim.LaborID) sim.LaborID {
	t.Helper()
	res, err := w.Send(sim.AcceptWork(acceptor, id, hiredAt))
	if err != nil {
		t.Fatalf("AcceptWork: %v", err)
	}
	if got := res.(sim.LaborAcceptResult).State; got != sim.LaborStateWorking {
		t.Fatalf("hire state = %q, want working", got)
	}
	return id
}

// spend pays the shopkeeper out of the trader's purse. Pay is for players only, and is the
// shortest of the doors that ask SpendableCoins and draw the budget, so he is one for this call.
func spend(t *testing.T, w *sim.World, amount int) (err error) {
	t.Helper()
	inWorld(t, w, func(world *sim.World) {
		a := world.Actors["tobias"]
		kind := a.Kind
		a.Kind = sim.KindPC
		_, err = sim.Pay("tobias", "Josiah Thorne", amount, "", hiredAt).Fn(world)
		a.Kind = kind
	})
	return err
}

// sweepAt runs the labor sweep, twice: a job that has ended must give nothing back again.
func sweepAt(t *testing.T, w *sim.World, at time.Time) {
	t.Helper()
	for range 2 {
		if _, err := w.Send(sim.EvaluateLaborLedgerSweep(at)); err != nil {
			t.Fatalf("EvaluateLaborLedgerSweep: %v", err)
		}
	}
}

// The live case of 2026-12-24: hired for 8 with 57 to spend, then 57 spent at the store and 51
// taken in. Now he can spend 49, and she is paid. Both ways to agree a hire take the hold.
func TestVisitorWageHeld_SpentOutTraderPaysHisHand(t *testing.T) {
	hires := map[string]func(*testing.T, *sim.World) sim.LaborID{
		"she asked": func(t *testing.T, w *sim.World) sim.LaborID { return solicitHire(t, w, "anne", 8) },
		"he offered": func(t *testing.T, w *sim.World) sim.LaborID {
			return offerHire(t, w, "anne", "Anne Walker", 8, nil)
		},
	}
	for name, hire := range hires {
		t.Run(name, func(t *testing.T) {
			w, stop := visitorHireWorld(t, 57, 57, nil)
			defer stop()
			id := hire(t, w)
			wantPurse(t, w, "after the hire", 57, 49, 1)

			if err := spend(t, w, 57); err == nil || !strings.Contains(err.Error(), "only 49 coins to spend") {
				t.Fatalf("spending the wage he had promised: err = %v", err)
			}
			if err := spend(t, w, 49); err != nil {
				t.Fatalf("spending what is his to spend: %v", err)
			}
			inWorld(t, w, func(world *sim.World) { world.Actors["tobias"].Coins += 51 }) // his sales
			wantPurse(t, w, "spent out, with takings", 59, 0, 1)

			sweepAt(t, w, hiredAt.Add(4*time.Hour+time.Minute))
			if o := readLaborLedger(t, w)[id]; o.State != sim.LaborStateCompleted {
				t.Errorf("job = %q, want completed", o.State)
			}
			if got := readActor(t, w, "anne").Coins; got != 8 {
				t.Errorf("Anne has %d coins, want her 8", got)
			}
			wantPurse(t, w, "after he paid", 51, 0, 0) // the takings are still not his to spend
		})
	}
}

// A visitor who cannot cover the wage is refused at the hire, and a wage already promised is
// not there for a second hand.
func TestVisitorWageHeld_RefusedAtTheHire(t *testing.T) {
	w, stop := visitorHireWorld(t, 40, 10, nil)
	defer stop()
	refused := func(when string, reward int, says string) {
		t.Helper()
		_, err := w.Send(sim.OfferWork("tobias", "Lewis Walker", reward, nil, 240, hiredAt))
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: offer of %d: err = %v, want it to say %q", when, reward, err, says)
		}
	}
	refused("before any hire", 11, "you have only 10 coins")
	solicitHire(t, w, "anne", 8)
	refused("with 8 promised", 3, "you have only 2 coins")

	// Asked by the hand, he cannot take him on either.
	res, err := w.Send(sim.SolicitWork("lewis", "Tobias Hewes", 3, nil, 240, hiredAt))
	if err != nil {
		t.Fatalf("SolicitWork: %v", err)
	}
	if got := res.(sim.LaborSolicitResult).State; got != sim.LaborStateDeclined {
		t.Errorf("solicited hire he cannot cover = %q, want declined", got)
	}
	wantPurse(t, w, "after the refusals", 40, 2, 1)
}

// Two hires that he could cover one at a time: the second accept finds the coins promised.
func TestVisitorWageHeld_SecondAcceptFindsItPromised(t *testing.T) {
	w, stop := visitorHireWorld(t, 10, 10, nil)
	defer stop()
	asked, err := w.Send(sim.SolicitWork("lewis", "Tobias Hewes", 8, nil, 240, hiredAt))
	if err != nil {
		t.Fatalf("SolicitWork: %v", err)
	}
	offerHire(t, w, "anne", "Anne Walker", 8, nil)
	res, err := w.Send(sim.AcceptWork("tobias", asked.(sim.LaborSolicitResult).ID, hiredAt))
	if err != nil {
		t.Fatalf("AcceptWork: %v", err)
	}
	if got := res.(sim.LaborAcceptResult).State; got != sim.LaborStateFailedUnavailable {
		t.Errorf("second hire = %q, want failed_unavailable", got)
	}
	wantPurse(t, w, "one hired", 10, 2, 1)
}

// However a job ends without being paid, the wage goes back once.
func TestVisitorWageHeld_GivenBackOnce(t *testing.T) {
	later := hiredAt.Add(4*time.Hour + time.Minute)
	reseed := func(state sim.LaborLedgerState, startsAt time.Time) func(*testing.T, *sim.World, sim.LaborID) {
		return func(t *testing.T, w *sim.World, id sim.LaborID) {
			inWorld(t, w, func(world *sim.World) {
				o, anne := world.LaborLedger[id], world.Actors["anne"]
				o.State, o.StartsAt, o.WorkingUntil = state, startsAt, nil
				o.EnRouteDeadline = hiredAt.Add(time.Hour)
				anne.State, anne.LaborID, anne.LaboringUntil = sim.StateIdle, 0, nil
			})
		}
	}
	cases := []struct {
		name string
		end  func(*testing.T, *sim.World, sim.LaborID)
		want sim.LaborLedgerState
	}{
		{"the worker is gone", func(t *testing.T, w *sim.World, _ sim.LaborID) {
			inWorld(t, w, func(world *sim.World) { delete(world.Actors, "anne") })
		}, sim.LaborStateFailedUnavailable},
		{"the goods of the wage are gone", func(t *testing.T, w *sim.World, _ sim.LaborID) {
			inWorld(t, w, func(world *sim.World) { delete(world.Actors["tobias"].Inventory, "salt") })
		}, sim.LaborStateFailedUnavailable},
		// A visitor keeps no shop, so today his jobs begin where they are agreed. If one is
		// ever on the way or booked, its end gives the wage back too.
		{"she never came", reseed(sim.LaborStateEnRoute, time.Time{}), sim.LaborStateFailedUnavailable},
		{"it was called off", func(t *testing.T, w *sim.World, id sim.LaborID) {
			reseed(sim.LaborStateBooked, later.Add(time.Hour))(t, w, id)
			if _, err := w.Send(sim.CallOffWork("anne", id, "", false, later)); err != nil {
				t.Fatalf("CallOffWork: %v", err)
			}
		}, sim.LaborStateCalledOff},
		{"the booking lapsed", reseed(sim.LaborStateEnRoute, hiredAt), sim.LaborStateFailedUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := visitorHireWorld(t, 40, 20, map[sim.ItemKind]int{"salt": 1})
			defer stop()
			id := offerHire(t, w, "anne", "Anne Walker", 8, []sim.PayItemInput{{Item: "salt", Qty: 1}})
			wantPurse(t, w, "after the hire", 40, 12, 1)
			tc.end(t, w, id)
			sweepAt(t, w, later)
			if o := readLaborLedger(t, w)[id]; o.State != tc.want {
				t.Errorf("job = %q, want %q", o.State, tc.want)
			}
			wantPurse(t, w, "after it ended", 40, 20, 0)
		})
	}
}

// The village's evening ends a job early (LLM-190), and it is paid from the hold like any other.
func TestVisitorWageHeld_JobEndsAtDusk(t *testing.T) {
	w, stop := visitorHireWorld(t, 8, 8, nil)
	defer stop()
	inWorld(t, w, func(world *sim.World) {
		world.Settings.DawnTime, world.Settings.DuskTime, world.Settings.Location = "07:00", "15:00", time.UTC
	})
	id := solicitHire(t, w, "anne", 8)
	dusk := time.Date(2026, 6, 24, 15, 0, 0, 0, time.UTC)
	if o := readLaborLedger(t, w)[id]; o.WorkingUntil == nil || !o.WorkingUntil.Equal(dusk) {
		t.Fatalf("job ends at %v, want dusk", o.WorkingUntil)
	}
	sweepAt(t, w, dusk)
	if got := readActor(t, w, "anne").Coins; got != 8 {
		t.Errorf("Anne has %d coins, want her 8", got)
	}
	wantPurse(t, w, "after dusk", 0, 0, 0)
}

// An offer that nobody took holds nothing, so its end gives nothing back.
func TestVisitorWageHeld_OpenOfferHoldsNothing(t *testing.T) {
	ends := map[string]func(*testing.T, *sim.World, sim.LaborID){
		"declined": func(t *testing.T, w *sim.World, id sim.LaborID) {
			if _, err := w.Send(sim.DeclineWork("anne", id, hiredAt)); err != nil {
				t.Fatalf("DeclineWork: %v", err)
			}
		},
		"expired": func(t *testing.T, w *sim.World, _ sim.LaborID) { sweepAt(t, w, hiredAt.Add(time.Hour)) },
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			w, stop := visitorHireWorld(t, 40, 20, nil)
			defer stop()
			res, err := w.Send(sim.OfferWork("tobias", "Anne Walker", 8, nil, 240, hiredAt))
			if err != nil {
				t.Fatalf("OfferWork: %v", err)
			}
			wantPurse(t, w, "offered", 40, 20, 0)
			end(t, w, res.(sim.LaborOfferResult).ID)
			wantPurse(t, w, "ended", 40, 20, 0)
		})
	}
}

// After a restart a hold stands for as long as its job does. The job that did not come through
// (live 2026-12-03: the worker had fallen asleep, and the contract was dropped) gives it back.
func TestVisitorWageHeld_Restart(t *testing.T) {
	now := time.Now().UTC()
	until := now.Add(-time.Minute) // it ended while the engine was down
	accepted := now.Add(-4 * time.Hour)
	for _, tc := range []struct {
		name             string
		worker           *sim.Actor
		boss             sim.ActorID // who the contract names as employer
		spendable, holds int
	}{
		{"the job came through", laboringActor("anne"), "vstr-1", 12, 1},
		{"the job was dropped", plainActor("anne", sim.StateSleeping), "vstr-1", 20, 0},
		{"the job is another man's", laboringActor("anne"), "josiah", 20, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, handles := mem.NewRepository()
			handles.Actors.Seed(map[sim.ActorID]*sim.Actor{"anne": tc.worker, "josiah": plainActor("josiah", sim.StateIdle)})
			trader := newVisitorFixture("vstr-1", now.Add(6*time.Hour), "")
			trader.Coins = 40
			trader.VisitorState.SpendBudget = 12
			trader.VisitorState.WagesHeld = map[sim.LaborID]int{7: 8}
			handles.Visitors.Seed(map[sim.ActorID]*sim.LoadedVisitor{"vstr-1": trader})
			handles.LaborContracts.Seed(map[sim.LaborID]*sim.LaborOffer{7: {
				ID: 7, WorkerID: "anne", EmployerID: tc.boss, State: sim.LaborStateWorking, Reward: 8, DurationMin: 240,
				AcceptedAt: &accepted, WorkStartedAt: &accepted, WorkingUntil: &until,
			}})
			w, err := sim.LoadWorld(context.Background(), repo)
			if err != nil {
				t.Fatalf("LoadWorld: %v", err)
			}
			a := w.Actors["vstr-1"]
			if a.Coins != 40 || a.SpendableCoins(sim.CoinForGoods) != tc.spendable || len(a.VisitorState.WagesHeld) != tc.holds {
				t.Errorf("wallet %d, spendable %d, holds %v; want 40, %d and %d hold(s)",
					a.Coins, a.SpendableCoins(sim.CoinForGoods), a.VisitorState.WagesHeld, tc.spendable, tc.holds)
			}
			if _, err := sim.EvaluateLaborLedgerSweep(now).Fn(w); err != nil {
				t.Fatalf("EvaluateLaborLedgerSweep: %v", err)
			}
			if tc.holds == 1 && (w.Actors["anne"].Coins != 8 || a.Coins != 32 || a.SpendableCoins(sim.CoinForGoods) != 12) {
				t.Errorf("after the resumed job: Anne %d, trader %d of which %d to spend; want 8, 32 and 12",
					w.Actors["anne"].Coins, a.Coins, a.SpendableCoins(sim.CoinForGoods))
			}
		})
	}
}

// A wallet below the budget (the court took coins from him, or an operator did) still keeps
// the wage.
func TestVisitorWageHeld_WalletBelowBudget(t *testing.T) {
	w, stop := visitorHireWorld(t, 10, 20, nil)
	defer stop()
	solicitHire(t, w, "anne", 8)
	wantPurse(t, w, "after the hire", 10, 2, 1)
	if got := w.Published().Actors["tobias"].SpendableCoins(sim.CoinForGoods); got != 2 {
		t.Errorf("his prompt says that he can spend %d, want 2", got)
	}
	if err := spend(t, w, 3); err == nil {
		t.Fatal("he spent a coin of the wage he had promised")
	}
	if err := spend(t, w, 2); err != nil {
		t.Fatalf("spending what is his to spend: %v", err)
	}
	wantPurse(t, w, "spent out", 8, 0, 1)
	sweepAt(t, w, hiredAt.Add(4*time.Hour+time.Minute))
	if got := readActor(t, w, "anne").Coins; got != 8 {
		t.Errorf("Anne has %d coins, want her 8", got)
	}
	wantPurse(t, w, "after he paid", 0, 0, 0)
}

// A snapshot keeps the holds of its own moment: other goroutines read it while the world
// goes on.
func TestVisitorWageHeld_SnapshotKeepsItsOwn(t *testing.T) {
	w, stop := visitorHireWorld(t, 40, 20, nil)
	defer stop()
	solicitHire(t, w, "anne", 8)
	then := w.Published().Actors["tobias"]
	sweepAt(t, w, hiredAt.Add(4*time.Hour+time.Minute))
	wantPurse(t, w, "after he paid", 32, 12, 0)
	if then.PromisedWages() != 8 || then.SpendableCoins(sim.CoinForGoods) != 12 {
		t.Errorf("the earlier snapshot has %d promised and %d to spend, want 8 and 12", then.PromisedWages(), then.SpendableCoins(sim.CoinForGoods))
	}
	if now := w.Published().Actors["tobias"]; now.PromisedWages() != 0 {
		t.Errorf("the new snapshot still has %d promised", now.PromisedWages())
	}
}

// A resident's wage is not held: what he cannot pay in the end, he owes (LLM-1536).
func TestVisitorWageHeld_ResidentHoldsNothing(t *testing.T) {
	w, stop := visitorHireWorld(t, 20, 20, nil)
	defer stop()
	inWorld(t, w, func(world *sim.World) { world.Actors["tobias"].VisitorState = nil })
	solicitHire(t, w, "anne", 8)
	inWorld(t, w, func(world *sim.World) {
		if got := world.Actors["tobias"].SpendableCoins(sim.CoinForGoods); got != 20 {
			t.Errorf("resident can spend %d after a hire, want all 20", got)
		}
	})
}
