package sim_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// coinRowsOf gives the `paid` rows of a sink to the boot seed, as repo/pg/coin_records.go
// reads them.
type coinRowsOf struct{ sink *lapseSink }

func (c coinRowsOf) LoadPaymentsSince(context.Context, time.Time) ([]sim.CoinPaymentRow, error) {
	var out []sim.CoinPaymentRow
	for _, r := range c.sink.byType("ezekiel", sim.ActionTypePaid) {
		text := func(key string) string {
			if v, ok := r.Payload[key]; ok {
				return fmt.Sprint(v)
			}
			return ""
		}
		out = append(out, sim.CoinPaymentRow{ActorID: r.ActorID, At: r.OccurredAt, Amount: text("amount"), CounterpartyActorID: text("recipient_actor_id"),
			LedgerID: text("ledger_id"), OrderBalance: text("order_balance"), Service: text("service")})
	}
	return out, nil
}

// TestWrightJobDone_Records — LLM-1440. When the job lands, the rest of the price joins the
// deposit as coin for his work, live and after a restart, and his own trail says what he
// did. No record calls it goods or a delivery.
func TestWrightJobDone_Records(t *testing.T) {
	for _, tc := range []struct {
		item  sim.ItemKind
		start func(sim.ActorID) sim.Command
		purse int // what the owner has when the job lands; 10 of the 16 coins are still owed
		total int // what reaches the wright
		trail string
	}{
		{"equipment_service", sim.StartEquipmentService, 30, 16, "- You serviced the equipment at Ezekiel Crane's business"},
		{sim.BusinessRepairKind, func(id sim.ActorID) sim.Command { return sim.StartRepair(id) }, 3, 9, "- You mended Ezekiel Crane's business"},
	} {
		t.Run(string(tc.item), func(t *testing.T) {
			w, stop := buildWrightWorld(t)
			defer stop()
			sink := withPaidLog(t, w)
			id := bookWrightJob(t, w, tc.item, 16, 6)
			giveLewis(t, w, sim.WhetstoneKind, 1)
			giveLewis(t, w, sim.NailItemKind, 5)
			standInside(t, w)
			if _, err := w.Send(tc.start("lewis")); err != nil {
				t.Fatalf("start: %v", err)
			}
			mustSend(t, w, func(world *sim.World) { world.Actors["ezekiel"].Coins = tc.purse })
			forceComplete2h(t, w)
			if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateDelivered {
				t.Fatalf("order = %+v, want the job done", o)
			}

			done := sink.byType("lewis", sim.ActionTypeDelivered)
			if len(done) != 1 || done[0].Payload["service"] != "wright_work" || done[0].Payload["amount"] != 16 {
				t.Errorf("rows of the finished job = %+v, want one that names the service and the price agreed", done)
			}
			// The day note in llm-memory-api reads this row. Its test has the same text
			// (TestNarrateServiceDone in go/server/internal/sim), so change both.
			if tc.item == sim.BusinessRepairKind && len(done) == 1 {
				const want = `{"amount":16,"item":"business_repair","qty":1,"recipient":"Ezekiel Crane","recipient_actor_id":"ezekiel","service":"wright_work"}`
				if got, err := json.Marshal(done[0].Payload); err != nil || string(got) != want {
					t.Errorf("payload = %s (%v)\nwant %s", got, err, want)
				}
			}
			prompt := perception.Render(perception.Build(w.Published(), "lewis", nil), perception.DefaultRenderConfig())
			if text := prompt.Text + prompt.EphemeralText; !strings.Contains(text, tc.trail) || strings.Contains(text, "You delivered") {
				t.Errorf("want the trail line %q, got\n%s", tc.trail, text)
			}

			repo, handles := mem.NewRepository()
			handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
				"lewis":   {ID: "lewis", DisplayName: "Lewis Walker", RecentActions: sim.NewRingBuffer[sim.Action](4)},
				"ezekiel": {ID: "ezekiel", DisplayName: "Ezekiel Crane", RecentActions: sim.NewRingBuffer[sim.Action](4)},
			})
			repo.CoinRecords = coinRowsOf{sink}
			restarted, err := sim.LoadWorld(context.Background(), repo)
			if err != nil {
				t.Fatalf("LoadWorld: %v", err)
			}
			later := time.Now().UTC().Add(3 * time.Hour) // the job landed two hours on
			for when, d := range map[string]sim.CoinDealings{
				"live":            readDealings(t, w, "lewis", "ezekiel", later),
				"after a restart": restarted.CoinDealingsFor("lewis", "ezekiel", later),
			} {
				if d.ReceivedTotal != tc.total || d.ReceivedServices != (sim.CoinServiceTallies{2: {Count: 2, Total: tc.total}}) || d.ReceivedGoodsCount != 0 {
					t.Errorf("%s: %+v, want %d coins in 2 payments for the wright's work", when, d, tc.total)
				}
				if d.ReceivedUnaccountedTotal() != 0 {
					t.Errorf("%s: %d coins could be handed back as if they bought nothing", when, d.ReceivedUnaccountedTotal())
				}
			}
		})
	}
}
