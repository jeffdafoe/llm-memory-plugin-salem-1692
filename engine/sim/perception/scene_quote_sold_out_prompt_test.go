package perception

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// TestTakenQuote_SellerReadsNoBrokenOffer makes the sale in a live world and reads the
// seller's next prompt (LLM-1467). Asa has two offers of his salt out, 3 sacks and 2.
// Hannah takes the 3, and he has too few left for the 2.
func TestTakenQuote_SellerReadsNoBrokenOffer(t *testing.T) {
	const broken = "## An offer you couldn't keep"
	for _, tc := range []struct {
		name   string
		to     sim.ActorID // who the offer of 2 is addressed to; "" is a public offer
		stock  int
		broken bool // he reads that he broke the offer
		open   bool // he still reads it as open
	}{
		{"to her, none left", bargainHannah, 3, false, false},
		{"to anyone, none left", "", 3, false, false},
		{"to anyone, enough left", "", 5, false, true},
		{"to another buyer, none left", "joseph", 3, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, handles := mem.NewRepository()
			handles.ItemKinds.Seed(bargainSalt())
			person := func(id sim.ActorID, name string, salt int) *sim.Actor {
				return &sim.Actor{ID: id, DisplayName: name, Kind: sim.KindNPCShared, State: sim.StateIdle, Coins: 30,
					Goods: sim.GoodsOf(map[sim.ItemKind]int{"salt": salt}), CurrentHuddleID: "h1",
					RecentActions: sim.NewRingBuffer[sim.Action](4)}
			}
			handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
				bargainAsa:    person(bargainAsa, "Asa Larkin", tc.stock),
				bargainHannah: person(bargainHannah, "Hannah Boggs", 0),
				"joseph":      person("joseph", "Joseph Scott", 0),
			})
			w, err := sim.LoadWorld(context.Background(), repo)
			if err != nil {
				t.Fatalf("LoadWorld: %v", err)
			}
			// The world runs on its own goroutine; cancel stops it and done says that it has.
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				w.Run(ctx)
				close(done)
			}()
			defer func() { cancel(); <-done }()

			at := time.Now().UTC()
			offer := func(id sim.QuoteID, to sim.ActorID, qty int) *sim.SceneQuote {
				return &sim.SceneQuote{ID: id, SceneID: "sc1", SellerID: bargainAsa, TargetBuyer: to,
					Lines: []sim.QuoteLine{{ItemKind: "salt", Qty: qty}}, Amount: 14, State: sim.SceneQuoteStateActive,
					CreatedAt: at, ExpiresAt: at.Add(10 * time.Minute)}
			}
			send(t, w, func(world *sim.World) (any, error) {
				world.Huddles["h1"] = &sim.Huddle{ID: "h1", StartedAt: at,
					Members: map[sim.ActorID]struct{}{bargainAsa: {}, bargainHannah: {}, "joseph": {}}}
				world.Scenes["sc1"] = &sim.Scene{ID: "sc1", OriginAt: at, Bound: sim.NewUnboundedBound(),
					Huddles: map[sim.HuddleID]struct{}{"h1": {}}, QuoteIDs: []sim.QuoteID{1, 2}}
				world.Quotes[1] = offer(1, bargainHannah, 3)
				world.Quotes[2] = offer(2, tc.to, 2)
				return nil, nil
			})
			send(t, w, sim.PayWithItem(bargainHannah, "", "", 0, 14, false, nil, nil, 1, 0, "", at).Fn)

			his := combinedPrompt(Render(Build(w.Published(), bargainAsa, nil), DefaultRenderConfig()))
			if got := strings.Contains(his, broken); got != tc.broken {
				t.Errorf("he reads %q: %v, want %v:\n%s", broken, got, tc.broken, his)
			}
			if got := strings.Contains(his, "## Offers you've put out"); got != tc.open {
				t.Errorf("he reads an open offer: %v, want %v:\n%s", got, tc.open, his)
			}
		})
	}
}
