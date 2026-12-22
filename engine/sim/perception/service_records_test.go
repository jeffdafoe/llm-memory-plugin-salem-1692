package perception

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// service_records_test.go — LLM-1440: what the coin record says
// of a service, on sales a live world makes, and the same record after a restart. The
// finished job of the wright is in sim/wright_records_test.go, which can land one.

// durableRows is a sink that keeps the rows for the restart.
type durableRows struct {
	mu   sync.Mutex
	rows []sim.DurableActionLogRow
}

func (d *durableRows) Append(_ context.Context, row sim.DurableActionLogRow) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rows = append(d.rows, row)
	return nil
}

// LoadPaymentsSince gives the rows back to a new world, as repo/pg/coin_records.go does.
func (d *durableRows) LoadPaymentsSince(context.Context, time.Time) ([]sim.CoinPaymentRow, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []sim.CoinPaymentRow
	for _, r := range d.rows {
		source, moves := map[sim.ActionType]sim.CoinPaymentSource{
			sim.ActionTypePaid: sim.CoinPaymentSourcePaid, sim.ActionTypeRefunded: sim.CoinPaymentSourceRefunded,
		}[r.ActionType]
		if !moves {
			continue
		}
		text := func(key string) string {
			if v, ok := r.Payload[key]; ok {
				return fmt.Sprint(v)
			}
			return ""
		}
		out = append(out, sim.CoinPaymentRow{Source: source, ActorID: r.ActorID, At: r.OccurredAt, Amount: text("amount"),
			CounterpartyActorID: text("recipient_actor_id"), CounterpartyName: text("recipient"),
			LedgerID: text("ledger_id"), OrderBalance: text("order_balance"), Service: text("service")})
	}
	return out, nil
}

// restarted is the coin record that a new world builds from the rows.
func (d *durableRows) restarted(t *testing.T) *sim.Snapshot {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"hannah": {ID: "hannah", DisplayName: "Hannah Boggs", Kind: sim.KindNPCShared, State: sim.StateIdle, RecentActions: sim.NewRingBuffer[sim.Action](4)},
		"lewis":  {ID: "lewis", DisplayName: "Lewis Walker", Kind: sim.KindNPCStateful, State: sim.StateIdle, RecentActions: sim.NewRingBuffer[sim.Action](4)},
	})
	repo.CoinRecords = d
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	return &sim.Snapshot{CoinRecord: sim.CloneCoinRecord(w.CoinRecord), CoinRecordWindow: w.CoinRecordWindow()}
}

// wantCoinLines checks the line of each side, in the prompt and from a restarted world.
func wantCoinLines(t *testing.T, w *sim.World, log *durableRows, buyer, seller string) {
	t.Helper()
	snap, after := w.Published(), log.restarted(t)
	for _, side := range []struct {
		me, other sim.ActorID
		name      string
		want      string
	}{{"hannah", "lewis", "Lewis Walker", buyer}, {"lewis", "hannah", "Hannah Boggs", seller}} {
		section := promptSection(combinedPrompt(Render(Build(snap, side.me, nil), DefaultRenderConfig())), "## Coin between you and those here")
		if !strings.Contains(section, "\n- "+side.want+"\n") {
			t.Errorf("%s wants the line\n%s\ngot\n%s", side.me, side.want, section)
		}
		if got := coinDealingsSentence(side.name, after.CoinDealingsFor(side.me, side.other, time.Now().UTC())); got != side.want {
			t.Errorf("after a restart %s wants the line\n%s\ngot\n%s", side.me, side.want, got)
		}
	}
}

// sellToHannah has Lewis accept Hannah's offer of 16 coins for the item.
func sellToHannah(t *testing.T, item sim.ItemKind, deposit, inDays int) (*sim.World, *durableRows, func()) {
	t.Helper()
	w, stop, now := serviceDepositCase{item: item, deposit: deposit, inDays: inDays}.offerService(t)
	log := &durableRows{}
	state := send(t, w, func(world *sim.World) (any, error) {
		cascade.RegisterActionLog(context.Background(), world)
		world.SetActionLogSink(log)
		world.Settings.LodgingCheckOutHour = 11
		return sim.AcceptPay("lewis", 77, now).Fn(world)
	})
	if state != sim.PayLedgerStateAccepted {
		t.Fatalf("accept left the offer %v", state)
	}
	return w, log, stop
}

func TestServiceSale_CoinRecord(t *testing.T) {
	for _, tc := range []struct {
		name          string
		item          sim.ItemKind
		deposit       int
		inDays        int
		buyer, seller string
	}{
		{"mending", "mending", 0, 0, "You have paid Lewis Walker 16 coins for mending clothes.", "Hannah Boggs has paid you 16 coins for mending clothes."},
		{"a room tonight", "nights_stay", 0, 0, "You have paid Lewis Walker 16 coins for lodging.", "Hannah Boggs has paid you 16 coins for lodging."},
		{"a room ahead", "nights_stay", 0, 2, "You have paid Lewis Walker 16 coins for lodging.", "Hannah Boggs has paid you 16 coins for lodging."},
		{"equipment service on a deposit", "equipment_service", 8, 0, "You have paid Lewis Walker 8 coins for work on a business.", "Hannah Boggs has paid you 8 coins for work on a business."},
		{"business repair", sim.BusinessRepairKind, 0, 0, "You have paid Lewis Walker 16 coins for work on a business.", "Hannah Boggs has paid you 16 coins for work on a business."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, log, stop := sellToHannah(t, tc.item, tc.deposit, tc.inDays)
			defer stop()
			wantCoinLines(t, w, log, tc.buyer, tc.seller)
		})
	}
}

// The order lapses undone: the deposit goes back, and the payment stays what it was for.
func TestServiceRefund_CoinRecord(t *testing.T) {
	w, log, stop := sellToHannah(t, "equipment_service", 8, 0)
	defer stop()
	lapsed := time.Now().UTC().Add(25 * time.Hour)
	send(t, w, func(world *sim.World) (any, error) { return sim.EvaluateOrderSweep(lapsed).Fn(world) })
	want := "Lewis Walker has paid you 8 coins, returned when an order lapsed, and you have paid Lewis Walker 8 coins for work on a business."
	for when, snap := range map[string]*sim.Snapshot{"live": w.Published(), "after restart": log.restarted(t)} {
		if got := coinDealingsSentence("Lewis Walker", snap.CoinDealingsFor("hannah", "lewis", lapsed)); got != want {
			t.Errorf("%s: got %q\nwant %q", when, got, want)
		}
	}
	// What came back is no coin of the owner's to hand back again.
	_, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["hannah"].Kind = sim.KindPC
		return sim.Pay("hannah", "Lewis Walker", 8, "a refund of the deposit", lapsed).Fn(world)
	}})
	if err == nil || !strings.Contains(err.Error(), "came back from an order that lapsed") {
		t.Errorf("a refund of the refund: %v", err)
	}
}
