package court

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// hearing_test.go — LLM-1327, a matter before the people, against a running world, a
// scripted Magistrate and villagers who answer what the test gives them. The rows are
// those of the walk table on the ticket.

func says(words string) answer {
	return tools(call("t1", "say", map[string]string{"words": words}))
}

func callsOn(name, words string) answer {
	return tools(call("t1", "call_on", map[string]string{"name": name, "words": words}))
}

func asksRoom(words string) answer {
	return tools(call("t1", "ask_room", map[string]string{"words": words}))
}

func waits(seconds int) answer {
	return tools(call("t1", "wait", map[string]any{"seconds": seconds}))
}

func closes(words string) answer {
	return tools(call("t1", "close_court", map[string]string{"words": words}))
}

func looks() answer {
	return tools(call("t1", "look_in_purse", map[string]string{"person": "Josiah Thorne"}))
}

// onlyRules gives the ruling and does not close.
func onlyRules() answer {
	return tools(call("r1", "rule", map[string]string{"result": "no_case", "words": rulingWords}))
}

func spent(*courtDayTest, llm.Request) (llm.Response, error) {
	return llm.Response{}, &llm.Error{Class: llm.ErrorBudgetExceeded, Message: "402"}
}

// toldHim is everything he was told in answer to his calls, in order.
func (d *courtDayTest) toldHim() string {
	var b strings.Builder
	for _, r := range d.requests {
		b.WriteString(lastText(r) + "\n----\n")
	}
	return b.String()
}

// oneMatter is a court day with one complaint about Josiah Thorne, held to its end.
func oneMatter(t *testing.T, prepare func(d *courtDayTest), script ...answer) (*courtDayTest, *sim.CourtCase) {
	t.Helper()
	d := newCourtDay(t, append([]answer{summon("Josiah Thorne")}, script...)...)
	id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	if prepare != nil {
		prepare(d)
	}
	d.tick()
	d.wantPace()
	return d, d.courtCase(id)
}

// wantPace: he says nothing before the room has read the line before it.
func (d *courtDayTest) wantPace() {
	d.t.Helper()
	for i := 1; i < len(d.spoken); i++ {
		last, next := d.spoken[i-1], d.spoken[i]
		if gap := next.at.Sub(last.at); next.who == string(sim.MagistrateActorID) && gap < sim.CourtReadingTime(last.text) {
			d.t.Errorf("%q comes %v after %q, which takes %v to read", next.text, gap, last.text, sim.CourtReadingTime(last.text))
		}
	}
}

func (d *courtDayTest) wantSaid(want ...string) {
	d.t.Helper()
	if !slices.Equal(d.said, want) {
		d.t.Errorf("he said:\n  %s\nwant:\n  %s", strings.Join(d.said, "\n  "), strings.Join(want, "\n  "))
	}
}

func (d *courtDayTest) wantTold(want ...string) {
	d.t.Helper()
	all := d.toldHim()
	for _, w := range want {
		if !strings.Contains(all, w) {
			d.t.Errorf("he is never told %q. He was told:\n%s", w, all)
		}
	}
}

const complaint = `Constable Gideon Marsh brings this complaint, concerning Josiah Thorne: "The ledger was stolen."`

// longAnswer takes longer to read than the question before it.
const longAnswer = " He came to my door at first light and said that it was gone from the shelf, and that he had looked for it in every corner of the house, and that nobody had been there."

// A whole session, with every part in the order of the ticket.
func TestHearingAllParts(t *testing.T) {
	d, c := oneMatter(t, func(d *courtDayTest) {
		d.answers["Constable Gideon Marsh"] = []string{"I saw nothing myself. John told me of it." + longAnswer, "I know no more."}
		d.answers["Josiah Thorne"] = []string{"I never had a ledger.", "I was at my shop.", "", "I thank the court."}
	},
		says("Good people, the court is open."),
		callsOn("Constable Gideon Marsh", "What did you see yourself?"),
		callsOn("Josiah Thorne", "What do you say to this?"),
		callsOn("Josiah Thorne", "Where were you on that day?"),
		asksRoom("Does anybody else know something of it?"),
		waits(60),
		looks(),
		onlyRules(),
		callsOn("Josiah Thorne", "Is there something you would say?"),
		closes(lastWords),
	)
	if c.Status != sim.CourtCaseStatusRuled || c.Words != rulingWords || !c.InPerson {
		t.Fatalf("the case = %+v", c)
	}
	d.wantSaid("Good people, the court is open.", complaint, "What did you see yourself?", "What do you say to this?", "Where were you on that day?",
		"Does anybody else know something of it?", rulingWords, "Is there something you would say?", lastWords)
	if len(d.requests) != 11 {
		t.Errorf("%d model calls, want 11", len(d.requests))
	}
	d.wantTold(
		"The people are waiting for your first words.",
		"and then the complaint was read aloud in your voice.",
		`Constable Gideon Marsh: "I saw nothing myself. John told me of it.`+longAnswer+`"`,
		`Josiah Thorne: "I never had a ledger."`,
		`Constable Gideon Marsh: "I know no more."`, // asked as one of the room
		"Had the word and kept silent: Josiah Thorne.",
		"The room has waited 60 seconds.",
		"Josiah Thorne holds 20 coins",
		"The court sits until 12:45 in the afternoon.",
		"The ruling is given. Hear those it concerns",
		`Josiah Thorne: "I thank the court."`,
	)
	// The tools are the same on every call in the room, or the provider reads all of it
	// again at full price.
	for _, r := range d.requests[2:] {
		if !reflect.DeepEqual(r.Tools, d.requests[1].Tools) || r.SceneID != d.requests[1].SceneID || r.StableContext != d.requests[0].StableContext {
			t.Fatalf("a call in the room differs from the one before: %+v", r.Tools)
		}
	}
}

// He need not do all of it, and not in that order.
func TestHearingSkipsParts(t *testing.T) {
	t.Run("he calls on somebody before he has opened the court", func(t *testing.T) {
		d, c := oneMatter(t, nil, callsOn("Josiah Thorne", "What do you say?"), rules())
		d.wantSaid("The court is open. "+complaint, "What do you say?", rulingWords, lastWords)
		if c.Status != sim.CourtCaseStatusRuled {
			t.Error("no ruling")
		}
	})
	t.Run("he speaks to one person first", func(t *testing.T) {
		d, _ := oneMatter(t, nil, tools(call("t1", "say", map[string]string{"words": "Constable, stand up.", "to": "Gideon Marsh"})), rules())
		d.wantSaid("Constable, stand up.", complaint, rulingWords, lastWords)
	})
	t.Run("he speaks first to somebody who is not there", func(t *testing.T) {
		d, _ := oneMatter(t, nil, tools(call("t1", "say", map[string]string{"words": "Lewis, stand up.", "to": "Lewis Walker"})), says("The court is open."), rules())
		d.wantSaid("The court is open.", complaint, rulingWords, lastWords)
		d.wantTold(`[refused] Nobody called "Lewis Walker" is in the room. In the room: Constable Gideon Marsh, Josiah Thorne.`)
	})
	t.Run("everything in one answer", func(t *testing.T) {
		d, c := oneMatter(t, nil, tools(
			call("a", "say", map[string]string{"words": "The court is open."}),
			call("b", "rule", map[string]string{"result": "no_case", "words": rulingWords}),
			call("c", "close_court", map[string]string{"words": lastWords}),
			call("d", "say", map[string]string{"words": "One thing more."}),
		))
		d.wantSaid("The court is open.", complaint, rulingWords, lastWords)
		if c.Status != sim.CourtCaseStatusRuled || len(d.requests) != 2 {
			t.Errorf("%s after %d calls", c.Status, len(d.requests))
		}
	})
}

// The people have come to hear the complaint. When he only reads, the engine opens the
// court for him.
func TestHearingIsOpenedForHim(t *testing.T) {
	d, c := oneMatter(t, nil, looks(), looks(), waits(30), looks(), says("Now, to the matter."), rules())
	d.wantSaid("The court is open. "+complaint, "Now, to the matter.", rulingWords, lastWords)
	d.wantTold(openedForHim)
	if strings.Contains(lastText(d.requests[openingRounds]), openedForHim) || !strings.Contains(lastText(d.requests[openingRounds+1]), openedForHim) {
		t.Error("not after his fourth step")
	}
	if c.Status != sim.CourtCaseStatusRuled {
		t.Error("no ruling")
	}
}

func TestHearingPeople(t *testing.T) {
	out := func(d *courtDayTest, id sim.ActorID) {
		d.change(func(w *sim.World) {
			until := clock(20, 0)
			w.Actors[id].State, w.Actors[id].SleepingUntil = sim.StateSleeping, &until
		})
	}
	// goes is somebody who walks out while the Magistrate thinks.
	goes := func(id sim.ActorID) answer {
		return func(d *courtDayTest, r llm.Request) (llm.Response, error) {
			now := d.time()
			d.change(func(w *sim.World) {
				if _, err := sim.LeaveHuddle(id, now).Fn(w); err != nil {
					t.Error(err)
				}
				to := sim.StructureID("home")
				w.Actors[id].MoveIntent = &sim.MoveIntent{Destination: sim.MoveDestination{StructureID: &to}}
			})
			return looks()(d, r)
		}
	}
	t.Run("only the constable", func(t *testing.T) {
		d := newCourtDay(t, summon(), asksRoom("Who knows of it?"), rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		out(d, "josiah")
		d.tick()
		d.wantTold("In the room: Constable Gideon Marsh.", "Nobody in the room had anything to say.\nHad the word and kept silent: Constable Gideon Marsh.")
		if d.courtCase(id).Status != sim.CourtCaseStatusRuled || d.told() != "josiah" {
			t.Errorf("%s, told %q", d.courtCase(id).Status, d.told())
		}
	})
	t.Run("the constable is not there", func(t *testing.T) {
		d, _ := oneMatter(t, func(d *courtDayTest) { out(d, "gideon") }, callsOn("Gideon Marsh", "What did you see?"), rules())
		d.wantTold("[refused] Constable Gideon Marsh is here, asleep.")
		d.wantSaid("The court is open. "+complaint, rulingWords, lastWords)
	})
	t.Run("the room is empty", func(t *testing.T) {
		d := newCourtDay(t, summon(), asksRoom("Is anybody there?"), rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		out(d, "gideon")
		out(d, "josiah")
		d.tick()
		d.wantTold("Nobody is in the room.", "Nobody in the room had anything to say.")
		if d.courtCase(id).Status != sim.CourtCaseStatusRuled || d.told() != "gideon, josiah" {
			t.Errorf("%s, told %q", d.courtCase(id).Status, d.told())
		}
	})
	t.Run("somebody walks out instead of an answer", func(t *testing.T) {
		d, _ := oneMatter(t, func(d *courtDayTest) { d.answers["Josiah Thorne"] = []string{walksOut} }, callsOn("Josiah Thorne", "What do you say?"), rules())
		d.wantTold("Went out without an answer: Josiah Thorne.")
	})
	t.Run("somebody goes before their turn", func(t *testing.T) {
		d, _ := oneMatter(t, nil, says("The court is open."), goes("josiah"), callsOn("Josiah Thorne", "What do you say?"), rules())
		d.wantTold("Gone out since: Josiah Thorne.", `[refused] Nobody called "Josiah Thorne" is in the room. In the room: Constable Gideon Marsh.`)
		d.wantSaid("The court is open.", complaint, rulingWords, lastWords)
		if d.told() != "josiah" {
			t.Errorf("woken with the ruling: %q", d.told())
		}
	})
	t.Run("the answer never comes", func(t *testing.T) {
		d, _ := oneMatter(t, func(d *courtDayTest) { d.answers["Josiah Thorne"] = slices.Repeat([]string{noTurn}, 100) },
			callsOn("Josiah Thorne", "What do you say?"), rules())
		d.wantTold("No answer came from: Josiah Thorne.")
	})
	t.Run("a player speaks unasked, and is called on", func(t *testing.T) {
		seen := clock(12, 30)
		d := newCourtDayWith(t, &sim.Actor{ID: "wendy", DisplayName: "Wendy", Kind: sim.KindPC, State: sim.StateIdle, LastPCSeenAt: &seen},
			summon(), says("The court is open."), func(d *courtDayTest, r llm.Request) (llm.Response, error) {
				d.send(sim.SpeakTo("wendy", "I have a word to say!", "", nil, false, d.time()))
				return looks()(d, r)
			}, callsOn("Wendy", "Then say it."), rules())
		d.answers["Wendy"] = []string{"I keep the ledger."}
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.tick()
		d.wantTold("Said without being asked: Wendy (a newcomer): \"I have a word to say!\"", `Wendy (a newcomer): "I keep the ledger."`)
	})
}

// He waits for people on the road, and not for ever.
func TestHearingWaitsForLatecomers(t *testing.T) {
	onTheWay := func(d *courtDayTest) {
		d.at["11:59"] = func() {
			d.change(func(w *sim.World) {
				to := meetingHouse
				w.Actors["lewis"].MoveIntent = &sim.MoveIntent{Destination: sim.MoveDestination{StructureID: &to}}
			})
		}
	}
	for _, tc := range []struct {
		name        string
		prepare     func(d *courtDayTest)
		least, most time.Duration
	}{
		{"the road is empty after two minutes", func(d *courtDayTest) {
			onTheWay(d)
			d.at["12:02"] = func() { d.change(func(w *sim.World) { w.Actors["lewis"].MoveIntent = nil }) }
		}, 2 * time.Minute, 3 * time.Minute},
		{"somebody never arrives", onTheWay, 5 * time.Minute, 5*time.Minute + 15*time.Second},
		{"nobody is on the way", nil, 0, 20 * time.Second},
		{"the court is short, and he waits a third of it", func(d *courtDayTest) {
			onTheWay(d)
			d.change(func(w *sim.World) { w.Settings.CourtLimit = 6 * time.Minute })
		}, 2 * time.Minute, 2*time.Minute + 15*time.Second},
		{"the setting says less", func(d *courtDayTest) {
			onTheWay(d)
			d.change(func(w *sim.World) { w.Settings.CourtLateWait = time.Minute })
		}, time.Minute, 2 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _ := oneMatter(t, tc.prepare, rules())
			if at := d.spoken[0].at.Sub(clock(12, 0)); at < tc.least || at > tc.most {
				t.Errorf("the court begins after %v", at)
			}
		})
	}
}

// The ruling counts when it is given. Whatever happens after it, nobody is asked for one
// again, and the court is closed.
func TestHearingAfterTheRuling(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script []answer
		always answer
		calls  int // in the room; 0: not counted
		closed string
		room   string
	}{
		{"he closes before it, and rules twice", []answer{closes("Enough."), onlyRules(),
			tools(call("r2", "rule", map[string]string{"result": "found_for", "found_for": "Josiah Thorne", "words": "I have changed my mind."})), closes(lastWords)}, nil, 4, lastWords, "12:00"},
		{"the model fails", []answer{onlyRules()}, fails, 2, closedAloud, "12:00"},
		{"the budget is spent", []answer{onlyRules()}, spent, 2, closedAloud, "12:00"},
		{"he only writes prose", []answer{onlyRules()}, prose, 4, closedAloud, "12:00"},
		{"he goes on, and uses up his rounds", []answer{onlyRules()}, looks(), 1 + roundsAfterRuling, closedAloud, "12:00"},
		{"he goes on, and his time is up", []answer{onlyRules()}, takes(40*time.Second, looks()), 0, closedAloud, "12:05"},
		{"he closes with no words", []answer{onlyRules(), closes(" ")}, nil, 2, closedAloud, "12:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, c := oneMatter(t, func(d *courtDayTest) { d.always = tc.always }, tc.script...)
			if c.Status != sim.CourtCaseStatusRuled || c.Words != rulingWords {
				t.Errorf("the case: %+v", c)
			}
			d.wantSaid("The court is open. "+complaint, rulingWords, tc.closed)
			if n := len(d.requests) - 1; tc.calls > 0 && n != tc.calls {
				t.Errorf("%d calls in the room, want %d", n, tc.calls)
			}
			for _, r := range d.requests {
				if r.SceneID != d.requests[0].SceneID {
					t.Fatal("another session")
				}
			}
			if d.seen["no room"] != tc.room {
				t.Errorf("he left at %s, want %s", d.seen["no room"], tc.room)
			}
			if got := sinkKinds(d.sink); got["ruled:josiah"] != 1 || got["ruled:gideon"] != 1 {
				t.Errorf("memory rows: %v", got)
			}
		})
	}
	t.Run("what he is told", func(t *testing.T) {
		d, _ := oneMatter(t, nil, closes("Enough."), onlyRules(), onlyRules(), closes(lastWords))
		d.wantTold("[refused] The matter has no ruling yet.", "[refused] The ruling is given, and it is final.", "At 12:05 in the afternoon it is closed for you.")
		d, _ = oneMatter(t, nil, takes(43*time.Minute, onlyRules()), closes(lastWords))
		d.wantTold("At 12:45 in the afternoon it is closed for you.")
	})
}

// He never rules: he is told in time, questions end, he gets a few more steps, and the
// people hear that there is no ruling today.
func TestHearingWithoutARuling(t *testing.T) {
	t.Run("his time is up", func(t *testing.T) {
		d, c := oneMatter(t, func(d *courtDayTest) { d.always = takes(time.Minute, callsOn("Josiah Thorne", "And then?")) })
		if c.Status != sim.CourtCaseStatusPending {
			t.Fatal("ruled by nobody")
		}
		d.wantTold("[refused] There is no time left for an answer. Come to your ruling.", courtRisen, "[refused] The court is not sitting any more")
		if last := d.said[len(d.said)-1]; !strings.HasPrefix(last, "The court's time is up, and the court is closed. What has no ruling yet stays open") {
			t.Errorf("his last words: %q", last)
		}
		if left := d.seen["no room"]; left < "12:45" || left > "12:46" {
			t.Errorf("he left at %s", left)
		}
		for _, r := range d.requests {
			if text := lastText(r); strings.Contains(text, "The time is running out: come to your ruling.") {
				if !strings.Contains(text, "It is 12:35") {
					t.Errorf("warned at the wrong time: %s", text)
				}
				return
			}
		}
		t.Error("he is never told that the time runs out")
	})
	t.Run("his rounds are used up", func(t *testing.T) {
		d, c := oneMatter(t, func(d *courtDayTest) { d.always = looks() })
		if n := len(d.requests) - 1; n != sim.DefaultCourtRounds+lastRounds {
			t.Errorf("%d calls in the room", n)
		}
		d.wantSaid("The court is open. "+complaint, noRulingAloud)
		d.wantTold("You have 10 more steps before you must rule", "There is no time left for questions. Give your ruling now with rule; you have 6 more steps in all")
		if c.Status != sim.CourtCaseStatusPending || d.seen["no room"] != "12:00" {
			t.Errorf("%s, he left at %s", c.Status, d.seen["no room"])
		}
	})
	t.Run("he rules in his last step", func(t *testing.T) {
		script := slices.Repeat([]answer{looks()}, sim.DefaultCourtRounds+lastRounds-1)
		d, c := oneMatter(t, nil, append(script, onlyRules(), callsOn("Josiah Thorne", "Well?"), closes(lastWords))...)
		if c.Status != sim.CourtCaseStatusRuled {
			t.Error("no ruling")
		}
		d.wantSaid("The court is open. "+complaint, rulingWords, "Well?", lastWords)
	})
	t.Run("he asks when only the ruling is left", func(t *testing.T) {
		script := slices.Repeat([]answer{looks()}, sim.DefaultCourtRounds)
		d, _ := oneMatter(t, nil, append(script, callsOn("Josiah Thorne", "Well?"), rules())...)
		d.wantTold("[refused] There is no time left for that. Give your ruling now with rule.")
		d.wantSaid("The court is open. "+complaint, rulingWords, lastWords)
	})
	t.Run("the setting gives him fewer", func(t *testing.T) {
		d, _ := oneMatter(t, func(d *courtDayTest) {
			d.always = looks()
			d.change(func(w *sim.World) { w.Settings.CourtRounds = 5 })
		})
		if n := len(d.requests) - 1; n != 5+lastRounds {
			t.Errorf("%d calls in the room", n)
		}
	})
}

// The limit in each part of the matter. He goes about 12:45, and the ruling he gives
// after it is sent.
func TestHearingLimitInEachPart(t *testing.T) {
	const late = 46 * time.Minute
	long := strings.TrimSpace(strings.Repeat("There was no ledger in this village and none was taken. ", 25)) // two lines
	for _, tc := range []struct {
		name   string
		script []answer
		aloud  bool
	}{
		{"before he has opened the court", []answer{takes(late, onlyRules())}, false},
		{"while he thinks", []answer{says("The court is open."), takes(late, onlyRules())}, false},
		{"in a quiet moment", []answer{says("The court is open."), takes(39*time.Minute, waits(180)), takes(5*time.Minute, onlyRules())}, false},
		{"after the ruling", []answer{onlyRules(), takes(late, closes(lastWords))}, true},
		{"while the ruling is said", []answer{says("The court is open."), takes(44*time.Minute+20*time.Second, tools(call("r1", "rule", map[string]string{"result": "no_case", "words": long})))}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, c := oneMatter(t, nil, tc.script...)
			if c.Status != sim.CourtCaseStatusRuled || c.InPerson != tc.aloud {
				t.Errorf("the case: %+v", c)
			}
			if last := d.said[len(d.said)-1]; !strings.HasPrefix(last, "The court's time is up, and the court is closed.") || strings.Contains(last, "stays open") == tc.aloud {
				t.Errorf("his last words: %q", last)
			}
			if left := d.seen["no room"]; left < "12:45" || left > "12:47" {
				t.Errorf("he left at %s", left)
			}
			want := "gideon, josiah"
			if tc.aloud {
				want = ""
			}
			if d.told() != want {
				t.Errorf("woken with the ruling: %q, want %q", d.told(), want)
			}
		})
	}
	t.Run("a question is over before it", func(t *testing.T) {
		d, _ := oneMatter(t, func(d *courtDayTest) { d.answers["Josiah Thorne"] = slices.Repeat([]string{noTurn}, 200) },
			says("The court is open."), takes(41*time.Minute, callsOn("Josiah Thorne", "Well?")), rules())
		d.wantTold("No answer came from: Josiah Thorne.")
		for _, s := range d.spoken {
			if s.text == rulingWords && s.at.After(clock(12, 42).Add(20*time.Second)) {
				t.Errorf("the ruling is said at %v", s.at)
			}
		}
		if d.said[len(d.said)-1] != lastWords {
			t.Errorf("said %q", d.said)
		}
	})
	for _, tc := range []struct {
		left time.Duration // until questions end, at 12:42
		ask  bool
	}{{25 * time.Second, true}, {15 * time.Second, false}} {
		t.Run(tc.left.String()+" left for a question", func(t *testing.T) {
			d, _ := oneMatter(t, nil, says("The court is open."), func(d *courtDayTest, r llm.Request) (llm.Response, error) {
				d.pass(clock(12, 42).Add(-tc.left).Sub(d.time()))
				return callsOn("Josiah Thorne", "Well?")(d, r)
			}, rules())
			if asked := slices.Contains(d.said, "Well?"); asked != tc.ask {
				t.Errorf("asked: %v", asked)
			}
		})
	}
	t.Run("an operator opens another court in the middle", func(t *testing.T) {
		d, c := oneMatter(t, func(d *courtDayTest) {
			d.at["12:10"] = func() {
				d.send(sim.LeaveCourt(d.time()))
				d.send(sim.EnterCourt(d.time().Add(time.Second)))
			}
		}, says("The court is open."), takes(12*time.Minute, says("Where is everybody?")), onlyRules())
		if c.Status != sim.CourtCaseStatusRuled || c.InPerson || d.told() != "gideon, josiah" {
			t.Errorf("%+v, told %q", c, d.told())
		}
		d.wantSaid("The court is open.", complaint)
		if !d.send(sim.CourtRoom(d.time())).(sim.CourtRoomView).Sitting {
			t.Error("the runner has closed a court that is not its own")
		}
	})
	t.Run("an operator sends him away in the middle", func(t *testing.T) {
		d, c := oneMatter(t, func(d *courtDayTest) { d.at["12:10"] = func() { d.send(sim.LeaveCourt(d.time())) } },
			says("The court is open."), takes(12*time.Minute, says("Where is everybody?")), onlyRules())
		if c.Status != sim.CourtCaseStatusRuled || c.InPerson || d.told() != "gideon, josiah" {
			t.Errorf("%+v, told %q", c, d.told())
		}
		d.wantSaid("The court is open.", complaint)
	})
}

// The model fails in the middle.
func TestHearingModelFails(t *testing.T) {
	t.Run("the second session knows what was said", func(t *testing.T) {
		d, c := oneMatter(t, func(d *courtDayTest) { d.answers["Josiah Thorne"] = []string{"I never had a ledger."} },
			says("The court is open."), callsOn("Josiah Thorne", "What do you say?"), fails, rules())
		d.wantSaid("The court is open.", complaint, "What do you say?", rulingWords, lastWords)
		again := lastText(d.requests[len(d.requests)-1])
		for _, want := range []string{"- Magistrate: " + sim.QuoteWords(complaint), `- Magistrate: "What do you say?"`, `- Josiah Thorne: "I never had a ledger."`, secondSession, "the court is yours"} {
			if !strings.Contains(again, want) {
				t.Errorf("the second session is told, without %q:\n%s", want, again)
			}
		}
		if c.Status != sim.CourtCaseStatusRuled {
			t.Error("no ruling")
		}
	})
	t.Run("twice", func(t *testing.T) {
		d, c := oneMatter(t, nil, says("The court is open."), fails, fails)
		d.wantSaid("The court is open.", complaint, noRulingAloud)
		if c.Status != sim.CourtCaseStatusPending {
			t.Error("ruled by nobody")
		}
	})
	t.Run("too late for another session", func(t *testing.T) {
		d, _ := oneMatter(t, nil, says("The court is open."), takes(43*time.Minute, fails), rules())
		d.wantSaid("The court is open.", complaint, noRulingAloud)
		if len(d.requests) != 3 {
			t.Errorf("%d calls", len(d.requests))
		}
	})
	t.Run("the ruling is on record", func(t *testing.T) {
		d, c := oneMatter(t, nil, says("The court is open."), func(d *courtDayTest, _ llm.Request) (llm.Response, error) {
			d.records.record = &sim.CourtRecord{Ruling: map[string]any{"result": "no_case", "words": recordedWords}, RuledAt: clock(12, 1),
				RuledFor: map[sim.ActorID]bool{"josiah": true, "gideon": true}}
			return llm.Response{}, errors.New("the model is down")
		})
		if c.Words != recordedWords || len(d.requests) != 3 {
			t.Errorf("%+v after %d calls", c, len(d.requests))
		}
	})
	// Prose is no failure as long as he acts in between.
	t.Run("prose now and then", func(t *testing.T) {
		d, c := oneMatter(t, nil, prose, says("The court is open."), prose, prose, looks(), prose, prose, rules())
		if c.Status != sim.CourtCaseStatusRuled || d.requests[len(d.requests)-1].SceneID != d.requests[0].SceneID {
			t.Errorf("%s", c.Status)
		}
		d.wantTold(courtNudge + "\n\nIt is noon.")
	})
}

// The hour to the next try counts from the end of the hearing that failed.
func TestHearingTriedAgainAfterAnHour(t *testing.T) {
	d, c := oneMatter(t, nil, says("The court is open."), takes(43*time.Minute, fails), rules())
	d.pass(50 * time.Minute) // 1:33, more than an hour after noon
	d.tick()
	if len(d.requests) != 3 {
		t.Fatal("tried again within the hour")
	}
	d.pass(11 * time.Minute)
	d.tick()
	if c = d.courtCase(c.ID); c.Status != sim.CourtCaseStatusRuled || c.InPerson {
		t.Errorf("%+v", c)
	}
}

// The budget ends in other parts of the day.
func TestHearingBudgetSpentElsewhere(t *testing.T) {
	two := func(t *testing.T, script ...answer) (d *courtDayTest, status func() string) {
		d = newCourtDay(t, script...)
		first := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		second := d.file(clock(10, 0), "The shovel was never made.", "Lewis Walker")
		d.tick()
		return d, func() string { return d.courtCase(first).Status + ", " + d.courtCase(second).Status }
	}
	t.Run("after the first ruling", func(t *testing.T) {
		d, status := two(t, summon(), summon(), onlyRules(), spent)
		if status() != "ruled, pending" || len(d.requests) != 4 {
			t.Errorf("%s after %d calls", status(), len(d.requests))
		}
		d.wantSaid("The court is open. "+complaint, rulingWords, noMoreRulingsAloud)
	})
	t.Run("while he reads: nobody is called for nothing", func(t *testing.T) {
		d, status := two(t, summon(), spent)
		d.wantSeen("call -, room -")
		if status() != "pending, pending" || len(d.requests) != 2 {
			t.Errorf("%s after %d calls", status(), len(d.requests))
		}
		d.always = rules()
		d.pass(clock(12, 1).Sub(d.time()))
		d.tick()
		if status() != "ruled, ruled" || len(d.said) != 0 {
			t.Errorf("at noon, with money again: %s, he said %q", status(), d.said)
		}
	})
}

// With the budget spent no case is lost, and nobody tries the next one in vain.
func TestHearingBudgetSpent(t *testing.T) {
	d := newCourtDay(t, summon(), summon(), says("The court is open."), spent)
	first := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	second := d.file(clock(10, 0), "The shovel was never made.", "Lewis Walker")
	d.tick()
	if len(d.requests) != 4 || d.courtCase(first).Status != sim.CourtCaseStatusPending || d.courtCase(second).Status != sim.CourtCaseStatusPending {
		t.Fatalf("%d calls, %s and %s", len(d.requests), d.courtCase(first).Status, d.courtCase(second).Status)
	}
	d.wantSaid("The court is open.", complaint, noMoreRulingsAloud)
	d.pass(30 * time.Minute)
	d.tick()
	if len(d.requests) != 4 {
		t.Error("tried again within the hour")
	}
	d.always = rules()
	d.pass(31 * time.Minute)
	d.tick()
	if d.courtCase(first).Status != sim.CourtCaseStatusRuled || d.courtCase(second).Status != sim.CourtCaseStatusRuled {
		t.Errorf("when there is money again: %s and %s", d.courtCase(first).Status, d.courtCase(second).Status)
	}
}

func TestHearingTwoMatters(t *testing.T) {
	two := func(t *testing.T, script ...answer) (*courtDayTest, sim.CourtCaseID, sim.CourtCaseID) {
		d := newCourtDay(t, append([]answer{summon(), summon()}, script...)...)
		first := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		second := d.file(clock(10, 0), "The shovel was never made.", "Lewis Walker")
		return d, first, second
	}
	const other = `Constable Gideon Marsh brings this complaint, concerning Lewis Walker: "The shovel was never made."`
	t.Run("the first takes more than its share", func(t *testing.T) {
		d, first, second := two(t)
		d.always = func(d *courtDayTest, r llm.Request) (llm.Response, error) {
			if strings.Contains(r.StableContext, "The shovel was never made.") {
				return rules()(d, r)
			}
			return takes(time.Minute, looks())(d, r)
		}
		d.tick()
		if d.courtCase(first).Status != sim.CourtCaseStatusPending || d.courtCase(second).Status != sim.CourtCaseStatusRuled || !d.courtCase(second).InPerson {
			t.Errorf("%s and %s", d.courtCase(first).Status, d.courtCase(second).Status)
		}
		d.wantSaid("The court is open. "+complaint, noRulingAloud, "The court turns to the next matter. "+other, rulingWords, lastWords)
		d.wantTold("Another matter waits after this one", "This matter has until 12:22 in the afternoon.", "This matter is the next one before it.")
		if left := d.seen["no room"]; left > "12:32" {
			t.Errorf("he left at %s", left)
		}
	})
	t.Run("no time is left for the second", func(t *testing.T) {
		d, first, second := two(t, takes(42*time.Minute, rules()), rules())
		d.tick()
		if d.courtCase(first).Status != sim.CourtCaseStatusRuled || d.courtCase(second).Status != sim.CourtCaseStatusRuled || d.courtCase(second).InPerson {
			t.Errorf("%+v, %+v", d.courtCase(first), d.courtCase(second))
		}
		d.wantSaid("The court is open. "+complaint, rulingWords, lastWords, noMoreRulingsAloud)
		if d.told() != "gideon, lewis" {
			t.Errorf("woken with the ruling: %q", d.told())
		}
		if len(d.requests) != 4 || d.requests[3].SceneID != d.requests[1].SceneID || !strings.Contains(lastText(d.requests[3]), "nobody is there to hear you") {
			t.Errorf("the second is told %q", lastText(d.requests[len(d.requests)-1]))
		}
	})
	// The first may go on after its ruling, but not on the time of the second.
	t.Run("the first rules at the end of its share", func(t *testing.T) {
		d, _, second := two(t)
		d.always = func(d *courtDayTest, r llm.Request) (llm.Response, error) {
			if strings.Contains(r.StableContext, "The shovel was never made.") {
				return rules()(d, r)
			}
			if d.time().Before(clock(12, 22)) {
				d.pass(clock(12, 22).Sub(d.time()))
				return onlyRules()(d, r)
			}
			return takes(30*time.Second, looks())(d, r)
		}
		d.tick()
		d.wantTold("At 12:24 in the afternoon it is closed for you.")
		if d.courtCase(second).Status != sim.CourtCaseStatusRuled || d.seen["no room"] > "12:26" {
			t.Errorf("%s, he left at %s", d.courtCase(second).Status, d.seen["no room"])
		}
	})
	t.Run("what was said in the first is not told in the second", func(t *testing.T) {
		d, _, _ := two(t, says("The court is open."), func(d *courtDayTest, r llm.Request) (llm.Response, error) {
			d.send(sim.SpeakTo("josiah", "This is nonsense.", "", nil, false, d.time()))
			return rules()(d, r)
		}, looks(), rules())
		d.tick()
		if len(d.requests) != 6 || strings.Contains(d.toldHim(), "nonsense") {
			t.Errorf("told in the wrong matter:\n%s", d.toldHim())
		}
	})
}

// hangingClient says when a call has begun, and answers none before its context ends.
type hangingClient chan struct{}

func (c hangingClient) Complete(ctx context.Context, _ llm.Request) (llm.Response, error) {
	c <- struct{}{}
	<-ctx.Done()
	return llm.Response{}, ctx.Err()
}

// A court that is being prepared can be called off until he comes in.
func TestCallOff(t *testing.T) {
	// forced is an operator's court at 15:00 in ten minutes, for a case of that afternoon.
	forced := func(t *testing.T, script ...answer) (*courtDayTest, sim.CourtCaseID) {
		d := newCourtDay(t, script...)
		d.set(clock(15, 0))
		return d, d.file(clock(14, 0), "The ledger was stolen.", "Josiah Thorne")
	}
	sit := func(d *courtDayTest) {
		if _, err := d.r.SitLive(10 * time.Minute); err != nil {
			d.t.Fatal(err)
		}
		d.idle()
	}
	t.Run("while he reads", func(t *testing.T) {
		var err error
		d, id := forced(t, func(d *courtDayTest, _ llm.Request) (llm.Response, error) {
			err = d.r.CallOff()
			return llm.Response{}, errors.New("the call was ended")
		}, summon(), rules())
		sit(d)
		d.wantSeen("call -, room -")
		if err != nil || len(d.requests) != 1 || d.courtCase(id).Status != sim.CourtCaseStatusPending {
			t.Errorf("%v, %d calls, %s", err, len(d.requests), d.courtCase(id).Status)
		}
	})
	t.Run("a call of the model that hangs is ended", func(t *testing.T) {
		d, id := forced(t)
		begun := make(chan struct{}, 10)
		d.r.client = hangingClient(begun)
		if _, err := d.r.SitLive(10 * time.Minute); err != nil {
			t.Fatal(err)
		}
		<-begun
		if err := d.r.CallOff(); err != nil {
			t.Fatal(err)
		}
		d.idle()
		if d.courtCase(id).Status != sim.CourtCaseStatusPending {
			t.Error("ruled")
		}
	})
	t.Run("while the village waits", func(t *testing.T) {
		d, id := forced(t, summon("Josiah Thorne"), rules())
		d.at["15:05"] = func() {
			if err := d.r.CallOff(); err != nil {
				t.Error(err)
			}
			if err := d.r.CallOff(); !errors.Is(err, ErrNotPreparing) {
				t.Errorf("called off twice: %v", err)
			}
		}
		sit(d)
		d.wantSeen("call 15:00-15:05, room -")
		if d.courtCase(id).Status != sim.CourtCaseStatusPending {
			t.Error("ruled")
		}
		// And the next one can be held.
		d.script = []answer{summon(), rules()}
		sit(d)
		if d.courtCase(id).Status != sim.CourtCaseStatusRuled {
			t.Error("the next court does not rule")
		}
	})
	t.Run("when he is there, and when there is none", func(t *testing.T) {
		var in error
		d, _ := forced(t, summon(), func(d *courtDayTest, r llm.Request) (llm.Response, error) {
			in = d.r.CallOff()
			return rules()(d, r)
		})
		if err := d.r.CallOff(); !errors.Is(err, ErrNotPreparing) {
			t.Errorf("with no court: %v", err)
		}
		sit(d)
		if !errors.Is(in, ErrInRoom) || len(d.said) != 3 {
			t.Errorf("%v, said %q", in, d.said)
		}
		if err := d.r.CallOff(); !errors.Is(err, ErrNotPreparing) {
			t.Errorf("after it: %v", err)
		}
	})
}

// The refusals he can correct, with nothing said aloud.
func TestHearingRefusals(t *testing.T) {
	d, _ := oneMatter(t, nil,
		says("The court is open."),
		callsOn("", "Well?"),
		callsOn("Lewis Walker", "Well?"),
		callsOn("Josiah Thorne", " "),
		callsOn("Josiah Thorne", strings.Repeat("long ", 250)),
		says(strings.Repeat("long ", 500)),
		says(" "),
		rules())
	d.wantSaid("The court is open.", complaint, rulingWords, lastWords)
	d.wantTold("[refused] Name the person you call on", `[refused] Nobody called "Lewis Walker" is in the room.`, "[refused] There are no words to say.",
		"[refused] A line can be at most 1000 characters", "say at most 2000 at once")
}
