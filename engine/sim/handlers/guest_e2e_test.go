package handlers

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// guest_e2e_test.go — LLM-1544: whole turns of the real harness and the real tools, in a
// room with both John Ellises. Each offer must reach the man who was named, from both
// sides, and each must read the names that he knows, in his prompt and in every answer.

const (
	guestSalemID = "11111111-1111-4111-8111-111111111111"
	guestTrip    = "99999999-0000-4000-8000-000000000001"
)

// bothJohns is the Inn of Beverly: John Ellis and Hannah Boggs, who live here, and from
// Salem John Ellis and Josiah Thorne. All four are in one conversation.
func bothJohns(t *testing.T) (w *sim.World, johnOfSalem, josiahOfSalem sim.ActorID) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"bread": {Name: "bread", DisplayLabel: "Bread", DisplayLabelSingular: "loaf of bread", DisplayLabelPlural: "loaves of bread", Category: sim.ItemCategoryFood},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{"inn": {ID: "inn", DisplayName: "The Inn"}})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"bldg-asset": {ID: "bldg-asset", Category: "structure"}})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{"inn": {ID: "inn", AssetID: "bldg-asset", Pos: sim.WorldPos{X: 160, Y: 160}}})
	resident := func(id sim.ActorID, name string) *sim.Actor {
		return &sim.Actor{ID: id, DisplayName: name, Kind: sim.KindNPCShared, LLMAgent: "test-" + string(id), State: sim.StateIdle, Coins: 50, InsideStructureID: "inn",
			Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 4}), Acquaintances: map[string]sim.Acquaintance{"John Ellis": {}, "John Ellis of Salem": {}, "Josiah Thorne of Salem": {}, "Hannah Boggs": {}},
			RecentActions: sim.NewRingBuffer[sim.Action](4)}
	}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{"john": resident("john", "John Ellis"), "hannah": resident("hannah", "Hannah Boggs")})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	sim.RegisterAcquaintanceSubscriber(w)
	w.Settings.VillageName, w.Settings.VillageID = "Beverly", "22222222-2222-4222-8222-222222222222"
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	go w.Run(ctx)

	now := time.Now().UTC()
	ids, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		var ids []sim.ActorID
		for i, name := range []string{"John Ellis", "Josiah Thorne"} {
			id, err := sim.GuestArrives(sim.GuestArrival{
				Mark: sim.GuestMark{VillageID: guestSalemID, VillageName: "Salem", Trip: guestTrip,
					HomeActorID: sim.ActorID([]string{"aaaaaaaa-0000-4000-8000-000000000001", "aaaaaaaa-0000-4000-8000-000000000002"}[i])},
				Name: name, Coins: 50, Pack: sim.PackOf(sim.Lot{Kind: "bread", Qty: 4}),
			}, now).Fn(w)
			if err != nil {
				return nil, err
			}
			a := w.Actors[id.(sim.ActorID)]
			a.Pos = w.Actors["john"].Pos
			a.InsideStructureID = "inn"
			ids = append(ids, a.ID)
		}
		scene, err := sim.CreateScene("test", sim.NewStructureBound("inn"), now).Fn(w)
		if err != nil {
			return nil, err
		}
		for _, id := range append([]sim.ActorID{"john", "hannah"}, ids...) {
			if _, err := sim.JoinHuddle(id, "inn", scene.(sim.SceneID), now).Fn(w); err != nil {
				return nil, err
			}
		}
		return ids, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	guests := ids.([]sim.ActorID)
	return w, guests[0], guests[1]
}

// offeredTo is who has the one offer that was made, or "": the seller, or the one who may
// take a gift, who stands in the same column.
func offeredTo(t *testing.T, w *sim.World) sim.ActorID {
	t.Helper()
	id, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		var to []sim.ActorID
		for _, e := range w.PayLedger {
			to = append(to, e.SellerID)
		}
		if len(to) > 1 {
			t.Errorf("%d offers were made, to %v", len(to), to)
		}
		if len(to) == 0 {
			return sim.ActorID(""), nil
		}
		return to[0], nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return id.(sim.ActorID)
}

// holdings is all that everybody has.
func holdings(t *testing.T, w *sim.World) string {
	t.Helper()
	all, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		have := map[sim.ActorID]string{}
		for id, a := range w.Actors {
			have[id] = fmt.Sprint(a.Coins, a.Goods.Counts())
		}
		return fmt.Sprint(have), nil // Go prints a map in the order of its keys
	}})
	if err != nil {
		t.Fatal(err)
	}
	return all.(string)
}

// TestGuest_OffersReachTheRightJohn is "pay reaches the right man from both sides", with a
// purchase and a gift.
func TestGuest_OffersReachTheRightJohn(t *testing.T) {
	const ours, theirs, none = "john", "john of salem", ""
	for _, tool := range []struct{ name, args string }{
		{"pay_with_item", `{"seller": "NAME", "item": "bread", "qty": 1, "amount": 3, "consume_now": false, "say": "Good day."}`},
		{"give", `{"with": "NAME", "give": [{"item": "bread", "qty": 1}]}`},
	} {
		for _, c := range []struct {
			hannah bool // Hannah, who lives here, or Josiah of Salem
			says   string
			want   string
			reads  string // in the answer or in the prompt
		}{
			{true, "John Ellis", ours, ""},
			{true, "John Ellis of Salem", theirs, ""},
			{true, "John Ellis of Ipswich", none, "John Ellis and John Ellis of Salem are here"},
			{false, "John Ellis", theirs, ""},
			{false, "John Ellis of Beverly", ours, ""},
			{false, "Hannah Boggs", none, "Hannah Boggs is not here. Hannah Boggs of Beverly is here"},
			{false, "Peter Quill", none, `no one named "Peter Quill" in this conversation`},
		} {
			w, johnOfSalem, josiahOfSalem := bothJohns(t)
			me := josiahOfSalem
			if c.hannah {
				me = "hannah"
			}
			before := holdings(t, w)
			want := map[string]sim.ActorID{ours: "john", theirs: johnOfSalem, none: ""}[c.want]
			client, _ := runGiftTurn(t, w, me, func(c *llm.FakeClient) llm.Client { return c }, nil,
				newToolCall("c1", 0, tool.name, strings.ReplaceAll(tool.args, "NAME", c.says)))
			answer := giftCallResult(client, "c1")
			if got := offeredTo(t, w); got != want {
				t.Errorf("%s to %q by %s went to %q, want %q (%s)", tool.name, c.says, me, got, want, answer)
			}
			if !strings.Contains(answer, c.reads) {
				t.Errorf("%s to %q by %s: the answer is %q, want %q in it", tool.name, c.says, me, answer, c.reads)
			}
			req := client.Requests()[0]
			prompt := req.StableContext + "\n" + req.Messages[0].Content + "\n" + req.EphemeralContext
			sees := []string{", John Ellis.", "John Ellis of Salem", "Josiah Thorne of Salem"}
			never := "of Beverly"
			if !c.hannah {
				sees, never = []string{"John Ellis of Beverly", "Hannah Boggs of Beverly", "You are Josiah Thorne, from Salem"}, "of Salem"
			}
			for _, s := range sees {
				if !strings.Contains(prompt, s) {
					t.Errorf("the prompt of %s has no %q:\n%s", me, s, prompt)
				}
			}
			if strings.Contains(prompt, never) || strings.Contains(answer, never) && !strings.Contains(c.says, never) {
				t.Errorf("%s reads %q:\n%s\n%s", me, never, prompt, answer)
			}
			if after := holdings(t, w); c.want == none && after != before {
				t.Errorf("%s to %q by %s was refused, and moved something:\n%s\n%s", tool.name, c.says, me, before, after)
			}
		}
	}
}

// TestGuest_SecondPromptHasHisNames: a call that changes his pack has the prompt drawn
// again within the turn, from an entry of his that the world has just made.
func TestGuest_SecondPromptHasHisNames(t *testing.T) {
	w, _, josiah := bothJohns(t)
	eat := func(in HandlerInput) (sim.Command, error) {
		return sim.Command{Fn: func(w *sim.World) (any, error) { w.Actors[in.ActorID].Goods.Set("bread", 1); return nil, nil }}, nil
	}
	client, _ := runGiftTurn(t, w, josiah, func(c *llm.FakeClient) llm.Client { return c }, eat, newToolCall("c1", 0, "eat", `{}`))
	reqs := client.Requests()
	if len(reqs) < 2 || reqs[0].EphemeralContext == reqs[1].EphemeralContext {
		t.Fatalf("%d requests, and the prompt was not drawn again: this shows nothing", len(reqs))
	}
	for i, r := range reqs[:2] {
		if !strings.Contains(r.EphemeralContext, "John Ellis of Beverly") || strings.Contains(r.EphemeralContext, "of Salem") {
			t.Errorf("prompt %d:\n%s", i+1, r.EphemeralContext)
		}
	}
}

// TestGuest_HasNoMemoryHere: no tool that reads or writes a memory, whatever kind he is.
func TestGuest_HasNoMemoryHere(t *testing.T) {
	guest := &sim.GuestMark{VillageID: guestSalemID, VillageName: "Salem"}
	for _, kind := range []sim.ActorKind{sim.KindNPCShared, sim.KindNPCStateful, sim.KindPC} {
		snap := &sim.Snapshot{Actors: map[sim.ActorID]*sim.ActorSnapshot{"j": {Kind: kind, DisplayName: "Josiah Thorne of Salem", Guest: guest}}}
		if actorHasMemory("j", snap) {
			t.Errorf("a guest of kind %v has a memory here", kind)
		}
		if snap.Actors["j"].Guest = nil; kind != sim.KindPC && !actorHasMemory("j", snap) {
			t.Error("a resident has none either, so this shows nothing")
		}
	}
}

// TestGuest_RecallKeepsNamesakesApart: what somebody knows of our John Ellis does not
// answer a question about the guest, nor the other way round.
func TestGuest_RecallKeepsNamesakesApart(t *testing.T) {
	know := map[string]sim.Acquaintance{"John Ellis": {}, "John Ellis of Salem": {}}
	person := func(name, role string, g *sim.GuestMark) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: name, Role: role, Acquaintances: know, Guest: g}
	}
	salem := &sim.GuestMark{VillageID: guestSalemID, VillageName: "Salem"}
	snap := &sim.Snapshot{VillageName: "Beverly", Actors: map[sim.ActorID]*sim.ActorSnapshot{
		"john": person("John Ellis", "innkeeper", nil), "hannah": person("Hannah Boggs", "miller", nil),
		"john-salem": person("John Ellis of Salem", "tavernkeeper", salem), "josiah-salem": person("Josiah Thorne of Salem", "storekeeper", salem),
	}}
	const ours, theirs = "John Ellis is an innkeeper.", "John Ellis of Salem is a tavernkeeper."
	// With only one John whom she knows, "John" alone would be he.
	one := *snap
	one.Actors = map[sim.ActorID]*sim.ActorSnapshot{"john": snap.Actors["john"], "hannah": snap.Actors["hannah"], "josiah-salem": snap.Actors["josiah-salem"]}
	if got := matchRecallFacts(perception.BuildRecallFacts(&one, "hannah"), "What do I know of John Ellis of Ipswich?"); got != nil {
		t.Errorf("a John whom nobody knows calls up %q", got)
	}
	delete(one.Actors, "josiah-salem") // no guest: as it always was
	if got := matchRecallFacts(perception.BuildRecallFacts(&one, "hannah"), "What do I know of John Ellis of Ipswich?"); !slices.Equal(got, []string{ours}) {
		t.Errorf("without a guest recall answers %q", got)
	}
	for _, c := range []struct {
		me   sim.ActorID
		asks string
		want []string
	}{
		{"hannah", "What do I know of John Ellis?", []string{ours}},
		{"hannah", "What do I know of John Ellis of Salem?", []string{theirs}},
		{"hannah", "john ellis of salem, and John Ellis", []string{ours, theirs}},
		{"hannah", "What do I know of John Ellis of Ipswich?", nil},
		{"hannah", "What do I know of John Ellis of Beverly?", []string{ours}},
		{"hannah", "What do I know of John Ellis of the Inn?", []string{ours}},
		{"josiah-salem", "What do I know of John Ellis of Ipswich?", nil},
		{"josiah-salem", "What do I know of John Ellis?", []string{theirs}},
		{"josiah-salem", "What do I know of John Ellis of Beverly?", []string{ours}},
	} {
		facts := perception.BuildRecallFacts(snap, c.me)
		if got := matchRecallFacts(facts, facts.Names.SaidText(c.asks)); !slices.Equal(got, c.want) {
			t.Errorf("%s asks %q: %q, want %q", c.me, c.asks, got, c.want)
		}
	}
}

// TestGuest_WalksOnlyToAnIDThatHeWasShown: LLM-1547, whole turns. The General Store has the
// same id in every village, so an id counts only when it is in what he has read this turn.
func TestGuest_WalksOnlyToAnIDThatHeWasShown(t *testing.T) {
	const store = "019d79ef-d9df-7f74-b155-4b413d04c1bd"
	for name, c := range map[string]struct {
		who    string // "josiah" or "hannah"
		calls  []string
		walks  bool
		answer string // in the answer to the last call
	}{
		"an id from home":                        {"josiah", []string{store}, false, "you know no place"},
		"asked again, the refusal is no showing": {"josiah", []string{"the " + store, store}, false, "you know no place"},
		"the name of the place here":             {"josiah", []string{"General Store"}, true, ""},
		"somebody who lives here":                {"hannah", []string{store}, true, ""},
		"an id that his prompt has":              {"josiah with a room to let", []string{store}, true, ""},
	} {
		w, _, josiah := bothJohns(t)
		me := sim.ActorID("hannah")
		if c.who != "hannah" {
			me = josiah
		}
		if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
			w.Structures[store] = &sim.Structure{ID: store, DisplayName: "General Store"}
			w.VillageObjects[store] = &sim.VillageObject{ID: store, AssetID: "bldg-asset", Pos: sim.WorldPos{X: 640, Y: 160}, Tags: []string{sim.TagBusiness}}
			if c.who == "josiah with a room to let" { // then "## How you can rest" names it with its id
				w.VillageObjects[store].Tags = append(w.VillageObjects[store].Tags, "lodging")
				w.Actors["hannah"].WorkStructureID, w.Actors["hannah"].BusinessownerState = store, &sim.BusinessownerState{}
				w.Structures[store].Rooms = []*sim.Room{{ID: 2, StructureID: store, Kind: sim.RoomKindPrivate, Name: "bedroom_1"}}
			}
			return nil, nil
		}}); err != nil {
			t.Fatal(err)
		}
		var calls []llm.RawToolCall
		for i, to := range c.calls {
			calls = append(calls, newToolCall(fmt.Sprintf("c%d", i+1), 0, "move_to", fmt.Sprintf(`{"destination": %q}`, to)))
		}
		client, _ := runGiftTurn(t, w, me, func(c *llm.FakeClient) llm.Client { return c }, nil, calls...)
		walking, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { return w.Actors[me].MoveIntent != nil, nil }})
		if err != nil {
			t.Fatal(err)
		}
		if walking.(bool) != c.walks {
			t.Errorf("%s: he walks: %v", name, walking)
		}
		if c.answer != "" {
			if got := giftCallResult(client, fmt.Sprintf("c%d", len(calls))); !strings.Contains(got, c.answer) {
				t.Errorf("%s: the answer is %q", name, got)
			}
		}
	}
}
