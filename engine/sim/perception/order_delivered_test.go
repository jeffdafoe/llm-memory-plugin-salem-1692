package perception

import (
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// order_delivered_test.go — LLM-1368. A delivered order stays in the world until the
// next boot, so every prompt is built with such orders beside the open ones.

// Over every scenario in the matrix: orders that were delivered between the subject and
// everyone else, both ways, for every kind of good and service, change nothing in the
// prompt. They carry all that an order can have by then (finished, word given, a
// deposit), with a deadline that has passed and with one still to come, so a cue that
// forgot to look at the state shows up here.
func TestDeliveredOrdersAreNeverInThePrompt(t *testing.T) {
	const firstID = sim.OrderID(9_000_000)
	for _, sc := range perceptionScenarios {
		t.Run(sc.name, func(t *testing.T) {
			want := renderScenario(sc)

			for _, left := range []time.Duration{-time.Hour, 5 * time.Hour} {
				snap, subject, warrants := sc.build()
				orders := make(map[sim.OrderID]*sim.Order, len(snap.Orders))
				for id, o := range snap.Orders {
					orders[id] = o
				}
				placed, done := snap.PublishedAt.Add(-5*time.Hour), snap.PublishedAt.Add(-time.Hour)
				deadline := snap.PublishedAt.Add(left)
				deliver := func(id sim.OrderID, buyer, seller sim.ActorID, item sim.ItemKind, readyBy time.Time) {
					orders[id] = &sim.Order{
						ID: id, LedgerID: sim.LedgerID(id), State: sim.OrderStateDelivered, DeliveredAt: &done,
						BuyerID: buyer, SellerID: seller, ConsumerIDs: []sim.ActorID{buyer}, Item: item, Qty: 2, Amount: 9, Deposit: 4,
						CreatedAt: placed, ReadyBy: readyBy, ExpiresAt: deadline,
						GoodsReadyAt: &placed, WordGivenAt: &placed, AgreedExpiresAt: &deadline,
					}
				}

				kinds := []sim.ItemKind{sim.ShovelItemKind}
				for kind := range snap.ItemKinds {
					kinds = append(kinds, kind)
				}
				slices.Sort(kinds)
				kinds = slices.Compact(kinds)
				next := firstID
				for other := range snap.Actors {
					if other == subject {
						continue
					}
					for _, kind := range kinds {
						deliver(next, other, subject, kind, snap.LocalDateUTC)
						deliver(next+1, subject, other, kind, snap.LocalDateUTC)
						next += 2
					}
				}
				// A sale that reads as settled, and whose order is done too.
				for id, e := range snap.PayLedger {
					if oid := sim.OrderID(id); e != nil && e.State == sim.PayLedgerStateAccepted && orders[oid] == nil {
						deliver(oid, e.BuyerID, e.SellerID, e.ItemKind, snap.LocalDateUTC)
					}
				}
				snap.Orders = orders

				if got := combinedPrompt(Render(Build(snap, subject, warrants, sc.opts...), DefaultRenderConfig())); got != want {
					t.Errorf("%v left: the prompt changed.\nwith the delivered orders:\n%s\n\nwithout:\n%s", left, got, want)
				}
			}
		})
	}
}
