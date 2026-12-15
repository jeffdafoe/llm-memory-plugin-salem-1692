package sim

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// court_floor_internal_test.go — LLM-1329, the open floor in the world: who gets it and
// when, what a player can do with it, and the cases that are opened from it. The rows are
// those of the walk table on the ticket.

// newFloorTest is a court at five minutes past its sitting, in the Meeting House with
// Gideon, Elizabeth and John, a moment after the ruling on the case of the day.
func newFloorTest(t *testing.T) *courtTest {
	t.Helper()
	c := newCourtTest(t)
	c.w.Settings.Location, c.w.Settings.CourtSittingTime, c.w.Settings.CourtLive = time.UTC, "17:00", true
	c.w.Settings.CourtFloor = true
	c.w.CourtCases = map[CourtCaseID]*CourtCase{}
	for _, a := range c.w.Actors {
		a.Coins = 20
	}
	filed := mustCourt(t, c.w, FileCourtCase("gideon", []string{"Anne Walker"}, "The bread was taken.", c.now.Add(-3*time.Hour), true)).(CourtFileResult)
	c.w.courtRoom.Until, c.w.courtRoom.Cases = c.now.Add(45*time.Minute), []CourtCaseID{filed.Case.ID}
	c.rule(filed.Case.ID, CourtRuling{Result: CourtResultNoCase, Words: "No bread was taken. There is no case."})
	return c
}

// rule gives a ruling in the room, and lets the room read it.
func (c *courtTest) rule(id CourtCaseID, r CourtRuling) CourtRulingApplied {
	c.t.Helper()
	applied := mustCourt(c.t, c.w, RuleInCourt(c.w.courtRoom.Since, id, r, c.now)).(CourtRulingApplied)
	c.pass(time.Minute)
	clearWarrants(c.w)
	return applied
}

func (c *courtTest) floor() CourtAsked {
	c.t.Helper()
	return c.ask(CourtAsk{Text: "Who would speak to me?", Floor: true})
}

// open opens a case as the Magistrate does.
func (c *courtTest) open(q CourtFloorCase) (CourtCaseOpened, error) {
	if q.Since = c.w.courtRoom.Since; q.Limit == 0 {
		q.Limit = DefaultCourtFloorCases
	}
	res, err := OpenCourtCase(q, c.now).Fn(c.w)
	opened, _ := res.(CourtCaseOpened)
	return opened, err
}

func (c *courtTest) mustOpen(q CourtFloorCase) *CourtCase {
	c.t.Helper()
	opened, err := c.open(q)
	if err != nil {
		c.t.Fatalf("open a case: %v", err)
	}
	return c.w.CourtCases[opened.Case.ID]
}

// news collects what players are told privately, as "id: text".
func (c *courtTest) news() *[]string {
	var out []string
	c.w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if n, ok := e.(*CourtNewsNarrated); ok {
			out = append(out, string(n.ActorID)+": "+n.Text)
		}
	}))
	return &out
}

// --- who has the floor -------------------------------------------------------

// The villagers get it one after the other, until one has something. He goes on, and each
// has it once.
func TestCourtFloorGoesRound(t *testing.T) {
	c := newFloorTest(t)
	asked := c.floor()
	if !c.w.courtRoom.floorOpen() || !mustCourt(t, c.w, CourtRoom(c.now)).(CourtRoomView).Floor {
		t.Error("the floor is not open")
	}
	c.passes("gideon")
	c.answers("elizabeth", "Josiah owes me for a cheese.")
	c.want(asked, "enough: Constable Gideon Marsh passed; Elizabeth Ellis answered Josiah owes me for a cheese. | not asked: John Ellis")
	if got := warranted(c.w); got != "" {
		t.Errorf("%s get a turn before he has answered", got)
	}
	// A question to one person in between is no turn with the floor.
	c.pass(10 * time.Second)
	back := c.callOn("Elizabeth Ellis")
	c.answers("elizabeth", "On Monday.")
	c.want(back, "done: Elizabeth Ellis answered On Monday.")

	c.pass(10 * time.Second)
	asked = c.floor()
	c.passes("john")
	c.want(asked, "done: John Ellis passed")
	c.nothingLeft()

	if _, err := AskInCourt(CourtAsk{Text: "Anybody else?", Floor: true}, c.now).Fn(c.w); !errors.Is(err, ErrCourtFloorHeard) {
		t.Errorf("when everybody has had it: %v", err)
	}
	if l := c.w.courtRoom.Testimony.Lines; l[len(l)-1].Text == "Anybody else?" {
		t.Error("the refused question was said aloud")
	}
	// Somebody who comes in later has it too.
	setActorInsideStructure(c.w, c.w.Actors["anne"], meetingHouseID)
	asked = c.floor()
	c.passes("anne")
	c.want(asked, "done: Anne Walker passed")
}

// The floor waits for the ruling, and the first round of an empty room is over at once.
func TestCourtFloorOpens(t *testing.T) {
	t.Run("not before the ruling", func(t *testing.T) {
		c := newCourtTest(t)
		if _, err := AskInCourt(CourtAsk{Text: "Who would speak?", Floor: true}, c.now).Fn(c.w); !errors.Is(err, ErrCourtNotRuled) {
			t.Errorf("before the ruling: %v", err)
		}
		if c.w.courtRoom.Floor != nil || len(c.w.courtRoom.Testimony.Lines) != 0 {
			t.Error("something has happened all the same")
		}
	})
	t.Run("nobody is there", func(t *testing.T) {
		c := newFloorTest(t)
		for _, id := range []ActorID{"gideon", "elizabeth", "john"} {
			until := c.now.Add(time.Hour)
			c.w.Actors[id].State, c.w.Actors[id].SleepingUntil = StateSleeping, &until
		}
		c.want(c.floor(), "done: ")
	})
	t.Run("a villager goes to sleep, walks out, loses the turn", func(t *testing.T) {
		c := newFloorTest(t)
		until := c.now.Add(time.Hour)
		asked := c.floor()
		c.w.Actors["elizabeth"].State, c.w.Actors["elizabeth"].SleepingUntil = StateSleeping, &until
		c.w.Actors["john"].MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("tavern")}
		c.pass(CourtVillagerWait + 2*time.Second) // Gideon's turn never begins
		c.want(asked, "done: Constable Gideon Marsh silent; Elizabeth Ellis asleep; John Ellis left")
		if _, err := AskInCourt(CourtAsk{Text: "Anybody else?", Floor: true}, c.now).Fn(c.w); !errors.Is(err, ErrCourtFloorHeard) {
			t.Errorf("they are asked again: %v", err)
		}
	})
}

// What a villager's prompt is made from: the floor, and nothing of the matter before it.
func TestCourtFloorInThePrompt(t *testing.T) {
	c := newFloorTest(t)
	c.floor()
	q := c.turn("gideon")
	if !q.Floor || !q.ToRoom || q.Ruled || len(q.Dealings) != 0 || len(q.Testimony) != 1 || q.Testimony[0].Text != "Who would speak to me?" {
		t.Errorf("the floor: %+v", q)
	}
	c.w.republish()
	if a := c.w.Published().Actors["john"]; !a.AtCourt || !a.CourtRuled || !a.CourtFloor {
		t.Errorf("who waits for it: at court %v, ruled %v, floor %v", a.AtCourt, a.CourtRuled, a.CourtFloor)
	}
	c.says("gideon", "The pump is broken.", "")
	c.end("gideon", TickStatusSuccess)
	c.pass(10 * time.Second)
	// He asks back: that is a question about something they said, not their word on a ruling.
	c.callOn("Gideon Marsh")
	if q = c.turn("gideon"); q.Floor || q.Ruled || q.ToRoom || len(q.Testimony) != 3 {
		t.Errorf("asked back: %+v", q)
	}
}

// --- players -----------------------------------------------------------------

func TestCourtFloorPlayers(t *testing.T) {
	t.Run("a player speaks, and he can answer at once", func(t *testing.T) {
		c := newFloorTest(t)
		c.player("wendy", "Wendy")
		c.pass(2 * time.Second)
		asked := c.floor()
		c.turn("gideon")
		c.says("wendy", "Josiah sold me a bad shovel.", "")
		c.end("gideon", TickStatusDone)
		c.pass(courtPlayerPause + 2*time.Second)
		c.want(asked, "enough: Constable Gideon Marsh passed; Wendy answered Josiah sold me a bad shovel. | not asked: Elizabeth Ellis, John Ellis")
		// What the player says from now on reaches him, and stops nobody's turn.
		asked = c.floor()
		c.says("wendy", "And another thing!", "")
		c.passes("elizabeth")
		c.says("wendy", "And one more!", "")
		c.passes("john")
		c.want(asked, "done: Elizabeth Ellis passed; John Ellis passed")
		lines := c.w.courtRoom.Testimony.Lines
		if last := lines[len(lines)-1]; last.Text != "And one more!" || last.Asked {
			t.Errorf("the record ends with %+v", last)
		}
	})
	t.Run("a player who speaks on and on", func(t *testing.T) {
		c := newFloorTest(t)
		c.player("wendy", "Wendy")
		c.pass(2 * time.Second)
		asked, began := c.floor(), c.now
		c.w.Actors["gideon"].Warrants = nil
		for c.now.Sub(began) < 2*time.Minute {
			c.says("wendy", "Hear me!", "")
			c.pass(4 * time.Second)
			if r := over(asked); r != nil {
				if held := c.now.Sub(began); held > CourtRoomPlayerWait+6*time.Second || r.End != CourtEndEnough {
					t.Errorf("over after %v: %s", held, outcome(r))
				}
				return
			}
		}
		t.Error("the player keeps the floor")
	})
	t.Run("a silent player has a minute from the opening", func(t *testing.T) {
		c := newFloorTest(t)
		c.player("wendy", "Wendy")
		c.pass(2 * time.Second)
		opened := c.now
		asked := c.floor()
		c.passes("gideon")
		c.answers("elizabeth", "The bridge is rotten.")
		c.want(asked, "enough: Constable Gideon Marsh passed; Elizabeth Ellis answered The bridge is rotten. | not asked: John Ellis, Wendy")
		c.pass(10 * time.Second)
		asked = c.floor()
		c.passes("john")
		c.pass(opened.Add(CourtRoomPlayerWait - 2*time.Second).Sub(c.now))
		c.want(asked, "stands")
		c.pass(4 * time.Second)
		c.want(asked, "done: John Ellis passed; Wendy silent")
		if _, err := AskInCourt(CourtAsk{Text: "Anybody else?", Floor: true}, c.now).Fn(c.w); !errors.Is(err, ErrCourtFloorHeard) {
			t.Errorf("asked again: %v", err)
		}
	})
	t.Run("they are told that it is open, once", func(t *testing.T) {
		c := newFloorTest(t)
		news := c.news()
		c.player("wendy", "Wendy")
		c.pass(4 * time.Second)
		if len(*news) != 0 {
			t.Errorf("told before it opens: %q", *news)
		}
		c.floor()
		c.pass(10 * time.Second)
		c.player("jeff", "Jefferey")
		c.pass(10 * time.Second)
		if want := []string{"wendy: " + courtFloorText, "jeff: " + courtFloorText}; !slices.Equal(*news, want) {
			t.Errorf("told: %q", *news)
		}
	})
}

// --- cases -------------------------------------------------------------------

// A matter that he hears at once: it is before the court from then on, a ruling on it
// counts like any other, and then the floor goes on.
func TestOpenCourtCaseNow(t *testing.T) {
	c := newFloorTest(t)
	c.answersFloor("Josiah has my cheese.")
	boards := CourtNoticeLines(c.w, c.now)
	before := c.w.courtRoom.Testimony.Last
	made := c.mustOpen(CourtFloorCase{BroughtBy: "Elizabeth Ellis", Parties: []string{"John Ellis"}, Complaint: "John had a cheese and never paid.", HearNow: true})

	if !made.FromFloor || made.Seeded || made.FiledByID != "elizabeth" || made.Status != CourtCaseStatusPending || joinCourtNames(courtPartyNames(made.Parties)) != "Elizabeth Ellis and John Ellis" {
		t.Fatalf("the case: %+v", made)
	}
	room := c.w.courtRoom
	if room.Ruled || room.floorOpen() || len(room.Testimony.Lines) != 0 || room.Testimony.Last != before || !slices.Contains(room.Cases, made.ID) {
		t.Errorf("the court: ruled %v, floor %v, %d lines, cases %v", room.Ruled, room.floorOpen(), len(room.Testimony.Lines), room.Cases)
	}
	// It is heard now, so no notice says that it will be heard.
	if got := CourtNoticeLines(c.w, c.now); !slices.Equal(got, boards) {
		t.Errorf("the boards: %q", got)
	}
	if docket, _, _ := courtDocketForSnapshot(c.w, c.now); len(docket) != 0 {
		t.Errorf("the docket: %+v", docket)
	}
	if _, err := AskInCourt(CourtAsk{Text: "Who else?", Floor: true}, c.now).Fn(c.w); !errors.Is(err, ErrCourtNotRuled) {
		t.Errorf("the floor in the middle of it: %v", err)
	}
	if _, err := c.open(CourtFloorCase{BroughtBy: "John Ellis", Parties: []string{"Anne Walker"}, Complaint: "x", HearNow: true}); !errors.Is(err, ErrCourtNotRuled) {
		t.Errorf("another case in the middle of it: %v", err)
	}
	c.callOn("John Ellis")
	if q := c.turn("john"); q.Ruled || q.Floor {
		t.Errorf("John is asked for his word on a ruling: %+v", q)
	}
	c.says("john", "I forgot.", "")
	c.end("john", TickStatusSuccess)

	c.pass(10 * time.Second)
	pay := CourtRuling{Result: CourtResultPay, Payer: "John Ellis", Payee: "Elizabeth Ellis", Amount: 5, Words: "John Ellis shall pay five coins."}
	c.rule(made.ID, pay)
	if made.Status != CourtCaseStatusRuled || !made.InPerson || c.w.Actors["john"].Coins != 15 || c.w.Actors["elizabeth"].Coins != 25 {
		t.Errorf("the ruling: %+v, %d and %d coins", made, c.w.Actors["john"].Coins, c.w.Actors["elizabeth"].Coins)
	}
	if _, err := RuleInCourt(room.Since, made.ID, pay, c.now).Fn(c.w); err == nil || c.w.Actors["john"].Coins != 15 {
		t.Errorf("ruled on twice: %v, John has %d", err, c.w.Actors["john"].Coins)
	}
	// Elizabeth brought it, in every text that says so.
	for id, want := range map[ActorID]string{
		"elizabeth": "At the Meeting House you heard the Magistrate rule on the matter you brought before him (\"John had a cheese and never paid.\")",
		"john":      "At the Meeting House you heard the Magistrate rule on the matter Elizabeth Ellis brought before him (",
	} {
		if !slices.ContainsFunc(c.w.ActionLog, func(e ActionLogEntry) bool {
			return e.ActorID == id && e.ActionType == ActionTypeRuled && strings.HasPrefix(e.Text, want)
		}) {
			t.Errorf("%s does not remember it as %q", id, want)
		}
	}
	// And the floor goes on with who had it not yet.
	asked := c.floor()
	c.passes("john")
	c.want(asked, "done: John Ellis passed")
}

// answersFloor opens the floor, and Elizabeth brings something.
func (c *courtTest) answersFloor(words string) {
	c.t.Helper()
	c.floor()
	c.passes("gideon")
	c.answers("elizabeth", words)
	c.pass(10 * time.Second)
}

// A matter for the next court is an ordinary case on the docket.
func TestOpenCourtCaseForTheNextCourt(t *testing.T) {
	c := newFloorTest(t)
	news := c.news()
	c.player("wendy", "Wendy")
	c.pass(2 * time.Second)
	c.w.Actors["jeff"] = &Actor{ID: "jeff", DisplayName: "Jefferey", Kind: KindPC} // not in the village now
	c.answersFloor("Jefferey has my cheese.")
	*news = nil
	opened, err := c.open(CourtFloorCase{BroughtBy: "Elizabeth Ellis", Parties: []string{"Jefferey", "Elizabeth Ellis", "Wendy"}, Complaint: "Jefferey had a cheese and never paid."})
	if err != nil || opened.When != "tomorrow at 5 o'clock in the afternoon" {
		t.Fatalf("%+v, %v", opened, err)
	}
	if room := c.w.courtRoom; !room.Ruled || !room.floorOpen() || slices.Contains(room.Cases, opened.Case.ID) {
		t.Errorf("the floor does not go on: ruled %v, floor %v", room.Ruled, room.floorOpen())
	}
	// Wendy is in the room and hears it there. Jefferey is told.
	want := `jeff: Elizabeth Ellis brought a matter before the Magistrate that concerns you and Wendy: "Jefferey had a cheese and never paid." He hears it tomorrow at 5 o'clock in the afternoon at the Meeting House. His ruling will end it.`
	if !slices.Equal(*news, []string{want}) {
		t.Errorf("told: %q", *news)
	}
	if got := strings.Join(CourtNoticeLines(c.w, c.now), "\n"); !strings.Contains(got, "to hear a matter concerning Jefferey, Elizabeth Ellis and Wendy. All are welcome.") {
		t.Errorf("the boards: %s", got)
	}
	// He comes again for it on the next day, and the day after the player has left.
	next := c.now.Add(24 * time.Hour)
	if day := dueDay(t, c.w, time.Date(next.Year(), next.Month(), next.Day(), 16, 45, 0, 0, time.UTC)); day == nil || len(day.Cases) != 1 || !day.Cases[0].FromFloor {
		t.Errorf("the next court: %+v", day)
	}
	if cases := mustCourt(t, c.w, CourtCasesToHear(c.now.Add(2*time.Hour), false)).([]*CourtCase); len(cases) != 0 {
		t.Error("it is heard in silence on the same day")
	}
	// And it is not one of the constable's two.
	if n := courtCasesFiledToday(c.w, "elizabeth", c.now); n != 0 {
		t.Errorf("%d cases count for Elizabeth", n)
	}
}

// What the engine does not take, with the reason and with nothing changed.
func TestOpenCourtCaseRefusals(t *testing.T) {
	good := CourtFloorCase{BroughtBy: "Elizabeth Ellis", Parties: []string{"John Ellis"}, Complaint: "A cheese was not paid."}
	for _, tc := range []struct {
		name   string
		change func(c *courtTest, q *CourtFloorCase)
		want   string
	}{
		{"nobody of that name brought it", func(_ *courtTest, q *CourtFloorCase) { q.BroughtBy = "Goody Nobody" }, "no villager named"},
		{"a complaint about the Magistrate", func(_ *courtTest, q *CourtFloorCase) { q.Parties = []string{"Magistrate"} }, "no villager named"},
		{"no words", func(_ *courtTest, q *CourtFloorCase) { q.Complaint = " " }, "cannot be empty"},
		{"too many words", func(_ *courtTest, q *CourtFloorCase) { q.Complaint = strings.Repeat("long ", 200) }, "too long"},
		{"no parties", func(_ *courtTest, q *CourtFloorCase) { q.Parties = nil }, "name the villagers"},
		{"a traveler", func(c *courtTest, q *CourtFloorCase) {
			addCourtActor(c.w, &Actor{ID: "vstr-0a1b2c3d", DisplayName: "Roger Standish", Kind: KindNPCShared, VisitorState: &VisitorState{}}, true)
			q.BroughtBy = "Roger Standish"
		}, "no villager named"},
		{"the same matter from the other side", func(c *courtTest, _ *CourtFloorCase) {
			c.mustOpen(CourtFloorCase{BroughtBy: "John Ellis", Parties: []string{"Elizabeth Ellis"}, Complaint: "She says that I owe her."})
		}, "a matter between the same people is open already, brought by John Ellis"},
		{"the same matter from a witness", func(c *courtTest, _ *CourtFloorCase) {
			c.mustOpen(CourtFloorCase{BroughtBy: "Anne Walker", Parties: []string{"Elizabeth Ellis", "John Ellis"}, Complaint: "I saw it."})
		}, "a matter between the same people is open already, brought by Anne Walker"},
		{"the constable has brought it for tomorrow", func(c *courtTest, _ *CourtFloorCase) {
			mustCourt(c.t, c.w, FileCourtCase("gideon", []string{"John Ellis", "Elizabeth Ellis"}, "A cheese.", c.now, false))
		}, "brought by Constable Gideon Marsh"},
		{"too many", func(c *courtTest, _ *CourtFloorCase) {
			c.mustOpen(CourtFloorCase{BroughtBy: "Anne Walker", Parties: []string{"John Ellis"}, Complaint: "One."})
			c.mustOpen(CourtFloorCase{BroughtBy: "Anne Walker", Parties: []string{"Gideon Marsh"}, Complaint: "Two."})
		}, "this court has opened 2 new matters already"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newFloorTest(t)
			q := good
			tc.change(c, &q)
			cases, opened := len(c.w.CourtCases), c.w.courtRoom.Opened
			_, err := c.open(q)
			var told ModelFacingError
			if !errors.As(err, &told) || !strings.Contains(told.Msg, tc.want) {
				t.Errorf("refused with %v", err)
			}
			if len(c.w.CourtCases) != cases || c.w.courtRoom.Opened != opened || !c.w.courtRoom.Ruled {
				t.Error("something has changed")
			}
		})
	}
	t.Run("another court, or none", func(t *testing.T) {
		c := newFloorTest(t)
		if _, err := OpenCourtCase(CourtFloorCase{Since: c.now, BroughtBy: "Elizabeth Ellis", Parties: []string{"John Ellis"}, Complaint: "x", Limit: 2}, c.now).Fn(c.w); !errors.Is(err, ErrCourtNotSitting) {
			t.Errorf("another court: %v", err)
		}
		c.now = c.w.courtRoom.Until
		if _, err := c.open(good); !errors.Is(err, ErrCourtNotSitting) {
			t.Errorf("after the limit: %v", err)
		}
	})
	// The same two people can have another matter when the first has its ruling.
	t.Run("after the ruling on the first", func(t *testing.T) {
		c := newFloorTest(t)
		q := good
		q.HearNow = true
		first := c.mustOpen(q)
		c.rule(first.ID, CourtRuling{Result: CourtResultNoCase, Words: "No cheese."})
		q.Complaint = "And he broke my fence."
		c.mustOpen(q)
	})
}

// The constable can bring something on the floor like anybody, and it does not take one of
// his two matters of the day.
func TestFloorCaseOfTheConstable(t *testing.T) {
	c := newFloorTest(t)
	made := c.mustOpen(CourtFloorCase{BroughtBy: "Gideon Marsh", Parties: []string{"John Ellis"}, Complaint: "The fence is down."})
	if made.FiledByID != "gideon" || courtCasesFiledToday(c.w, "gideon", c.now) != 0 {
		t.Errorf("%+v, %d count", made, courtCasesFiledToday(c.w, "gideon", c.now))
	}
	if _, today, _ := courtDocketForSnapshot(c.w, c.now); today["gideon"] != 0 {
		t.Errorf("his prompt counts %d", today["gideon"])
	}
	// A complaint about him goes to nobody else first.
	about := c.mustOpen(CourtFloorCase{BroughtBy: "Elizabeth Ellis", Parties: []string{"Gideon Marsh"}, Complaint: "He looks away."})
	if about.PartyName("gideon") == "" || about.FiledByID != "elizabeth" {
		t.Errorf("%+v", about)
	}
}

// The limit in the middle of a matter from the floor: the court closes, and the matter is
// open and on the docket for the next court.
func TestFloorCaseAtTheLimit(t *testing.T) {
	c := newFloorTest(t)
	said := hisLines(c.w)
	made := c.mustOpen(CourtFloorCase{BroughtBy: "Elizabeth Ellis", Parties: []string{"John Ellis"}, Complaint: "A cheese was not paid.", HearNow: true})
	c.pass(50 * time.Minute)
	if c.w.courtRoom != nil || len(*said) == 0 || !strings.HasSuffix((*said)[len(*said)-1], courtStaysOpen) {
		t.Errorf("his last words: %q", *said)
	}
	docket, _, _ := courtDocketForSnapshot(c.w, c.now)
	if len(docket) != 1 || docket[0].Case.ID != made.ID || docket[0].Hearing != CourtHearingTomorrow {
		t.Errorf("the docket: %+v", docket)
	}
}

// --- what a player is told of a ruling ----------------------------------------

func TestCourtRulingAgainstAPlayer(t *testing.T) {
	pay := CourtRuling{Result: CourtResultPay, Payer: "Wendy", Payee: "Elizabeth Ellis", Amount: 30, Words: "Wendy shall pay thirty coins."}
	setUp := func(t *testing.T, coins int) (*courtTest, *CourtCase, *[]string) {
		c := newFloorTest(t)
		c.player("wendy", "Wendy").Coins = coins
		c.pass(2 * time.Second)
		news := c.news()
		return c, c.mustOpen(CourtFloorCase{BroughtBy: "Elizabeth Ellis", Parties: []string{"Wendy"}, Complaint: "She never paid.", HearNow: true}), news
	}
	for _, tc := range []struct {
		name  string
		coins int
		paid  int
		told  string
		board string
	}{
		{"in the room, with enough", 43, 30, "By his order you handed Elizabeth Ellis 30 coins.", "He ordered Wendy to hand Elizabeth Ellis 30 coins. The matter is closed."},
		{"in the room, with too little", 7, 7, "By his order you were to hand Elizabeth Ellis 30 coins; you had only 7 coins, and those were handed over. The court asks no more.",
			"He ordered Wendy to hand Elizabeth Ellis 30 coins. Only 7 coins could be handed over, and the court asks no more. The matter is closed."},
		{"in the room, with nothing", 0, 0, "By his order you were to hand Elizabeth Ellis 30 coins, but you had no coin to hand over, and the court asks no more.",
			"He ordered Wendy to hand Elizabeth Ellis 30 coins. There was no coin to hand over, and the court asks no more. The matter is closed."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, made, news := setUp(t, tc.coins)
			c.rule(made.ID, pay)
			if c.w.Actors["wendy"].Coins != tc.coins-tc.paid || c.w.Actors["elizabeth"].Coins != 20+tc.paid || made.AmountPaid != tc.paid {
				t.Errorf("%d and %d coins, paid %d", c.w.Actors["wendy"].Coins, c.w.Actors["elizabeth"].Coins, made.AmountPaid)
			}
			if !slices.Equal(*news, []string{"wendy: " + tc.told}) {
				t.Errorf("told: %q", *news)
			}
			if got := CourtNoticeLines(c.w, c.now); !slices.Contains(got, tc.board) {
				t.Errorf("the boards: %q", got)
			}
		})
	}
	t.Run("not in the village", func(t *testing.T) {
		c, made, news := setUp(t, 7)
		gone := c.now.Add(-time.Hour)
		c.w.Actors["wendy"].LastPCSeenAt = &gone
		c.rule(made.ID, pay)
		if c.w.Actors["wendy"].Coins != 0 || made.AmountPaid != 7 {
			t.Errorf("%d coins left, paid %d", c.w.Actors["wendy"].Coins, made.AmountPaid)
		}
		if len(*news) != 1 || !strings.HasPrefix((*news)[0], "wendy: Word has come from the Magistrate on the matter Elizabeth Ellis brought before him (\"She never paid.\"): \"Wendy shall pay thirty coins.\" By his order you were to hand") {
			t.Errorf("told: %q", *news)
		}
	})
	t.Run("paid to a player who brought it", func(t *testing.T) {
		c := newFloorTest(t)
		c.player("wendy", "Wendy")
		c.pass(2 * time.Second)
		made := c.mustOpen(CourtFloorCase{BroughtBy: "Wendy", Parties: []string{"John Ellis"}, Complaint: "The shovel broke.", HearNow: true})
		news := c.news()
		c.rule(made.ID, CourtRuling{Result: CourtResultPay, Payer: "John Ellis", Payee: "Wendy", Amount: 9, Words: "John Ellis shall pay nine coins."})
		if c.w.Actors["wendy"].Coins != 9 || !slices.Equal(*news, []string{"wendy: By his order John Ellis handed you 9 coins."}) {
			t.Errorf("%d coins, told %q", c.w.Actors["wendy"].Coins, *news)
		}
		if got := CourtRulingStandingLine(made, "john", "15 December", true); !strings.HasPrefix(got, "On 15 December the Magistrate ruled on the matter Wendy brought before him (") {
			t.Errorf("the standing line: %q", got)
		}
	})
}

// --- texts -------------------------------------------------------------------

func TestCourtSetDownLine(t *testing.T) {
	own := &CourtCase{FiledByID: "liz", FiledByName: "Elizabeth Ellis", Complaint: "A cheese.", FromFloor: true,
		Parties: []CourtParty{{ActorID: "liz", Name: "Elizabeth Ellis"}, {ActorID: "john", Name: "John Ellis"}}}
	witness := &CourtCase{FiledByID: "anne", FiledByName: "Anne Walker", Complaint: "A cheese.", FromFloor: true, Parties: own.Parties}
	for _, tc := range []struct {
		c       *CourtCase
		who     ActorID
		hearing CourtHearing
		live    bool
		want    string
	}{
		{own, "liz", CourtHearingTomorrow, true, `You brought a matter before the Magistrate, concerning John Ellis: "A cheese." He hears it tomorrow at noon at the Meeting House. His ruling will end it.`},
		{own, "john", CourtHearingToday, true, `Elizabeth Ellis brought a matter before the Magistrate that concerns you: "A cheese." He hears it today at noon at the Meeting House. His ruling will end it.`},
		{witness, "john", CourtHearingAwaiting, true, `Anne Walker brought a matter before the Magistrate that concerns you and Elizabeth Ellis: "A cheese." He has not given the ruling on it yet. His ruling will end it.`},
		{witness, "anne", CourtHearingTomorrow, false, `You brought a matter before the magistrates in Salem Town, concerning Elizabeth Ellis and John Ellis: "A cheese." They hear it tomorrow at noon. Their ruling will end it.`},
	} {
		if got := CourtSetDownLine(tc.c, tc.who, tc.hearing, "noon", tc.live); got != tc.want {
			t.Errorf("%s, %s:\n %s\n want:\n %s", tc.who, tc.hearing, got, tc.want)
		}
	}
}

// The ticker tells players that they may bring something. The boards, which villagers read,
// do not.
func TestCourtFloorOnTheTicker(t *testing.T) {
	w, _ := courtDayWorld(t)
	fileCase(t, w, "gideon", []string{"John Ellis"}, courtClock(9, 0), false)
	fileCase(t, w, "gideon", []string{"Anne Walker"}, courtClock(9, 5), false)
	fileCase(t, w, "gideon", []string{"Elizabeth Ellis"}, courtClock(13, 0), true) // for the next day
	ticker := func(floor, live bool) []CourtTickerLine {
		snap := &Snapshot{CourtSittingTime: "12:00", CourtLive: live, CourtFloor: floor}
		snap.CourtDocket, _, _ = courtDocketForSnapshot(w, courtClock(9, 10))
		return CourtTickerLines(snap)
	}
	// Once for each day with a court.
	if got := ticker(true, true); !strings.HasSuffix(got[0].Text, "All are welcome."+courtFloorTickerText) || !strings.HasSuffix(got[1].Text, "All are welcome.") ||
		!strings.HasSuffix(got[2].Text, "All are welcome."+courtFloorTickerText) {
		t.Errorf("the ticker: %+v", got)
	}
	for _, got := range [][]CourtTickerLine{ticker(false, true), ticker(true, false)} {
		if strings.Contains(got[0].Text, courtFloorTickerText) {
			t.Errorf("with no floor: %+v", got)
		}
	}
	w.Settings.CourtFloor = true
	if got := strings.Join(CourtNoticeLines(w, courtClock(9, 10)), " "); strings.Contains(got, "bring him") {
		t.Errorf("the boards: %s", got)
	}
}
