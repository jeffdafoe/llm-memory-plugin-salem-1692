package court

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// floor_test.go — LLM-1329, the open floor, against a running world, a scripted Magistrate
// and villagers who bring what the test gives them. The rows are those of the walk table
// on the ticket.

const (
	opensWords = "The floor is open. Who would speak to me?"
	nextWords  = "Who is next?"
	candles    = "Constable Marsh took two candles from me on Monday and never paid."
	matter     = "Josiah Thorne says that he sold Gideon Marsh two candles on Monday and had no coin for them."
	matterRead = `Josiah Thorne brings this complaint, concerning Constable Gideon Marsh: "` + matter + `"`
	setDown    = "The matter that Josiah Thorne brings, concerning Constable Gideon Marsh, is set down for the next court, tomorrow at noon."
	payWords   = "Constable Marsh shall pay Josiah Thorne six coins for the candles."
)

func hearsFloor(words string) answer {
	return tools(call("t1", "hear_floor", map[string]string{"words": words}))
}

func opensCase(when string, change ...func(args map[string]any)) answer {
	args := map[string]any{"brought_by": "Josiah Thorne", "parties": []string{"Josiah Thorne", "Gideon Marsh"}, "complaint": matter, "when": when}
	for _, c := range change {
		c(args)
	}
	return tools(call("t1", "open_case", args))
}

// pays is the ruling on the matter of the candles.
func pays() answer {
	return tools(call("r1", "rule", map[string]any{"result": "pay", "payer": "Gideon Marsh", "payee": "Josiah Thorne", "amount": 6, "words": payWords}))
}

// floorDay is oneMatter with the open floor on, and Josiah has the candles to bring.
func floorDay(t *testing.T, prepare func(d *courtDayTest), script ...answer) (*courtDayTest, *sim.CourtCase) {
	t.Helper()
	return oneMatter(t, func(d *courtDayTest) {
		d.change(func(w *sim.World) { w.Settings.CourtFloor = true })
		d.answers["Josiah Thorne"] = []string{candles}
		if prepare != nil {
			prepare(d)
		}
	}, script...)
}

// fromFloor is the cases that were opened on the floor, oldest first.
func (d *courtDayTest) fromFloor() []*sim.CourtCase {
	d.t.Helper()
	var out []*sim.CourtCase
	for _, c := range d.send(sim.CourtCaseList()).([]*sim.CourtCase) {
		if c.FromFloor {
			out = append(out, c)
		}
	}
	slices.Reverse(out)
	return out
}

func (d *courtDayTest) coins(id sim.ActorID) int {
	n := 0
	d.change(func(w *sim.World) { n = w.Actors[id].Coins })
	return n
}

// wantOneSession: every call in the room is in the session that he began in private, with
// the same tools each time, or the provider reads all of it again at full price.
func (d *courtDayTest) wantOneSession() {
	d.t.Helper()
	for _, r := range d.requests[1:] {
		if r.SceneID != d.requests[0].SceneID || r.StableContext != d.requests[0].StableContext || !reflect.DeepEqual(r.Tools, d.requests[0].Tools) {
			d.t.Fatal("a call in the room has another session, or other tools")
		}
	}
}

// A court that an operator calls, with the live court switched off: one in which nobody
// brings anything, one with a matter that he hears at once, and one with a matter that he
// keeps for the next court.
func TestForcedCourtWithTheFloor(t *testing.T) {
	forced := func(t *testing.T, answers []string, script ...answer) (*courtDayTest, *sim.CourtCase) {
		d := newCourtDay(t, append([]answer{summon()}, script...)...)
		d.change(func(w *sim.World) { w.Settings.CourtLive, w.Settings.CourtFloor = false, true })
		d.set(clock(15, 0))
		id := d.file(clock(14, 0), "The ledger was stolen.", "Josiah Thorne")
		d.answers["Josiah Thorne"] = answers
		if _, err := d.r.SitLive(10 * time.Minute); err != nil {
			t.Fatal(err)
		}
		d.idle()
		d.wantPace()
		d.wantOneSession()
		if c := d.courtCase(id); c.Status != sim.CourtCaseStatusRuled || c.Words != rulingWords {
			t.Errorf("the case of the day: %+v", c)
		}
		return d, d.courtCase(id)
	}
	t.Run("everybody passes", func(t *testing.T) {
		d, _ := forced(t, nil, onlyRules(), hearsFloor(opensWords), closes(lastWords))
		d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, lastWords)
		d.wantTold("Then open the floor with hear_floor, or close the court with close_court.",
			"Nobody has brought you anything.\nHad the word and kept silent: Constable Gideon Marsh, Josiah Thorne.\nEverybody in the room has had the floor.",
			"The floor is open until")
		if len(d.fromFloor()) != 0 || len(d.requests) != 4 {
			t.Errorf("%d cases, %d calls", len(d.fromFloor()), len(d.requests))
		}
	})
	t.Run("a matter that he hears at once", func(t *testing.T) {
		d, _ := forced(t, []string{candles}, onlyRules(), hearsFloor(opensWords), says("That is soon settled."), opensCase("now"),
			callsOn("Gideon Marsh", "What do you say to this?"), looks(), pays(), hearsFloor(nextWords), closes(lastWords))
		d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, "That is soon settled.", matterRead, "What do you say to this?", payWords, lastWords)
		c := d.fromFloor()[0]
		if c.Status != sim.CourtCaseStatusRuled || !c.InPerson || c.FiledByName != "Josiah Thorne" || c.Words != payWords || c.AmountPaid != 6 {
			t.Errorf("the case: %+v", c)
		}
		if d.coins("gideon") != 14 || d.coins("josiah") != 26 {
			t.Errorf("%d and %d coins", d.coins("gideon"), d.coins("josiah"))
		}
		d.wantTold(`Josiah Thorne: "`+candles+`"`, "Everybody in the room has had the floor.",
			"[ok] The matter is before the court", "It is between Josiah Thorne, Constable Gideon Marsh.", "The court sits until",
			"Then go on with the floor (hear_floor), or close the court", "[refused] Everybody in the room has had the floor, so nothing was said.")
		if d.told() != "" {
			t.Errorf("woken with a ruling they have heard: %q", d.told())
		}
		if got := sinkKinds(d.sink); got["ruled:josiah"] != 2 || got["ruled:gideon"] != 2 || got["brought_case:josiah"] != 1 || got["paid:gideon"] != 1 {
			t.Errorf("memory rows: %v", got)
		}
	})
	t.Run("a matter for the next court", func(t *testing.T) {
		d, _ := forced(t, []string{candles}, onlyRules(), hearsFloor(opensWords), opensCase("next_court"), closes(lastWords))
		d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, setDown, lastWords)
		d.wantTold("[ok] The case is open and waits for the next court, tomorrow at noon.", "The room has heard it from you.")
		if c := d.fromFloor()[0]; c.Status != sim.CourtCaseStatusPending || d.coins("gideon") != 20 {
			t.Errorf("%+v, %d coins", c, d.coins("gideon"))
		}
	})
}

// The case for the next court: he comes again the next day, also after a restart, and knows
// where it is from.
func TestFloorCaseIsHeardTheNextDay(t *testing.T) {
	seen := clock(12, 30)
	d := newCourtDayWith(t, &sim.Actor{ID: "wendy", DisplayName: "Wendy", Kind: sim.KindPC, State: sim.StateIdle, LastPCSeenAt: &seen},
		summon(), onlyRules(), hearsFloor(opensWords),
		opensCase("next_court", func(a map[string]any) {
			a["brought_by"], a["parties"], a["complaint"] = "Wendy", []string{"Josiah Thorne"}, "Wendy says that a shovel broke on the first day."
		}), closes(lastWords))
	d.change(func(w *sim.World) { w.Settings.CourtFloor = true })
	d.answers["Wendy"] = []string{"He sold me a bad shovel."}
	d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	d.tick()
	d.wantTold(`Wendy (a newcomer): "He sold me a bad shovel."`)
	made := d.fromFloor()[0]
	if made.Status != sim.CourtCaseStatusPending || made.FiledByID != "wendy" {
		t.Fatalf("%+v", made)
	}

	d.restart()
	d.pass(2 * time.Hour)
	d.tick()
	if d.courtCase(made.ID).Status != sim.CourtCaseStatusPending || len(d.requests) != 5 {
		t.Error("heard on the same day, without an audience")
	}
	// Wendy has gone by then.
	d.set(clock(11, 30).AddDate(0, 0, 1))
	before := len(d.requests)
	d.script = []answer{summon("Josiah Thorne", "Wendy"), rules()}
	d.tick()
	if c := d.courtCase(made.ID); c.Status != sim.CourtCaseStatusRuled || !c.InPerson {
		t.Errorf("the next day: %+v", c)
	}
	reading := d.requests[before]
	for _, want := range []string{"Brought by Wendy on", "You opened this matter yourself, on the open floor of your last court. The words are yours, as you understood Wendy there."} {
		if !strings.Contains(reading.StableContext, want) {
			t.Errorf("he reads, without %q:\n%s", want, reading.StableContext[:600])
		}
	}
	if text := lastText(d.requests[before+1]); !strings.Contains(text, "In the room: Constable Gideon Marsh, Josiah Thorne.") {
		t.Errorf("in the room: %s", text)
	}
	if !slices.Contains(d.said, `The court is open. Wendy brings this complaint, concerning Josiah Thorne: "Wendy says that a shovel broke on the first day."`) {
		t.Errorf("he said %q", d.said)
	}
}

// When there is no floor.
func TestNoFloor(t *testing.T) {
	has := func(r llm.Request, tool string) bool {
		return slices.ContainsFunc(r.Tools, func(s llm.ToolSpec) bool { return s.Name == tool })
	}
	t.Run("the setting is off", func(t *testing.T) {
		d, _ := oneMatter(t, nil, onlyRules(), hearsFloor(opensWords), closes(lastWords))
		d.wantSaid("The court is open. "+complaint, rulingWords, lastWords)
		d.wantTold(`There is no tool named "hear_floor"`)
		if has(d.requests[1], "hear_floor") || has(d.requests[1], "open_case") || strings.Contains(strings.ToLower(d.requests[0].StableContext+d.toldHim()), "the floor") {
			t.Error("he is told of a floor")
		}
	})
	t.Run("it is switched off in the middle: this court goes on as it began", func(t *testing.T) {
		d, _ := floorDay(t, nil, func(d *courtDayTest, r llm.Request) (llm.Response, error) {
			d.change(func(w *sim.World) { w.Settings.CourtFloor = false })
			return onlyRules()(d, r)
		}, hearsFloor(opensWords), closes(lastWords))
		d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, lastWords)
	})
	t.Run("he does not open it", func(t *testing.T) {
		d, _ := floorDay(t, nil, onlyRules(), closes(lastWords))
		d.wantSaid("The court is open. "+complaint, rulingWords, lastWords)
		for _, want := range []string{"### The open floor", "up to 2 cases in one court", "lasts 15 minutes at the most", "- the open floor, for anyone else who would bring you something;"} {
			if !strings.Contains(d.requests[0].StableContext, want) {
				t.Errorf("he does not read %q", want)
			}
		}
	})
	t.Run("he does not close either", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) { d.always = takes(40*time.Second, looks()) }, onlyRules())
		d.wantSaid("The court is open. "+complaint, rulingWords, closedAloud)
		if d.seen["no room"] != "12:05" {
			t.Errorf("he left at %s", d.seen["no room"])
		}
	})
	t.Run("before the ruling", func(t *testing.T) {
		d, _ := floorDay(t, nil, hearsFloor(opensWords), opensCase("now"), rules())
		d.wantSaid("The court is open. "+complaint, rulingWords, lastWords)
		if n := strings.Count(d.toldHim(), "[refused] A matter is before the court. Give your ruling on it first."); n != 2 {
			t.Errorf("refused %d times", n)
		}
	})
	t.Run("the last matter has no ruling", func(t *testing.T) {
		d, c := floorDay(t, nil, says("The court is open."), fails, fails, hearsFloor(opensWords))
		d.wantSaid("The court is open.", complaint, noRulingAloud)
		if c.Status != sim.CourtCaseStatusPending {
			t.Error("ruled by nobody")
		}
	})
	t.Run("too late", func(t *testing.T) {
		d, _ := floorDay(t, nil, takes(43*time.Minute+30*time.Second, onlyRules()), hearsFloor(opensWords), closes(lastWords))
		d.wantTold("[refused] The court's time is nearly up, and it is too late to open the floor. Close the court.")
		if slices.Contains(d.said, opensWords) {
			t.Error("opened all the same")
		}
	})
}

// With two matters the floor comes after the last ruling.
func TestFloorAfterTheLastMatter(t *testing.T) {
	d := newCourtDay(t, summon(), summon(),
		onlyRules(), hearsFloor("Too early."), opensCase("next_court"), closes(lastWords),
		onlyRules(), hearsFloor(opensWords), closes("The court is over."))
	d.change(func(w *sim.World) { w.Settings.CourtFloor = true })
	first := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	second := d.file(clock(10, 0), "The shovel was never made.", "Lewis Walker")
	d.tick()
	if d.courtCase(first).Status != sim.CourtCaseStatusRuled || d.courtCase(second).Status != sim.CourtCaseStatusRuled || len(d.fromFloor()) != 0 {
		t.Error("not both are ruled on, or a case was opened too early")
	}
	d.wantSaid("The court is open. "+complaint, rulingWords, lastWords,
		`The court turns to the next matter. Constable Gideon Marsh brings this complaint, concerning Lewis Walker: "The shovel was never made."`, rulingWords, opensWords, "The court is over.")
	if n := strings.Count(d.toldHim(), "[refused] Another matter waits for this court."); n != 2 {
		t.Errorf("refused %d times", n)
	}
}

// Somebody brings something, he answers, and the others still get their turn. No case comes
// of it.
func TestFloorAnswers(t *testing.T) {
	d, _ := floorDay(t, func(d *courtDayTest) {
		d.answers["Constable Gideon Marsh"] = []string{"The pump is broken, sir.", "Since Monday."}
	}, onlyRules(), hearsFloor(opensWords), callsOn("Gideon Marsh", "Since when?"), says("I shall ask the town to mend it."), hearsFloor(nextWords),
		says("A charge of witchcraft this court does not hear."), closes(lastWords))
	d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, "Since when?", "I shall ask the town to mend it.", nextWords, "A charge of witchcraft this court does not hear.", lastWords)
	d.wantTold(`Constable Gideon Marsh: "The pump is broken, sir."`+"\nStill to have the floor: Josiah Thorne. Go on with hear_floor when you have answered.",
		`Constable Gideon Marsh: "Since Monday."`, `Josiah Thorne: "`+candles+`"`+"\nEverybody in the room has had the floor.")
	// Nobody is shown their trades on the floor: there is no matter that they could be about.
	if slices.ContainsFunc(d.shown, func(s string) bool { return strings.Contains(s, "|") }) || len(d.records.asked) != 0 {
		t.Errorf("shown %q after %d looks into the record", d.shown, len(d.records.asked))
	}
}

// In a matter from the floor they are shown their trades with the people of that matter.
func TestFloorCaseShowsItsOwnDealings(t *testing.T) {
	d, _ := floorDay(t, func(d *courtDayTest) {
		d.records.trades = []sim.CourtRecordRow{paid(clock(9, 0), "gideon", "josiah", 3), paid(clock(9, 5), "gideon", "lewis", 4)}
	}, onlyRules(), hearsFloor(opensWords), opensCase("now"), callsOn("Gideon Marsh", "What did you pay him?"), pays(), closes(lastWords))
	if last := d.shown[len(d.shown)-1]; last != "gideon | Today (Tuesday), 9 in the morning: You paid Josiah Thorne 3 coins." {
		t.Errorf("shown: %q", d.shown)
	}
}

// fakeCases is where a case is saved when he opens it.
type fakeCases struct {
	mu    sync.Mutex
	saved []sim.CourtCase
	fails error
}

func (f *fakeCases) SaveOpenedCase(ctx context.Context, c *sim.CourtCase) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := ctx.Deadline(); !ok {
		return errors.New("the room could wait for ever")
	}
	f.saved = append(f.saved, *c.Clone())
	return f.fails
}

// A case is saved when he opens it, before anything else happens to it: it can have its
// ruling before the next checkpoint. If that fails, the court goes on.
func TestFloorCaseIsSavedAtOnce(t *testing.T) {
	for _, tc := range []struct {
		fails error
		want  []int // which of the two cases each write is for
	}{
		{nil, []int{0, 1}},
		{errors.New("the database is away"), []int{0, 0, 1}}, // once more before the ruling
	} {
		d, _ := floorDay(t, func(d *courtDayTest) { d.cases.fails = tc.fails }, onlyRules(), hearsFloor(opensWords), opensCase("now"), pays(),
			opensCase("next_court", func(a map[string]any) { a["parties"] = []string{"Lewis Walker"} }), closes(lastWords))
		made := d.fromFloor()
		if len(d.cases.saved) != len(tc.want) || len(made) != 2 {
			t.Fatalf("%v: %d writes for %d cases", tc.fails, len(d.cases.saved), len(made))
		}
		for i, c := range d.cases.saved {
			if c.ID != made[tc.want[i]].ID || c.Status != sim.CourtCaseStatusPending || !c.FromFloor || c.Complaint == "" {
				t.Errorf("%v: saved: %+v", tc.fails, c)
			}
		}
		if made[0].Status != sim.CourtCaseStatusRuled || d.coins("gideon") != 14 {
			t.Errorf("%v: the first: %+v", tc.fails, made[0])
		}
	}
}

// What he cannot do, each with the reason and with nothing said aloud.
func TestFloorRefusals(t *testing.T) {
	d, _ := floorDay(t, nil, onlyRules(), hearsFloor(opensWords),
		onlyRules(), // no matter waits for a ruling
		opensCase("soon"),
		opensCase("now", func(a map[string]any) { a["brought_by"] = "Goody Nobody" }),
		opensCase("now", func(a map[string]any) { a["parties"] = []string{"Magistrate"} }),
		opensCase("next_court"),
		opensCase("next_court", func(a map[string]any) { a["brought_by"] = "Gideon Marsh" }), // the same matter again
		opensCase("next_court", func(a map[string]any) { a["parties"] = []string{"Lewis Walker"} }),
		opensCase("next_court", func(a map[string]any) {
			a["brought_by"], a["parties"] = "Gideon Marsh", []string{"Lewis Walker"}
		}),
		hearsFloor(""),
		closes(lastWords))
	d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, setDown,
		"The matter that Josiah Thorne brings, concerning Lewis Walker, is set down for the next court, tomorrow at noon.", lastWords)
	d.wantTold("[refused] No matter waits for a ruling.", `[refused] Say when it is heard: "now" or "next_court".`, `[refused] No villager named "Goody Nobody"`, `[refused] No villager named "Magistrate"`,
		"[refused] A matter between the same people is open already, brought by Josiah Thorne", "[refused] This court has opened 2 new matters already")
	if len(d.fromFloor()) != 2 {
		t.Errorf("%d cases", len(d.fromFloor()))
	}
	// In the middle of a matter from the floor.
	d, _ = floorDay(t, nil, onlyRules(), hearsFloor(opensWords), opensCase("now"), hearsFloor(nextWords), opensCase("next_court"), closes("Enough."), pays(), pays(), closes(lastWords))
	d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, matterRead, payWords, lastWords)
	d.wantTold("[refused] A matter is before the court. Give your ruling on it first.", "[refused] The matter has no ruling yet.", "[refused] The ruling is given, and it is final.")
	if d.coins("gideon") != 14 {
		t.Errorf("paid twice: %d", d.coins("gideon"))
	}
}

// A charge of witchcraft that he opens a case for ends as any other: the court does not
// hear it.
func TestFloorWitchcraft(t *testing.T) {
	d, _ := floorDay(t, nil, onlyRules(), hearsFloor(opensWords),
		opensCase("now", func(a map[string]any) { a["complaint"] = "Josiah Thorne says that his candles were bewitched." }),
		tools(call("r1", "rule", map[string]string{"result": "no_such_charge", "words": "This court hears no such charge."})), closes(lastWords))
	if c := d.fromFloor()[0]; c.Result != sim.CourtResultNoSuchCharge {
		t.Errorf("%+v", c)
	}
}

// The floor has an end of its own, in time and in steps.
func TestFloorEnds(t *testing.T) {
	t.Run("its time is up", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) { d.always = takes(time.Minute, looks()) }, onlyRules(), hearsFloor(opensWords))
		if left := d.seen["no room"]; left < "12:15" || left > "12:17" || d.said[len(d.said)-1] != closedAloud {
			t.Errorf("he left at %s, his last words %q", left, d.said[len(d.said)-1])
		}
	})
	t.Run("a round ends a minute before it, so that he can answer", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) {
			d.change(func(w *sim.World) {
				w.Settings.CourtAfterRuling = time.Minute
				w.Settings.CourtFloorTime = 3 * time.Minute
			})
			d.answers["Constable Gideon Marsh"], d.answers["Josiah Thorne"] = []string{candles}, nil
		}, onlyRules(), hearsFloor(opensWords), takes(100*time.Second, hearsFloor(nextWords)), says("Then I shall answer that."), closes(lastWords))
		d.wantTold("[refused] There is no time left to hear anybody else. Answer what was brought to you, and close the court.")
		d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, "Then I shall answer that.", lastWords)
	})
	t.Run("his steps are used up", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) {
			d.change(func(w *sim.World) { w.Settings.CourtFloorRounds = 15 })
			d.always = looks()
		}, onlyRules(), hearsFloor(opensWords))
		// The reading, the ruling, and 15 from the one that opened the floor.
		if len(d.requests) != 2+15+1 {
			t.Errorf("%d calls", len(d.requests))
		}
		d.wantTold("You have 10 more steps.", "You have 1 more step.")
		if d.said[len(d.said)-1] != closedAloud {
			t.Errorf("said %q", d.said)
		}
	})
	t.Run("the court's limit", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) { d.always = takes(time.Minute, looks()) }, takes(35*time.Minute, onlyRules()), hearsFloor(opensWords))
		if left := d.seen["no room"]; left < "12:45" || left > "12:46" {
			t.Errorf("he left at %s", left)
		}
		d.wantTold("The floor is open until 12:45 in the afternoon at the latest")
	})
	t.Run("a matter in between takes none of its time", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) { d.always = takes(time.Minute, looks()) }, onlyRules(), hearsFloor(opensWords),
			opensCase("now"), takes(10*time.Minute, pays()))
		if left := d.seen["no room"]; left < "12:25" || left > "12:28" {
			t.Errorf("he left at %s", left)
		}
	})
}

// A matter that he hears at once needs time and steps.
func TestFloorCaseTooLate(t *testing.T) {
	const told = "[refused] It is too late to hear another matter today. Set it down for the next court"
	t.Run("time", func(t *testing.T) {
		d, _ := floorDay(t, nil, takes(40*time.Minute+30*time.Second, onlyRules()), hearsFloor(opensWords), opensCase("now"), opensCase("next_court"), closes(lastWords))
		d.wantTold(told)
		if c := d.fromFloor(); len(c) != 1 || c[0].Status != sim.CourtCaseStatusPending {
			t.Errorf("%+v", c)
		}
	})
	t.Run("steps", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) { d.change(func(w *sim.World) { w.Settings.CourtFloorRounds = 8 }) },
			onlyRules(), hearsFloor(opensWords), opensCase("now"), opensCase("next_court"), closes(lastWords))
		d.wantTold(told) // 7 are left when he asks
		d, _ = floorDay(t, func(d *courtDayTest) { d.change(func(w *sim.World) { w.Settings.CourtFloorRounds = 9 }) },
			onlyRules(), hearsFloor(opensWords), opensCase("now"), pays(), closes(lastWords))
		if c := d.fromFloor(); len(c) != 1 || c[0].Status != sim.CourtCaseStatusRuled {
			t.Errorf("with 8 steps left: %+v", c)
		}
	})
	// The steps after a ruling are for the parties and the close. Nobody new gets the floor
	// then, because he could not answer them.
	t.Run("the floor after a matter that took all its steps", func(t *testing.T) {
		script := append([]answer{onlyRules(), hearsFloor(opensWords), opensCase("now")}, slices.Repeat([]answer{looks()}, 11)...)
		d, _ := floorDay(t, func(d *courtDayTest) {
			d.change(func(w *sim.World) { w.Settings.CourtFloorRounds = 12 })
			d.answers["Constable Gideon Marsh"], d.answers["Josiah Thorne"] = []string{"The pump is broken."}, []string{"And my candles."}
		}, append(script, pays(), hearsFloor(nextWords), callsOn("Josiah Thorne", "Are you content?"), closes(lastWords))...)
		d.wantTold("[refused] There is no time left to hear anybody else.")
		d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, matterRead, payWords, "Are you content?", lastWords)
	})
}

// What can go wrong on the floor, and in a matter from it.
func TestFloorWhenItFails(t *testing.T) {
	t.Run("on the floor: the court is closed", func(t *testing.T) {
		for name, why := range map[string]answer{"the model": fails, "the budget": spent} {
			d, c := floorDay(t, nil, onlyRules(), hearsFloor(opensWords), why)
			d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, closedAloud)
			if c.Status != sim.CourtCaseStatusRuled || len(d.requests) != 4 {
				t.Errorf("%s: %s after %d calls", name, c.Status, len(d.requests))
			}
		}
	})
	t.Run("in a matter from it: it waits for the next court", func(t *testing.T) {
		for name, why := range map[string]answer{"the model": fails, "the budget": spent} {
			d, c := floorDay(t, nil, onlyRules(), hearsFloor(opensWords), opensCase("now"), why)
			d.wantSaid("The court is open. "+complaint, rulingWords, opensWords, matterRead, notRuledAloud)
			made := d.fromFloor()[0]
			if c.Status != sim.CourtCaseStatusRuled || made.Status != sim.CourtCaseStatusPending || len(d.requests) != 5 {
				t.Errorf("%s: %s and %s after %d calls", name, c.Status, made.Status, len(d.requests))
			}
			d.pass(3 * time.Hour)
			d.tick()
			if len(d.requests) != 5 {
				t.Errorf("%s: tried again on the same day", name)
			}
			d.set(clock(11, 30).AddDate(0, 0, 1))
			d.script = []answer{summon(), rules()}
			d.tick()
			if d.courtCase(made.ID).Status != sim.CourtCaseStatusRuled {
				t.Errorf("%s: not heard on the next day", name)
			}
		}
	})
	t.Run("no ruling in his steps", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) {
			d.change(func(w *sim.World) { w.Settings.CourtFloorRounds = 12 })
			d.always = looks()
		}, onlyRules(), hearsFloor(opensWords), opensCase("now"))
		d.wantTold("There is no time left for questions. Give your ruling now with rule; you have 6 more steps in all")
		if len(d.requests) != 2+12+1+lastRounds || d.fromFloor()[0].Status != sim.CourtCaseStatusPending || d.said[len(d.said)-1] != notRuledAloud {
			t.Errorf("%d calls, said %q", len(d.requests), d.said)
		}
	})
	t.Run("the limit comes, and he rules without the people", func(t *testing.T) {
		d, _ := floorDay(t, nil, onlyRules(), hearsFloor(opensWords), opensCase("now"), takes(46*time.Minute, looks()), pays())
		made := d.fromFloor()[0]
		if made.Status != sim.CourtCaseStatusRuled || made.InPerson || d.told() != "gideon, josiah" || d.coins("gideon") != 14 {
			t.Errorf("%+v, told %q", made, d.told())
		}
		d.wantTold(courtRisen)
	})
	t.Run("the limit comes, and he does not rule", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) { d.always = looks() }, onlyRules(), hearsFloor(opensWords), opensCase("now"), takes(46*time.Minute, looks()))
		if made := d.fromFloor()[0]; made.Status != sim.CourtCaseStatusPending {
			t.Errorf("%+v", made)
		}
		if left := d.seen["no room"]; left > "12:47" {
			t.Errorf("he left at %s", left)
		}
	})
	t.Run("an operator sends him away in the middle of a round", func(t *testing.T) {
		d, _ := floorDay(t, func(d *courtDayTest) {
			d.answers["Constable Gideon Marsh"], d.answers["Josiah Thorne"] = slices.Repeat([]string{noTurn}, 100), slices.Repeat([]string{noTurn}, 100)
			d.at["12:01"] = func() { d.send(sim.LeaveCourt(d.time())) }
		}, onlyRules(), hearsFloor(opensWords), hearsFloor(nextWords))
		d.wantSaid("The court is open. "+complaint, rulingWords, opensWords)
	})
}

// A case can be opened for what the parties say after the ruling, before the floor is open.
func TestCaseBeforeTheFloorIsOpen(t *testing.T) {
	d, _ := floorDay(t, nil, onlyRules(), callsOn("Josiah Thorne", "Is there something you would say?"), opensCase("now"), pays(), hearsFloor(opensWords), closes(lastWords))
	d.wantSaid("The court is open. "+complaint, rulingWords, "Is there something you would say?", matterRead, payWords, opensWords, lastWords)
	if d.fromFloor()[0].Status != sim.CourtCaseStatusRuled {
		t.Error("no ruling")
	}
}

// What a player says while he thinks of opening the floor, or a case, still reaches him,
// although the hearing's record begins again with it.
func TestFloorLosesNoWords(t *testing.T) {
	seen := clock(12, 40)
	d := newCourtDayWith(t, &sim.Actor{ID: "wendy", DisplayName: "Wendy", Kind: sim.KindPC, State: sim.StateIdle, LastPCSeenAt: &seen}, summon(), onlyRules())
	for _, next := range []struct {
		words string
		then  answer
	}{{"Wait, hear me!", hearsFloor(opensWords)}, {"That is a lie!", opensCase("now")}, {"Thank you.", pays()}, {"Is it over?", closes(lastWords)}} {
		d.script = append(d.script, func(d *courtDayTest, r llm.Request) (llm.Response, error) {
			d.send(sim.SpeakTo("wendy", next.words, "", nil, false, d.time()))
			return next.then(d, r)
		})
	}
	d.change(func(w *sim.World) { w.Settings.CourtFloor = true })
	d.answers["Josiah Thorne"] = []string{candles}
	d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	d.tick()
	d.wantTold(`Said without being asked: Wendy (a newcomer): "Wait, hear me!"`, `Said without being asked: Wendy (a newcomer): "That is a lie!"`, `Said without being asked: Wendy (a newcomer): "Thank you."`)
}

// A case for the next court does not open the floor, and gives him no more time.
func TestCaseWithoutTheFloor(t *testing.T) {
	d, _ := floorDay(t, func(d *courtDayTest) { d.always = takes(40*time.Second, looks()) }, onlyRules(), opensCase("next_court"))
	if left := d.seen["no room"]; left != "12:05" {
		t.Errorf("he left at %s", left)
	}
	// A matter that he hears at once does not either: after its ruling he has the minutes
	// that follow a ruling, and the floor has its whole time when he opens it.
	d, _ = floorDay(t, func(d *courtDayTest) { d.always = takes(40*time.Second, looks()) }, onlyRules(), opensCase("now"), takes(5*time.Minute, pays()))
	if left := d.seen["no room"]; left < "12:10" || left > "12:11" {
		t.Errorf("after a matter he left at %s", left)
	}
	d, _ = floorDay(t, func(d *courtDayTest) { d.always = takes(40*time.Second, looks()) }, onlyRules(), opensCase("now"), takes(5*time.Minute, pays()), hearsFloor(opensWords))
	if left := d.seen["no room"]; left < "12:20" || left > "12:22" {
		t.Errorf("after a matter and the floor he left at %s", left)
	}
}

// A player talks without end. He hears it, and the others get their turn.
func TestFloorPlayerTalksOn(t *testing.T) {
	seen := clock(12, 40)
	talks := func(words string, then answer) answer {
		return func(d *courtDayTest, r llm.Request) (llm.Response, error) {
			d.send(sim.SpeakTo("wendy", words, "", nil, false, d.time()))
			return then(d, r)
		}
	}
	d := newCourtDayWith(t, &sim.Actor{ID: "wendy", DisplayName: "Wendy", Kind: sim.KindPC, State: sim.StateIdle, LastPCSeenAt: &seen},
		summon(), onlyRules(), hearsFloor(opensWords), talks("And another thing!", hearsFloor(nextWords)), talks("And one more!", hearsFloor(nextWords)), closes(lastWords))
	d.change(func(w *sim.World) { w.Settings.CourtFloor = true })
	d.answers["Constable Gideon Marsh"] = []string{"The pump is broken, sir."}
	d.answers["Wendy"] = []string{"He sold me a bad shovel.", "Hear me!"}
	d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	d.tick()
	// She speaks while his words are still being read, so she is the first.
	d.wantTold(`Wendy (a newcomer): "He sold me a bad shovel. Hear me!"`+"\nStill to have the floor: Constable Gideon Marsh, Josiah Thorne.",
		`Constable Gideon Marsh: "The pump is broken, sir."`+"\nStill to have the floor: Josiah Thorne.", "Had the word and kept silent: Josiah Thorne.")
}
