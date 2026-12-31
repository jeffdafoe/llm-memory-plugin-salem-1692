package handlers

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// purchase_facts_test.go — LLM-1462: recall and memorize tell a villager who he bought
// a good of when the query or the note names it.

// saltVillage is recallVillage with a sack of salt that Silence bought of Prudence Ward
// two days before, and two loaves that she has no record of.
func saltVillage() *sim.Snapshot {
	snap := recallVillage()
	snap.ItemKinds["salt"] = &sim.ItemKindDef{Name: "salt", DisplayLabel: "Salt", DisplayLabelSingular: "sack of salt", DisplayLabelPlural: "sacks of salt"}
	snap.Structures["salt-road"] = &sim.Structure{ID: "salt-road", DisplayName: "Salt Road House"}
	s := snap.Actors[silenceID]
	s.Goods = sim.GoodsOf(map[sim.ItemKind]int{"salt": 1, "bread": 2})
	s.Goods = s.Goods.WithBought(map[sim.ItemKind]sim.Purchase{"salt": {Seller: "Prudence Ward", At: recallNow.Add(-48 * time.Hour)}})
	return snap
}

func TestRecallKnows_WhoAGoodWasBoughtOf(t *testing.T) {
	const fact = "The sack of salt you carry: you bought it of Prudence Ward on Wednesday."
	for _, q := range []string{"Where did the sack of salt I carry come from?", "SALT", "whose sacks of salt are these"} {
		out := recallOut(t, saltVillage(), silenceID, q, staleHits)
		if !strings.HasPrefix(out, "You know:\n"+fact+"\n\nYou remember:\n") {
			t.Errorf("query %q: got\n%s", q, out)
		}
	}

	// A good with no purchase behind it, a longer word and a place's name change nothing.
	want := formatRecallHits("", staleHits, time.Now())
	for _, q := range []string{"where did this bread come from", "the saltbox", "the Salt Road House"} {
		if out := recallOut(t, saltVillage(), silenceID, q, staleHits); out != want {
			t.Errorf("query %q: got\n%s\nwant\n%s", q, out, want)
		}
	}
}

func TestRecallKnows_SeveralUnitsBought(t *testing.T) {
	snap := saltVillage()
	salt := snap.Actors[silenceID].Goods.Row("salt")
	salt.Qty = 2
	snap.Actors[silenceID].Goods.Restore("salt", salt)
	want := "You know:\nThe 2 sacks of salt you carry: you bought them of Prudence Ward on Wednesday."
	if out := recallOut(t, snap, silenceID, "salt", nil); out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}

func memorizeIn(snap *sim.Snapshot, topic, body string) HandlerInput {
	in := baseMemorizeInput(MemorizeArgs{Topic: topic, Body: body})
	in.RecallFacts = perception.BuildRecallFacts(snap, silenceID)
	return in
}

func TestMemorize_RemindsHimWhoHeBoughtItOf(t *testing.T) {
	two := saltVillage()
	two.Actors[silenceID].Goods.Set("bread", 2)
	two.Actors[silenceID].Goods = two.Actors[silenceID].Goods.WithBought(map[sim.ItemKind]sim.Purchase{"bread": {Seller: "Hannah Boggs", At: recallNow}})
	const salt = "the sack of salt you carry, you bought of Prudence Ward on Wednesday"

	for name, c := range map[string]struct {
		snap        *sim.Snapshot
		topic, body string
		reminder    string
	}{
		"in the body":              {saltVillage(), "Amos Tilden", "A sack of his salt is left in my keeping, not mine.", "\n\nYou know: " + salt + "."},
		"in the topic":             {saltVillage(), "Amos Tilden's salt", "It is not mine.", "\n\nYou know: " + salt + "."},
		"two goods":                {two, "Goods", "The bread and the salt came from the well.", "\n\nYou know: the 2 loaves of bread you carry, you bought of Hannah Boggs today; " + salt + "."},
		"no good named":            {saltVillage(), "Amos Tilden", "He is a peddler.", ""},
		"a good he did not buy":    {saltVillage(), "Supper", "I have bread for tomorrow.", ""},
		"the good in a place name": {saltVillage(), "Lodging", "There is a bed at the Salt Road House.", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := &fakeWriter{}
			out, err := runMemorize(t, w, memorizeIn(c.snap, c.topic, c.body))
			if err != nil {
				t.Fatal(err)
			}
			if want := "You fix it in your memory: \"" + c.topic + "\". You'll be able to recall it later." + c.reminder; out != want {
				t.Errorf("got\n%s\nwant\n%s", out, want)
			}
			// The note is his own words, reminder or not.
			if want := "## " + c.topic + "\n\n" + c.body; len(w.saves) != 1 || w.saves[0].content != want {
				t.Errorf("saved %+v, want one note %q", w.saves, want)
			}
		})
	}
}

func TestMemorize_FailedSaveHasNoReminder(t *testing.T) {
	w := &fakeWriter{saveErr: errors.New("boom")}
	out, err := runMemorize(t, w, memorizeIn(saltVillage(), "Salt", "This salt is his."))
	if err != nil || out != memorizeFailedText {
		t.Errorf("got %q, %v; want the failure text alone", out, err)
	}
}

// The pack can change inside one turn. A tool call reads the pack as it is then, not as
// the turn began: once the salt has gone, a note about it gets no reminder.
func TestDispatch_ReadsThePurchasesAsTheyAreNow(t *testing.T) {
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"salt": {Name: "salt", DisplayLabel: "Salt", DisplayLabelSingular: "sack of salt", DisplayLabelPlural: "sacks of salt"},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{silenceID: {
		ID: silenceID, DisplayName: "Silence Ward", Kind: sim.KindNPCShared,
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"salt": 1}).WithBought(map[sim.ItemKind]sim.Purchase{"salt": {Seller: "Prudence Ward"}}),
	}})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	r := NewRegistry()
	if err := RegisterMemorize(r, &fakeWriter{}); err != nil {
		t.Fatal(err)
	}
	entry, ok := r.Lookup("memorize")
	if !ok {
		t.Fatal("memorize is not registered")
	}
	vc := &ValidatedCall{Name: "memorize", Entry: entry, DecodedArgs: MemorizeArgs{Topic: "Salt", Body: "The salt is mine."}}
	atTurnStart := perception.BuildRecallFacts(w.Published(), silenceID)
	memorize := func() string {
		out, _ := (&Harness{registry: r}).dispatch(ctx, w, tickJob{actorID: silenceID}, vc, "salem-vendor", "silence-ward/", true, "2026-12-18",
			perception.PerceivedPlaces{}, sim.RememberedPlaces{}, atTurnStart, false, "")
		return out
	}

	const saved = "You fix it in your memory: \"Salt\". You'll be able to recall it later."
	if out, want := memorize(), saved+"\n\nYou know: the sack of salt you carry, you bought of Prudence Ward."; out != want {
		t.Fatalf("with the salt: got %q, want %q", out, want)
	}
	if _, err := w.Send(sim.AdjustActorHoldings(silenceID, 0, []sim.ActorInventoryRow{{ItemKind: "salt", Quantity: -1}})); err != nil {
		t.Fatal(err)
	}
	if out := memorize(); out != saved {
		t.Errorf("without the salt: got %q, want %q", out, saved)
	}
}
