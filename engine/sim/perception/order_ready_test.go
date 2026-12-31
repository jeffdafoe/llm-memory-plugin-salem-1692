package perception

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// promptAt builds and renders an actor's prompt from a snapshot.
func promptAt(snap *sim.Snapshot, id sim.ActorID) string {
	return combinedPrompt(Render(Build(snap, id, nil), DefaultRenderConfig()))
}

// Order 18215 replayed through the world: the batch lands, the maker sends the messenger
// with the tool's own command, the messenger really walks, and the buyer's prompt changes
// when he speaks to her and not before. As it was, paid in full, he hands her the shovel.
// With money due he brings word, and the order is still open after the hour it lapsed at
// in the village.
func TestOrder18215Replayed(t *testing.T) {
	t.Run("paid in full", func(t *testing.T) { replayOrder18215(t, 0) })
	t.Run("with a deposit", func(t *testing.T) { replayOrder18215(t, 4) })
}

func replayOrder18215(t *testing.T, deposit int) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	made := time.Date(2026, 12, 13, 15, 51, 0, 0, time.UTC)
	lapsed := time.Date(2026, 12, 14, 6, 9, 0, 0, time.UTC)

	fixture := finishedShovelSnap(nil)
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(fixture.ItemKinds)
	handles.Recipes.Seed(fixture.Recipes)
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"house": {ID: "house", Category: "structure"}})
	handles.Structures.Seed(fixture.Structures)
	objects := fixture.VillageObjects
	at := map[sim.VillageObjectID]sim.WorldPos{
		sim.VillageObjectID(shovelSmithy): {X: 320, Y: 320},
		sim.VillageObjectID(shovelFarm):   {X: 960, Y: 320},
	}
	for id, o := range objects {
		o.AssetID, o.Pos = "house", at[id]
	}
	handles.VillageObjects.Seed(objects)
	actor := func(id sim.ActorID) *sim.Actor {
		s := fixture.Actors[id]
		return &sim.Actor{
			ID: id, DisplayName: s.DisplayName, Kind: s.Kind, LLMAgent: "va", State: sim.StateIdle,
			Pos: at[sim.VillageObjectID(s.WorkStructureID)].Tile(), WorkStructureID: s.WorkStructureID, InsideStructureID: s.WorkStructureID,
			ScheduleStartMin: s.ScheduleStartMin, ScheduleEndMin: s.ScheduleEndMin, RestockPolicy: s.RestockPolicy,
			Coins: s.Coins, Needs: map[sim.NeedKey]int{},
		}
	}
	maker := actor(shovelMaker)
	maker.ProductionActivity = &sim.ProductionActivity{Item: "shovel", BatchQty: 1, RemainingSeconds: 60, LastProgressAt: made.Add(-time.Minute)}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		shovelMaker: maker,
		shovelBuyer: actor(shovelBuyer),
		"zechariah": {
			ID: "zechariah", DisplayName: "Zechariah Fox", Kind: sim.KindDecorative, State: sim.StateIdle,
			Pos: sim.WorldPos{X: 640, Y: 640}.Tile(), Attributes: map[string][]byte{sim.AttrMessenger: {}},
		},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	w.Settings.Location = loc
	order := fixture.Orders[shovelOrderID]
	order.GoodsReadyAt, order.ExpiresAt, order.LedgerID = nil, lapsed, sim.LedgerID(shovelOrderID)
	order.Deposit = deposit
	sim.RegisterSummonSubscriber(w)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	send := func(cmd sim.Command) {
		t.Helper()
		if _, err := w.Send(cmd); err != nil {
			t.Fatal(err)
		}
	}
	send(sim.Command{Fn: func(w *sim.World) (any, error) { w.Orders[shovelOrderID] = order; return nil, nil }})
	// The village clock of the prompts; the world publishes on the wall clock.
	prompt := func(id sim.ActorID, now time.Time) string {
		snap := *w.Published()
		minute := now.In(loc).Hour()*60 + now.In(loc).Minute()
		day := now.In(loc)
		snap.PublishedAt, snap.LocalMinuteOfDay, snap.VillageLocation = now, &minute, loc
		snap.LocalDateUTC = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
		return promptAt(&snap, id)
	}
	untold := "Ezekiel Crane owes you 1 shovel — expires in 858 minutes"
	if deposit > 0 {
		untold = "Ezekiel Crane owes you 1 shovel — you've put 4 coins down; 5 still to settle when you collect — expires in 858 minutes"
	}

	if got := prompt(shovelBuyer, made); !strings.Contains(got, untold) {
		t.Fatalf("before the batch her line is not %q:\n%s", untold, got)
	}
	send(sim.ApplyProduceTick(made))
	if got := prompt(shovelBuyer, made); !strings.Contains(got, untold) {
		t.Errorf("the batch landed and her line changed before any word came:\n%s", got)
	}
	if got := prompt(shovelMaker, made); !strings.Contains(got, "call send_messenger") {
		t.Fatalf("the maker is not offered to send him:\n%s", got)
	}
	send(sim.SendOrderMessenger(shovelMaker, shovelOrderID, "", made))
	reached := func() bool {
		o := w.Published().Orders[shovelOrderID]
		return o.WordGivenAt != nil || o.State == sim.OrderStateDelivered
	}
	// Two chat beats of 1.5 seconds run on the wall clock; the walks run as fast as
	// the ticks are sent.
	for deadline := time.Now().Add(20 * time.Second); !reached(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("he has not reached her after 20 seconds")
		}
		if got := prompt(shovelBuyer, made); !strings.Contains(got, untold) {
			t.Fatalf("her line changed while the messenger was on his way:\n%s", got)
		}
		send(sim.EvaluateLocomotion(made))
	}
	if deposit == 0 {
		snap := w.Published()
		if her, his := snap.Actors[shovelBuyer].Goods.Count("shovel"), snap.Actors[shovelMaker].Goods.Count("shovel"); her != 1 || his != 0 {
			t.Errorf("she has %d shovels and he %d, want 1 and 0", her, his)
		}
		got := prompt(shovelBuyer, made.Add(3*time.Minute))
		if !strings.Contains(got, "Zechariah Fox brought you the shovel you ordered from Ezekiel Crane, and you have it now.") ||
			strings.Contains(got, "## Orders you're waiting on") {
			t.Errorf("her prompt after the handover:\n%s", got)
		}
		if got := prompt(shovelMaker, made.Add(3*time.Minute)); strings.Contains(got, "## Orders to deliver") ||
			!strings.Contains(got, "nothing more is owed on it") {
			t.Errorf("his prompt after the handover:\n%s", got)
		}
		return
	}
	if got := prompt(shovelBuyer, made.Add(3*time.Minute)); !strings.Contains(got,
		"Ezekiel Crane owes you 1 shovel, made and set by for you at the Blacksmith (destination: blacksmith)") {
		t.Errorf("after the word her line does not say it is ready and where:\n%s", got)
	}

	// The night it lapsed in the village, and the next morning.
	send(sim.EvaluateOrderSweep(lapsed.Add(time.Minute)))
	if got := w.Published().Orders[shovelOrderID].State; got != sim.OrderStateReady {
		t.Fatalf("order state after the night = %s, want ready", got)
	}
	morning := time.Date(2026, 12, 14, 14, 45, 0, 0, time.UTC)
	got := prompt(shovelBuyer, morning)
	if !strings.Contains(got, "it keeps until 4 in the afternoon, and then the order lapses. Go there") || strings.Contains(got, "## Overdue") {
		t.Errorf("the next morning she is not sent for it:\n%s", got)
	}
}

// The offer to send word appears only when the maker can, and send_messenger is named in a
// prompt exactly when an order allows it (the tool gate reads the same predicate).
func TestSendMessengerIsNamedOnlyWhenItCanBeSent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*sim.Snapshot)
		want   bool
	}{
		{"finished, she is away", nil, true},
		{"not finished", func(s *sim.Snapshot) { s.Orders[shovelOrderID].GoodsReadyAt = nil }, false},
		{"he used the shovel", func(s *sim.Snapshot) { s.Actors[shovelMaker].Goods = sim.Goods{} }, false},
		{"money is due and she has had word", func(s *sim.Snapshot) { balanceDue(s); wordGiven(s) }, false},
		{"it is paid, and she has had word", wordGiven, true}, // he can still have it taken to her
		{"the messenger is out with it", func(s *sim.Snapshot) { s.Orders[shovelOrderID].ErrandOut = true }, false},
		{"the messenger is busy", func(s *sim.Snapshot) { s.OrderMessenger = "" }, false},
		{"he is away from the shop", func(s *sim.Snapshot) { s.Actors[shovelMaker].InsideStructureID = "" }, false},
		{"she is in the shop", func(s *sim.Snapshot) { s.Actors[shovelBuyer].InsideStructureID = shovelSmithy }, false},
		{"it failed half an hour ago", func(s *sim.Snapshot) {
			o := s.Orders[shovelOrderID]
			o.ErrandFailed, o.ErrandFailedAt = sim.OrderErrandNotFound, s.PublishedAt.Add(-30*time.Minute)
		}, false},
		{"it failed an hour ago", func(s *sim.Snapshot) {
			o := s.Orders[shovelOrderID]
			o.ErrandFailed, o.ErrandFailedAt = sim.OrderErrandNotFound, s.PublishedAt.Add(-time.Hour)
		}, true},
		{"another of his orders has him out", func(s *sim.Snapshot) {
			s.Orders[2] = &sim.Order{ID: 2, State: sim.OrderStateReady, SellerID: shovelMaker, BuyerID: "james", Item: "hoe", Qty: 1,
				ConsumerIDs: []sim.ActorID{"james"}, ErrandOut: true}
		}, false},
		// He gave it to the buyer himself meanwhile (LLM-1368). The messenger still walks.
		{"the order that has him out is handed over already", func(s *sim.Snapshot) {
			s.Orders[2] = &sim.Order{ID: 2, State: sim.OrderStateDelivered, SellerID: shovelMaker, BuyerID: "james", Item: "hoe", Qty: 1,
				ConsumerIDs: []sim.ActorID{"james"}, ErrandOut: true}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := promptAt(finishedShovelSnap(tc.change), shovelMaker)
			if strings.Contains(got, "call send_messenger") != tc.want {
				t.Errorf("send_messenger named = %v, want %v:\n%s", !tc.want, tc.want, got)
			}
		})
	}
	if got := promptAt(finishedShovelSnap(wordGiven, func(s *sim.Snapshot) {
		s.Actors[shovelBuyer].InsideStructureID = shovelSmithy
	}), shovelMaker); !strings.Contains(got, "Elizabeth Ellis is here in your shop") {
		t.Errorf("she has come in and his line does not say so:\n%s", got)
	}
	// At court the tool is withheld, so the line must not name it.
	atCourt := Build(finishedShovelSnap(nil), shovelMaker, nil)
	atCourt.AtCourt = true
	quietForCourt(&atCourt)
	if got := combinedPrompt(Render(atCourt, DefaultRenderConfig())); strings.Contains(got, "send_messenger") {
		t.Errorf("send_messenger is named at court:\n%s", got)
	}
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		p := Build(snap, id, warrants)
		can := false
		for _, o := range p.PendingDeliveriesFromMe {
			can = can || o.CanSendMessenger()
		}
		if named := strings.Contains(combinedPrompt(Render(p, DefaultRenderConfig())), "send_messenger"); named != can {
			t.Errorf("%s: send_messenger named = %v, can be sent = %v", sc.name, named, can)
		}
	}
}

// The instruction says what the messenger does by the rule that decides it
// (sim.OrderIsCarried): an order for somebody else is not carried, paid or not.
func TestSendMessengerInstructionFollowsTheRule(t *testing.T) {
	const carries, tells = "takes the goods to the buyer and hands them over", "brings the buyer word that it is ready, and they come for it"
	forOthers := func(s *sim.Snapshot) {
		s.Orders[shovelOrderID].ConsumerIDs = []sim.ActorID{"james"}
		s.Actors["james"] = &sim.ActorSnapshot{DisplayName: "Moses James"}
	}
	second := func(s *sim.Snapshot) {
		o := *s.Orders[shovelOrderID]
		o.ID, o.ConsumerIDs = 18216, []sim.ActorID{shovelBuyer}
		s.Orders[o.ID] = &o
		s.Actors[shovelMaker].Goods.Set("shovel", 2)
	}
	for _, tc := range []struct {
		name    string
		changes []func(*sim.Snapshot)
		want    string
	}{
		{"paid", nil, carries + "."},
		{"money due", []func(*sim.Snapshot){balanceDue}, tells},
		{"paid, for somebody else", []func(*sim.Snapshot){forOthers}, tells},
		{"one of each", []func(*sim.Snapshot){forOthers, second}, carries + " if the order is paid for, for the buyer alone and no more than he can carry, and otherwise only brings word that it is ready."},
	} {
		if got := promptAt(finishedShovelSnap(tc.changes...), shovelMaker); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q is missing:\n%s", tc.name, tc.want, got)
		}
	}
}

// A buyer who has had word is sent to fetch the goods, and the return-to-post line
// does not pull her back, in the states where she can; in every other state she keeps
// the fact and gets no place to walk to (LLM-518's walk back and forth).
func TestCollectingAnOrderAndTheDutySteerAgree(t *testing.T) {
	onTheRoad := func(s *sim.Snapshot) { s.Actors[shovelBuyer].InsideStructureID = "" }
	atSmithy := func(s *sim.Snapshot) { s.Actors[shovelBuyer].InsideStructureID = shovelSmithy }
	shut := func(s *sim.Snapshot) { *s.LocalMinuteOfDay = 1020 }
	foundShut := func(s *sim.Snapshot) {
		s.Actors[shovelBuyer].Observed.Observe(sim.ObservedStateKey{StructureID: shovelSmithy, Condition: sim.ObservedClosed}, s.PublishedAt)
	}
	makerOut := func(s *sim.Snapshot) { s.Actors[shovelMaker].InsideStructureID = "" }
	summoned := func(s *sim.Snapshot) {
		s.Actors[shovelBuyer].PendingSummon = &sim.PendingSummon{SummonerName: "Hannah Boggs", Place: "the Inn", At: s.PublishedAt}
	}
	for _, tc := range []struct {
		name         string
		changes      []func(*sim.Snapshot)
		walk, toPost bool
		says         string
	}{
		{"on the road", []func(*sim.Snapshot){wordGiven, onTheRoad}, true, false, "Go there with move_to"},
		{"on the road, no word", []func(*sim.Snapshot){onTheRoad}, false, true, "owes you 1 shovel"},
		{"on the road, the smithy shut", []func(*sim.Snapshot){wordGiven, onTheRoad, shut}, false, true, "The Blacksmith opens at 7 in the morning."},
		{"on the road, she found it shut", []func(*sim.Snapshot){wordGiven, onTheRoad, foundShut}, false, true, "found it shut up"},
		{"on the road, summoned", []func(*sim.Snapshot){wordGiven, onTheRoad, summoned}, false, false, "made and set by for you"},
		{"at the smithy with him in", []func(*sim.Snapshot){wordGiven, atSmithy}, false, false, "ask Ezekiel Crane for it"},
		{"at the smithy, he is out", []func(*sim.Snapshot){wordGiven, atSmithy, makerOut}, false, false, "Ezekiel Crane is not in"},
		{"at the smithy after hours", []func(*sim.Snapshot){wordGiven, atSmithy, makerOut, shut}, false, true, "Ezekiel Crane is not in"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := promptAt(finishedShovelSnap(append(tc.changes, owesTwoShovels)...), shovelBuyer)
			if strings.Contains(got, "(destination: blacksmith)") != tc.walk {
				t.Errorf("given the smithy to walk to = %v, want %v:\n%s", !tc.walk, tc.walk, got)
			}
			if strings.Contains(got, "make your way to the Ellis Farm") != tc.toPost {
				t.Errorf("sent back to her farm = %v, want %v:\n%s", !tc.toPost, tc.toPost, got)
			}
			if !strings.Contains(got, tc.says) {
				t.Errorf("%q is missing:\n%s", tc.says, got)
			}
		})
	}
}

// Past the deadline she agreed, with no word yet and the order still open: her line
// drops the deadline, and gives away neither the new one nor that the shovel is made.
func TestUntoldBuyerPastTheAgreedDeadline(t *testing.T) {
	got := promptAt(finishedShovelSnap(func(s *sim.Snapshot) {
		s.PublishedAt = s.Orders[shovelOrderID].AgreedExpiresAt.Add(time.Minute)
	}), shovelBuyer)
	if !strings.Contains(got, "Ezekiel Crane owes you 1 shovel\n") || strings.Contains(got, "set by") {
		t.Errorf("her line is not the bare one:\n%s", got)
	}
}

func TestKeptUntilProse(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 13, 22, 0, 0, 0, loc) // a Sunday; already the 14th in UTC
	for _, tc := range []struct {
		deadline time.Time
		want     string
	}{
		{time.Date(2026, 12, 13, 23, 30, 0, 0, loc), "11:30 at night"},
		{time.Date(2026, 12, 14, 16, 0, 0, 0, loc), "4 in the afternoon tomorrow"},
		{time.Date(2026, 12, 16, 16, 0, 0, 0, loc), "4 in the afternoon on Wednesday"},
		{time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), ""},
		{time.Time{}, ""},
	} {
		if got := keptUntilProse(tc.deadline, now, loc); got != tc.want {
			t.Errorf("keptUntilProse(%v) = %q, want %q", tc.deadline, got, tc.want)
		}
	}
}
