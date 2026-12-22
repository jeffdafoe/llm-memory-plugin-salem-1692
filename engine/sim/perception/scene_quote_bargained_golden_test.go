package perception

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// scene_quote_bargained_golden_test.go — LLM-1460: what the two read after the seller
// accepts a lower offer for goods he had offered to the buyer.

const (
	bargainAsa    = sim.ActorID("asa")
	bargainHannah = sim.ActorID("hannah")
	bargainInn    = sim.StructureID("inn")
)

func bargainSalt() map[sim.ItemKind]*sim.ItemKindDef {
	return map[sim.ItemKind]*sim.ItemKindDef{"salt": {
		Name: "salt", DisplayLabel: "salt", DisplayLabelSingular: "sack of salt", DisplayLabelPlural: "sacks of salt",
		Capabilities: []string{"portable"},
	}}
}

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "seller_who_accepted_lower_offer_for_his_last_stock",
		summary: "LLM-1460: the live scene of 2026-12-22 at the Inn. Asa Larkin offered Hannah Boggs 2 sacks of salt for 14 " +
			"coins, she bid 10, and he has just accepted. It was his last salt. The golden pins that he reads the sale and " +
			"nothing against it: no \"## An offer you couldn't keep\", and no open offer to her. Live he read that he no longer " +
			"had the salt to give, told her that he had sold it on the road, and she asked for her coins back.",
		build: sellerWhoAcceptedLowerOfferForHisLastStock,
	})
}

func sellerWhoAcceptedLowerOfferForHisLastStock() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	now := 902 // 15:02
	published := time.Date(2026, 12, 22, 20, 2, 41, 0, time.UTC)
	sold := published.Add(-11 * time.Second)
	salt := []sim.QuoteLine{{ItemKind: "salt", Qty: 2}}
	asa := &sim.ActorSnapshot{
		Kind: sim.KindNPCShared, DisplayName: "Asa Larkin", Role: "salt-peddler", State: sim.StateIdle,
		InsideStructureID: bargainInn, CurrentHuddleID: "h1", Coins: 24,
		Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{},
		Acquaintances: map[string]sim.Acquaintance{"Hannah Boggs": {}},
	}
	hannah := &sim.ActorSnapshot{
		Kind: sim.KindNPCStateful, DisplayName: "Hannah Boggs", Role: "innkeeper", State: sim.StateIdle,
		InsideStructureID: bargainInn, WorkStructureID: bargainInn, CurrentHuddleID: "h1",
		Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{"salt": 2},
	}
	snap := &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		ItemKinds:        bargainSalt(),
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{bargainAsa: asa, bargainHannah: hannah},
		// The state the accept leaves: closed on her terms, not fallen short.
		Quotes: map[sim.QuoteID]*sim.SceneQuote{1: {
			ID: 1, SceneID: "sc1", SellerID: bargainAsa, TargetBuyer: bargainHannah, Lines: salt, Amount: 14,
			State: sim.SceneQuoteStateBargained, CreatedAt: published.Add(-27 * time.Second), ResolvedAt: sold,
		}},
		PayLedger: map[sim.LedgerID]*sim.PayLedgerEntry{19135: {
			ID: 19135, BuyerID: bargainHannah, SellerID: bargainAsa, ItemKind: "salt", Qty: 2, Amount: 10,
			State: sim.PayLedgerStateAccepted, SceneID: "sc1", HuddleID: "h1", ResolvedAt: sold,
		}},
		Scenes: map[sim.SceneID]*sim.Scene{},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{bargainAsa: {}, bargainHannah: {}}},
		},
		Structures: map[sim.StructureID]*sim.Structure{bargainInn: plainStructure(bargainInn, "Inn")},
		ActionLog: []sim.ActionLogEntry{{
			Seq: 1, ActorID: bargainAsa, OccurredAt: sold, ActionType: sim.ActionTypeDelivered, HuddleID: "h1",
			Text: "2x salt", Goods: []sim.ItemKindQty{{Kind: "salt", Qty: 2}}, CounterpartyName: "Hannah Boggs",
		}},
		CoinRecord: map[sim.ActorID]map[sim.ActorID]*sim.CoinPairRecord{
			bargainAsa: {bargainHannah: {Received: []sim.CoinPayment{{At: sold, Amount: 10, Kind: sim.CoinPaymentForGoods}}}},
		},
		CoinRecordWindow: sim.DefaultCoinRecordWindow,
	}
	return snap, bargainAsa, nil
}

// TestAcceptedBid_NobodyReadsABrokenOffer makes the sale in a live world, because the
// golden above starts from the state that the accept has to leave.
func TestAcceptedBid_NobodyReadsABrokenOffer(t *testing.T) {
	for _, tc := range []struct {
		name  string
		buyer sim.ActorID // who his offer is addressed to; "" is a public offer
		stock int
	}{
		{"offered to her, his last stock", bargainHannah, 2},
		{"offered to her, stock left", bargainHannah, 6},
		{"offered to anyone, his last stock", "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, handles := mem.NewRepository()
			handles.ItemKinds.Seed(bargainSalt())
			person := func(id sim.ActorID, name string, coins, salt int) *sim.Actor {
				return &sim.Actor{ID: id, DisplayName: name, Kind: sim.KindNPCShared, State: sim.StateIdle, Coins: coins,
					Inventory: map[sim.ItemKind]int{"salt": salt}, CurrentHuddleID: "h1",
					RecentActions: sim.NewRingBuffer[sim.Action](4)}
			}
			handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
				bargainAsa:    person(bargainAsa, "Asa Larkin", 14, tc.stock),
				bargainHannah: person(bargainHannah, "Hannah Boggs", 30, 0),
			})
			w, err := sim.LoadWorld(context.Background(), repo)
			if err != nil {
				t.Fatalf("LoadWorld: %v", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				w.Run(ctx)
				close(done)
			}()
			defer func() { cancel(); <-done }()

			at := time.Now().UTC()
			send(t, w, func(world *sim.World) (any, error) {
				cascade.RegisterActionLog(ctx, world)
				world.Huddles["h1"] = &sim.Huddle{ID: "h1", StartedAt: at,
					Members: map[sim.ActorID]struct{}{bargainAsa: {}, bargainHannah: {}}}
				world.Scenes["sc1"] = &sim.Scene{ID: "sc1", OriginAt: at, Bound: sim.NewUnboundedBound(),
					Huddles: map[sim.HuddleID]struct{}{"h1": {}}}
				world.Quotes[1] = &sim.SceneQuote{ID: 1, SceneID: "sc1", SellerID: bargainAsa, TargetBuyer: tc.buyer,
					Lines: []sim.QuoteLine{{ItemKind: "salt", Qty: 2}}, Amount: 14, State: sim.SceneQuoteStateActive,
					CreatedAt: at, ExpiresAt: at.Add(10 * time.Minute)}
				world.PayLedger[1] = &sim.PayLedgerEntry{ID: 1, BuyerID: bargainHannah, SellerID: bargainAsa,
					ItemKind: "salt", Qty: 2, Amount: 10, State: sim.PayLedgerStatePending,
					CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute), SceneID: "sc1", HuddleID: "h1"}
				return nil, nil
			})
			prompt := func(id sim.ActorID) string {
				return combinedPrompt(Render(Build(w.Published(), id, nil), DefaultRenderConfig()))
			}
			// Both read the offer before the sale, so its absence afterwards means something.
			if his := prompt(bargainAsa); !strings.Contains(his, "## Offers you've put out") {
				t.Errorf("before the sale he does not read his own offer:\n%s", his)
			}
			if hers := prompt(bargainHannah); tc.buyer != "" && !strings.Contains(hers, "## Offers made to you") {
				t.Errorf("before the sale she does not read his offer to her:\n%s", hers)
			}
			if state := send(t, w, sim.AcceptPay(bargainAsa, 1, at).Fn); state != sim.PayLedgerStateAccepted {
				t.Fatalf("the accept left the offer %v", state)
			}

			if got := w.Published().Quotes[1].State; got != sim.SceneQuoteStateBargained {
				t.Errorf("his offer is %q after the sale, want %q", got, sim.SceneQuoteStateBargained)
			}
			his, hers := prompt(bargainAsa), prompt(bargainHannah)
			if want := "You delivered 2 sacks of salt to Hannah Boggs"; !strings.Contains(his, want) {
				t.Errorf("he does not read %q:\n%s", want, his)
			}
			for who, text := range map[string]string{"he": his, "she": hers} {
				for _, stale := range []string{"## An offer you couldn't keep", "## Offers you've put out", "## Offers made to you"} {
					if strings.Contains(text, stale) {
						t.Errorf("%s still reads %q after the sale:\n%s", who, stale, text)
					}
				}
			}
		})
	}
}
