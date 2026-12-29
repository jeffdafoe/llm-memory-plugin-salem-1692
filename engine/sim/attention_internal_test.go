package sim

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// attention_internal_test.go — LLM-1642: the lines, what a player has seen, and the letters.

var attentionNoon = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

// attentionWorld has two admins, a player, a guest whose row says admin, and a villager.
func attentionWorld() (*World, map[ActorID][]AttentionView) {
	pc := func(id ActorID, admin bool) *Actor {
		return &Actor{ID: id, DisplayName: string(id), Kind: KindPC, LoginUsername: string(id) + "-login", IsAdmin: admin}
	}
	w := &World{Actors: map[ActorID]*Actor{
		"jeff": pc("jeff", true), "ann": pc("ann", true), "bob": pc("bob", false), "guest": pc("guest", true),
		"hannah": {ID: "hannah", Kind: KindNPCShared, IsAdmin: true},
	}, AwayActors: map[ActorID]*Actor{"far": pc("far", true)}}
	w.Actors["guest"].Guest = &GuestMark{}
	told := map[ActorID][]AttentionView{}
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if c, ok := e.(*AttentionChanged); ok {
			told[c.ActorID] = append(told[c.ActorID], c.View)
		}
	}))
	return w, told
}

func requests(codes ...string) AttentionLine {
	return AttentionLine{Kind: AttentionJoinRequests, For: ToAdmins, Title: fmt.Sprintf("%d villages would like to join", len(codes)),
		Text: "Waits for your answer.", Items: codes, At: attentionNoon, Opens: AttentionTarget{What: "join_requests"}}
}

func viewOf(w *World, id ActorID) AttentionView {
	a := w.anyActor(id)
	return w.attentionNow().View(id, adminHere(a))
}

func do(t *testing.T, w *World, c Command) AttentionView {
	t.Helper()
	res, err := c.Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	return res.(AttentionView)
}

func newOf(v AttentionView, kind AttentionKind) []string {
	for _, l := range v.Lines {
		if l.Kind == kind {
			return l.New
		}
	}
	return nil
}

func TestAttention_ALineForAdminsComesAndGoesForAllOfThem(t *testing.T) {
	w, told := attentionWorld()
	w.SetAttention(requests("A", "B"), attentionNoon)
	for _, id := range []ActorID{"jeff", "ann"} {
		if v := viewOf(w, id); len(v.Lines) != 1 || !v.Lines[0].Waits || !reflect.DeepEqual(v.Lines[0].New, []string{"A", "B"}) || len(told[id]) != 1 {
			t.Errorf("%s: %+v, told %d times", id, v, len(told[id]))
		}
	}
	for _, id := range []ActorID{"bob", "guest"} {
		if v := viewOf(w, id); len(v.Lines) != 0 || len(told[id]) != 0 {
			t.Errorf("%s is no admin here and has %+v, told %d times", id, v, len(told[id]))
		}
	}
	if len(told["far"])+len(told["hannah"]) != 0 {
		t.Errorf("told somebody who is away, or a villager: %+v", told)
	}

	rev := w.attention.Rev
	w.SetAttention(requests("A", "B"), attentionNoon)
	if w.attention.Rev != rev || len(told["jeff"]) != 1 {
		t.Error("the same line again changed something")
	}
	w.Actors["bob"].IsAdmin = true
	if len(viewOf(w, "bob").Lines) != 1 {
		t.Error("a new admin does not see the line")
	}
	w.ClearAttention(AttentionJoinRequests, ToAdmins, attentionNoon)
	if len(viewOf(w, "jeff").Lines)+len(viewOf(w, "ann").Lines) != 0 || len(told["ann"]) != 2 {
		t.Error("the line is not gone for all")
	}
	w.ClearAttention(AttentionJoinRequests, ToAdmins, attentionNoon)
	if len(told["ann"]) != 2 {
		t.Error("told of a line that was not there")
	}
}

func TestAttention_SeenIsForEachPlayerAndThing(t *testing.T) {
	w, _ := attentionWorld()
	w.SetAttention(requests("A"), attentionNoon)
	w.SetAttention(requests("A", "B"), attentionNoon) // came while jeff had the list open
	v := do(t, w, MarkAttentionSeen("jeff", map[AttentionKind][]string{AttentionJoinRequests: {"A", "never", "A"}, "other": {"B"}}, attentionNoon))
	if got := newOf(v, AttentionJoinRequests); !reflect.DeepEqual(got, []string{"B"}) {
		t.Errorf("new for jeff: %v, want B", got)
	}
	if n := len(w.attention.Players["jeff"].Seen); n != 1 {
		t.Errorf("%d things remembered, want 1: an id that is on no line must not fill the table", n)
	}
	if got := newOf(viewOf(w, "ann"), AttentionJoinRequests); len(got) != 2 {
		t.Errorf("new for ann: %v, want both", got)
	}
	// The link drops, and the same requests come back.
	w.ClearAttention(AttentionJoinRequests, ToAdmins, attentionNoon.Add(time.Hour))
	if at := w.attention.Players["jeff"].Seen[0].At; !at.Equal(attentionNoon.Add(time.Hour)) {
		t.Errorf("A left its line an hour later, remembered as %v", at)
	}
	w.SetAttention(requests("A", "B"), attentionNoon.Add(2*time.Hour))
	if got := newOf(viewOf(w, "jeff"), AttentionJoinRequests); !reflect.DeepEqual(got, []string{"B"}) {
		t.Errorf("after a lost link, new for jeff: %v, want B", got)
	}
	rev := w.attention.Rev
	do(t, w, MarkAttentionSeen("jeff", map[AttentionKind][]string{AttentionJoinRequests: {"A"}}, attentionNoon))
	if w.attention.Rev != rev {
		t.Error("seen twice counts as a change")
	}
	if _, err := MarkAttentionSeen("hannah", nil, attentionNoon).Fn(w); err != ErrPCNotFound {
		t.Errorf("a villager: %v", err)
	}
}

// Two marks of one thing would stop every checkpoint: the database takes a row once.
func TestAttention_AThingIsMarkedOnce(t *testing.T) {
	w, _ := attentionWorld()
	w.SetAttention(requests("A", "B", "A"), attentionNoon)
	own := requests("A")
	own.For = ToPlayer("jeff")
	w.SetAttention(own, attentionNoon)
	v := do(t, w, MarkAttentionSeen("jeff", map[AttentionKind][]string{AttentionJoinRequests: {"A", "B"}}, attentionNoon))
	if len(v.Lines) != 2 || len(v.Lines[0].New)+len(v.Lines[1].New) != 0 {
		t.Errorf("view %+v", v)
	}
	if got := w.attention.Players["jeff"].Seen; len(got) != 2 {
		t.Errorf("marks %+v, want A and B once", got)
	}
}

func TestAttention_ManyThingsLeaveTheirLine(t *testing.T) {
	w, _ := attentionWorld()
	batch := func(n int) (codes []string) {
		for i := range maxAttentionItems {
			codes = append(codes, fmt.Sprint(n, "-", i))
		}
		return
	}
	for n := range 3 {
		at := attentionNoon.Add(time.Duration(n) * time.Hour)
		w.SetAttention(requests(batch(n)...), at)
		do(t, w, MarkAttentionSeen("jeff", map[AttentionKind][]string{AttentionJoinRequests: batch(n)}, at))
	}
	w.ClearAttention(AttentionJoinRequests, ToAdmins, attentionNoon.Add(4*time.Hour))
	seen := w.attention.Players["jeff"].Seen
	if len(seen) != maxSeenOffLine {
		t.Fatalf("%d remembered, want %d", len(seen), maxSeenOffLine)
	}
	if seen[0].Item != "2-0" {
		t.Errorf("the first is %v, want the last ones that left", seen[0])
	}
}

func TestAttention_WhatIsOnALineIsNeverForgotten(t *testing.T) {
	seen := []SeenItem{{Kind: AttentionJoinRequests, Item: "old but there", At: attentionNoon.Add(-time.Hour)}}
	for i := range maxSeenOffLine + 2 {
		seen = append(seen, SeenItem{Kind: AttentionJoinRequests, Item: fmt.Sprint(i), At: attentionNoon.Add(time.Duration(i) * time.Second)})
	}
	got := pruneSeen(seen, map[seenKey]bool{{AttentionJoinRequests, "old but there"}: true})
	if len(got) != maxSeenOffLine+1 || got[0].Item != "old but there" || got[1].Item != "2" {
		t.Errorf("%d left, beginning with %v and %v", len(got), got[0], got[1])
	}
}

func TestAttention_BadLinesAreLeftOut(t *testing.T) {
	w, told := attentionWorld()
	bad := map[string]func(*AttentionLine){
		"bad kind":      func(l *AttentionLine) { l.Kind = "a\x00" },
		"no kind":       func(l *AttentionLine) { l.Kind = "" },
		"the letters":   func(l *AttentionLine) { l.Kind = AttentionLetters },
		"for nobody":    func(l *AttentionLine) { l.For = AttentionFor{} },
		"no title":      func(l *AttentionLine) { l.Title = " \n" },
		"empty id":      func(l *AttentionLine) { l.Items = []string{""} },
		"long id":       func(l *AttentionLine) { l.Items = []string{strings.Repeat("x", maxAttentionItemLen+1)} },
		"zero byte":     func(l *AttentionLine) { l.Items = []string{"a\x00"} },
		"not even text": func(l *AttentionLine) { l.Items = []string{"\xff"} },
	}
	for name, spoil := range bad {
		l := requests("A")
		spoil(&l)
		w.SetAttention(l, attentionNoon)
		if len(w.attentionNow().Lines) != 0 || len(told) != 0 {
			t.Fatalf("%s: taken", name)
		}
	}
	l := requests("A")
	l.Title = "[b]Glou\u202ecester[/b]\nHarbour\u200b \x00\xff" + strings.Repeat("x", 100)
	w.SetAttention(l, attentionNoon)
	title := w.attention.Lines[0].Title
	if !strings.HasPrefix(title, "[b]Gloucester[/b] Harbour xxx") || utf8.RuneCountInString(title) != maxAttentionTitle || !strings.HasSuffix(title, "…") {
		t.Errorf("title %q", title)
	}
}

func TestAttention_NewestFirstAndLettersLast(t *testing.T) {
	w, _ := attentionWorld()
	w.SetAttention(requests("A"), attentionNoon)
	horse := AttentionLine{Kind: "horse", For: ToPlayer("jeff"), Title: "Your horse", Items: []string{"h1"}, At: attentionNoon.Add(time.Hour)}
	w.SetAttention(horse, attentionNoon)
	w.SendLetter("jeff", Letter{Kind: LetterRuling, Title: "T", Body: "B"}, attentionNoon.Add(2*time.Hour))
	var kinds []AttentionKind
	for _, l := range viewOf(w, "jeff").Lines {
		kinds = append(kinds, l.Kind)
	}
	if !reflect.DeepEqual(kinds, []AttentionKind{"horse", AttentionJoinRequests, AttentionLetters}) {
		t.Errorf("order %v", kinds)
	}
	if n := len(viewOf(w, "ann").Lines); n != 1 {
		t.Errorf("ann has %d lines, want only the requests", n)
	}
	w.ClearAttention("horse", ToPlayer("jeff"), attentionNoon)
	if n := len(viewOf(w, "jeff").Lines); n != 2 {
		t.Errorf("%d lines when the horse is fed, want 2", n)
	}
}

// The snapshot and the checkpoint hold the state without a copy.
func TestAttention_AnOldStateStaysAsItWas(t *testing.T) {
	w, _ := attentionWorld()
	w.SetAttention(requests("A", "B"), attentionNoon)
	for i := range 3 {
		w.SendLetter("jeff", Letter{Kind: LetterRuling, Title: fmt.Sprint("T", i), Body: "B"}, attentionNoon)
	}
	do(t, w, MarkAttentionSeen("jeff", map[AttentionKind][]string{AttentionJoinRequests: {"A"}}, attentionNoon))
	old := w.attention
	dump := func() string {
		s := fmt.Sprintf("%+v", old.Lines)
		for id, p := range old.Players {
			s += fmt.Sprintf(" %s %+v", id, *p)
		}
		return s
	}
	before := dump()

	first := old.Players["jeff"].Letters[0].ID
	do(t, w, KeepLetter("jeff", first, true))
	do(t, w, ReadLetters("jeff", []string{first}, attentionNoon))
	do(t, w, MarkAttentionSeen("jeff", map[AttentionKind][]string{AttentionJoinRequests: {"B"}, AttentionLetters: {old.Players["jeff"].Letters[1].ID}}, attentionNoon))
	w.SetAttention(requests("B"), attentionNoon.Add(time.Hour))
	w.ClearAttention(AttentionJoinRequests, ToAdmins, attentionNoon.Add(time.Hour))
	for range MaxLetters {
		w.SendLetter("jeff", Letter{Kind: LetterRuling, Title: "more", Body: "B"}, attentionNoon)
	}
	w.SendLetter("ann", Letter{Kind: LetterRuling, Title: "T", Body: "B"}, attentionNoon)
	if after := dump(); after != before {
		t.Errorf("the old state changed:\n%s\n%s", before, after)
	}
}

func TestLetters_WhoGetsThem(t *testing.T) {
	w, told := attentionWorld()
	l := Letter{Kind: LetterRuling, Title: "T", Body: "B"}
	for id, want := range map[ActorID]bool{"bob": true, "guest": true, "far": true, "hannah": false, "nobody": false} {
		if got := w.SendLetter(id, l, attentionNoon); got != want {
			t.Errorf("%s: sent %v, want %v", id, got, want)
		}
	}
	if len(told["bob"]) != 1 || len(told["guest"]) != 1 || len(told["far"]) != 0 || len(w.attention.Players["far"].Letters) != 1 {
		t.Errorf("told %+v", told)
	}
	for _, bad := range []Letter{{Kind: "a\x00", Title: "T", Body: "B"}, {Title: "T", Body: "B"}, {Kind: "k", Body: "B"}, {Kind: "k", Title: "T", Body: "\n "}} {
		if w.SendLetter("bob", bad, attentionNoon) {
			t.Errorf("sent %+v", bad)
		}
	}
	w.SendLetter("bob", Letter{Kind: "k", Title: "a\nb", Body: " one\u202e \x00\r\n\r\ntwo\xff " + strings.Repeat("x", 3000)}, attentionNoon)
	got := w.attention.Players["bob"].Letters[1]
	if got.Title != "a b" || !strings.HasPrefix(got.Body, "one\n\ntwo xxx") || utf8.RuneCountInString(got.Body) != maxLetterBody {
		t.Errorf("letter %q, %q", got.Title, got.Body[:20])
	}
}

func TestLetters_TheLineAndReading(t *testing.T) {
	w, told := attentionWorld()
	if n := len(viewOf(w, "bob").Lines); n != 0 {
		t.Fatalf("%d lines without a letter", n)
	}
	w.SendLetter("bob", Letter{Kind: LetterRuling, Title: "First", Body: "B"}, attentionNoon)
	line := viewOf(w, "bob").Lines[0]
	if line.Title != "You have a new letter" || line.Text != "First" || !line.Waits || len(line.New) != 1 || line.Opens.What != "letters" {
		t.Errorf("one letter: %+v", line)
	}
	w.SendLetter("bob", Letter{Kind: LetterRuling, Title: "Second", Body: "B"}, attentionNoon.Add(time.Hour))
	line = viewOf(w, "bob").Lines[0]
	if line.Title != "You have 2 new letters" || line.Text != "The newest: Second" || !line.At.Equal(attentionNoon.Add(time.Hour)) {
		t.Errorf("two letters: %+v", line)
	}
	// The list was opened: seen, and still not read.
	line = do(t, w, MarkAttentionSeen("bob", map[AttentionKind][]string{AttentionLetters: line.New}, attentionNoon)).Lines[0]
	if len(line.New) != 0 || !line.Waits || line.Title != "You have 2 new letters" {
		t.Errorf("seen: %+v", line)
	}
	second := w.attention.Players["bob"].Letters[1].ID
	line = do(t, w, ReadLetters("bob", []string{second, "letter-of-ann"}, attentionNoon)).Lines[0]
	if line.Title != "You have a new letter" || line.Text != "First" || len(line.New) != 0 {
		t.Errorf("one read: %+v", line)
	}
	if n := len(w.attention.Players["bob"].Seen); n != 1 {
		t.Errorf("%d letters remembered as seen, want only the unread one", n)
	}
	times := len(told["bob"])
	do(t, w, ReadLetters("bob", []string{second}, attentionNoon))
	if len(told["bob"]) != times {
		t.Error("read twice counts as a change")
	}
	line = do(t, w, ReadLetters("bob", []string{w.attention.Players["bob"].Letters[0].ID}, attentionNoon)).Lines[0]
	if line.Title != "Your letters" || line.Text != "None is new." || line.Waits || len(line.New) != 0 {
		t.Errorf("all read: %+v", line)
	}
}

func TestLetters_WhichOneMakesRoom(t *testing.T) {
	letters := func(spec string) (out []PlayerLetter) {
		for i, s := range strings.Fields(spec) {
			l := PlayerLetter{ID: fmt.Sprint(i), Kind: LetterKind(s[:1])}
			if strings.Contains(s, "r") {
				l.ReadAt = attentionNoon
			}
			l.Kept = strings.Contains(s, "k")
			out = append(out, l)
		}
		return out
	}
	for spec, want := range map[string]int{
		"A B Br Ar":    2, // the oldest read one
		"Arkk A Br":    2, // not a kept one
		"A B B":        1, // none read: the kind with the most
		"Ak A B B":     2,
		"B A A B":      0, // a tie: the kind with the oldest letter
		"Ak Bk C Ak A": 2,
	} {
		for range 20 { // a map has another order each time
			if got := letterToDrop(letters(spec)); got != want {
				t.Fatalf("%q: number %d goes, want %d", spec, got, want)
			}
		}
	}
}

func TestLetters_AFloodCannotPushOutTheRulingOrAKeptOne(t *testing.T) {
	w, _ := attentionWorld()
	w.SendLetter("bob", Letter{Kind: LetterRuling, Title: "ruling", Body: "B"}, attentionNoon)
	for i := range MaxKeptLetters {
		w.SendLetter("bob", Letter{Kind: LetterOrderLapsed, Title: fmt.Sprint("kept ", i), Body: "B"}, attentionNoon)
		letters := w.attention.Players["bob"].Letters
		do(t, w, KeepLetter("bob", letters[len(letters)-1].ID, true))
	}
	if _, err := KeepLetter("bob", w.attention.Players["bob"].Letters[0].ID, true).Fn(w); err != ErrTooManyKept {
		t.Errorf("one more than can be kept: %v", err)
	}
	for i := range 2 * MaxLetters {
		w.SendLetter("bob", Letter{Kind: LetterOrderLapsed, Title: fmt.Sprint("lapse ", i), Body: "B"}, attentionNoon)
	}
	letters := w.attention.Players["bob"].Letters
	if len(letters) != MaxLetters || keptLetters(letters) != MaxKeptLetters || letters[0].Title != "ruling" ||
		letters[len(letters)-1].Title != fmt.Sprint("lapse ", 2*MaxLetters-1) {
		t.Errorf("%d letters, %d kept, from %q to %q", len(letters), keptLetters(letters), letters[0].Title, letters[len(letters)-1].Title)
	}
	do(t, w, KeepLetter("bob", letters[1].ID, false))
	do(t, w, KeepLetter("bob", letters[0].ID, true))
	if _, err := KeepLetter("bob", "gone", true).Fn(w); err != ErrLetterGone {
		t.Errorf("a letter that is gone: %v", err)
	}
	if _, err := KeepLetter("ann", letters[0].ID, false).Fn(w); err != ErrLetterGone {
		t.Errorf("a letter of somebody else: %v", err)
	}
}

func TestLetters_ARulingForWhoDidNotHearIt(t *testing.T) {
	for _, heard := range []bool{false, true} {
		w, _ := courtWorld()
		w.Actors["wendy"].LoginUsername = "wendy"
		c := fileCase(t, w, "gideon", []string{"Wendy", "Josiah Thorne"}, courtMorning, false)
		r := CourtRuling{Result: CourtResultPay, Payer: "Wendy", Payee: "Josiah Thorne", Amount: 5, Words: "Pay him."}
		if heard {
			r.InPerson, r.HeardBy = true, map[ActorID]bool{"wendy": true}
		}
		if _, err := ApplyCourtRuling(c.ID, r, courtMorning.Add(4*time.Hour)).Fn(w); err != nil {
			t.Fatal(err)
		}
		var letters []PlayerLetter
		if p := w.attentionNow().Players["wendy"]; p != nil {
			letters = p.Letters
		}
		if heard {
			if len(letters) != 0 {
				t.Errorf("heard it in the room, and has %+v", letters)
			}
			continue
		}
		if len(letters) != 1 || letters[0].Kind != LetterRuling || letters[0].Title != "The magistrates have ruled in your case" ||
			letters[0].Body != CourtRulingNarration(w.CourtCases[c.ID], "wendy", false) || !strings.Contains(letters[0].Body, "you handed Josiah Thorne 5 coins") {
			t.Errorf("letters %+v", letters)
		}
		if len(w.attention.Players) != 1 {
			t.Errorf("%d people have letters, want only the player", len(w.attention.Players))
		}
	}
}
