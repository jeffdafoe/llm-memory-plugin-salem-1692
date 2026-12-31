package sim

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

var courtNoon = time.Date(2026, 12, 15, 17, 0, 0, 0, time.UTC)

// courtRoomWorld is the Meeting House with Constable Gideon Marsh at his post, Elizabeth
// Ellis and John Ellis on the benches, and Anne Walker out on the road. Nobody is in
// a conversation.
func courtRoomWorld(t *testing.T) (*World, *recordingActionLogSink) {
	t.Helper()
	w := lrWorld()
	w.Huddles = map[HuddleID]*Huddle{}
	w.Scenes = map[SceneID]*Scene{}
	w.outdoorActors = map[ActorID]struct{}{}
	w.actorsByStructure = map[StructureID]map[ActorID]struct{}{}
	w.actorsByHuddle = map[HuddleID]map[ActorID]struct{}{}
	w.Sprites = map[SpriteID]*Sprite{MagistrateSpriteID: {ID: MagistrateSpriteID}}
	sink := &recordingActionLogSink{}
	w.SetActionLogSink(sink)
	RegisterAcquaintanceSubscriber(w)
	placeInteriorShop(w, meetingHouseID)
	for _, a := range []*Actor{
		{ID: "gideon", DisplayName: "Constable Gideon Marsh", Kind: KindNPCStateful, WorkStructureID: meetingHouseID, Attributes: map[string][]byte{AttrConstable: nil}},
		{ID: "elizabeth", DisplayName: "Elizabeth Ellis", Kind: KindNPCShared},
		{ID: "john", DisplayName: "John Ellis", Kind: KindNPCStateful},
		{ID: "anne", DisplayName: "Anne Walker", Kind: KindNPCShared},
	} {
		addCourtActor(w, a, a.ID != "anne")
	}
	return w, sink
}

func addCourtActor(w *World, a *Actor, inside bool) *Actor {
	a.State = StateIdle
	w.Actors[a.ID] = a
	w.outdoorActors[a.ID] = struct{}{}
	if inside {
		setActorInsideStructure(w, a, meetingHouseID)
	}
	return a
}

func mustCourt(t *testing.T, w *World, cmd Command) any {
	t.Helper()
	out, err := cmd.Fn(w)
	if err != nil {
		t.Fatalf("court command: %v", err)
	}
	return out
}

func courtNames(people []CourtPerson) string {
	var out []string
	for _, p := range people {
		out = append(out, p.Name)
	}
	return strings.Join(out, ", ")
}

// clearWarrants forgets the turns people are waiting for; warranted lists who waits.
func clearWarrants(w *World) {
	for _, a := range w.Actors {
		a.Warrants, a.WarrantedSince, a.WarrantDueAt = nil, nil, nil
	}
}

func warranted(w *World) string {
	var out []string
	for id, a := range w.Actors {
		if len(a.Warrants) > 0 {
			out = append(out, string(id))
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func TestEnterCourt(t *testing.T) {
	w, _ := courtRoomWorld(t)
	var created *NPCCreated
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if c, ok := e.(*NPCCreated); ok {
			created = c
		}
	}))
	view := mustCourt(t, w, EnterCourt(courtNoon)).(CourtRoomView)

	a := w.Actors[MagistrateActorID]
	if a == nil || a.Kind != KindDecorative || a.DisplayName != "Magistrate" || a.LLMAgent != "" || a.Coins != 0 || a.WorkStructureID != "" || a.HomeStructureID != "" {
		t.Fatalf("the Magistrate = %+v", a)
	}
	place := roomlayout.For(string(meetingHouseID)).Court
	if place == nil || a.RoomSquare == nil || *a.RoomSquare != place.Square || a.InsideStructureID != meetingHouseID {
		t.Errorf("he stands at %v in %q, want %+v", a.RoomSquare, a.InsideStructureID, place)
	}
	if created == nil || created.ActorID != a.ID || created.InsideStructureID != meetingHouseID || created.RoomSquare == nil || *created.RoomSquare != place.Square || created.Sprite == nil {
		t.Errorf("the clients are told %+v, want him with his look, in the Meeting House, at his place", created)
	}
	if got := courtNames(view.People); !view.Sitting || got != "Constable Gideon Marsh, Elizabeth Ellis, John Ellis" {
		t.Errorf("in the room: %q (sitting %v)", got, view.Sitting)
	}
	if !view.People[0].Constable || view.People[1].Constable {
		t.Errorf("who is the constable: %+v", view.People)
	}
	// Everyone in one conversation, and nobody given a turn by it.
	for _, id := range []ActorID{"gideon", "elizabeth", "john"} {
		if h := w.Actors[id].CurrentHuddleID; h == "" || h != a.CurrentHuddleID {
			t.Errorf("%s is in conversation %q, want the court's %q", id, h, a.CurrentHuddleID)
		}
	}
	if got := warranted(w); got != "" {
		t.Errorf("turns for %s because he came in, want none", got)
	}
	if w.Actors["gideon"].RoomSquare == nil || *w.Actors["gideon"].RoomSquare != roomlayout.For(string(meetingHouseID)).Keeper.Square {
		t.Errorf("the constable stands at %v, want his own place", w.Actors["gideon"].RoomSquare)
	}
	// They know him only by his office.
	for id, b := range w.Actors {
		if _, knows := b.Acquaintances[MagistrateName]; knows {
			t.Errorf("%s made his acquaintance", id)
		}
	}
	if !atCourt(w, w.Actors["john"]) || atCourt(w, w.Actors["anne"]) || atCourt(w, a) {
		t.Error("at court: want John, not Anne outside and not the Magistrate himself")
	}
}

func TestCourtRefusals(t *testing.T) {
	w, _ := courtRoomWorld(t)
	refused := func(what string, cmd Command, want error) {
		t.Helper()
		if _, err := cmd.Fn(w); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	refused("say before enter", SayInCourt("Silence.", "", courtNoon), ErrCourtNotSitting)
	refused("leave before enter", LeaveCourt(courtNoon), ErrCourtNotSitting)
	mustCourt(t, w, EnterCourt(courtNoon))
	first := w.Actors[MagistrateActorID]
	refused("enter twice", EnterCourt(courtNoon.Add(time.Minute)), ErrCourtSitting)
	if w.Actors[MagistrateActorID] != first || !w.courtRoom.Since.Equal(courtNoon) {
		t.Error("the second enter changed the court")
	}
	refused("no words", SayInCourt(" \n ", "", courtNoon), ErrCourtLineEmpty)
	refused("too long", SayInCourt(strings.Repeat("a", CourtLineMaxRunes+1), "", courtNoon), ErrCourtLineTooLong)
	var absent ErrCourtAbsent
	if _, err := SayInCourt("Come forward.", "Anne Walker", courtNoon).Fn(w); !errors.As(err, &absent) || absent.Name != "Anne Walker" {
		t.Errorf("a line to somebody who is not there: %v", err)
	}
	if h := w.Huddles[first.CurrentHuddleID]; len(h.RecentUtterances) != 0 {
		t.Errorf("a refused line was heard: %+v", h.RecentUtterances)
	}
	mustCourt(t, w, LeaveCourt(courtNoon.Add(time.Minute)))
	refused("leave twice", LeaveCourt(courtNoon.Add(time.Minute)), ErrCourtNotSitting)

	delete(w.Structures, meetingHouseID)
	refused("no Meeting House", EnterCourt(courtNoon), ErrCourtNoHouse)
	if w.Actors[MagistrateActorID] != nil || w.courtRoom != nil {
		t.Error("a refused enter left something behind")
	}
}

func TestSayInCourt(t *testing.T) {
	w, _ := courtRoomWorld(t)
	var spoke *Spoke
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if s, ok := e.(*Spoke); ok {
			spoke = s
		}
	}))
	mustCourt(t, w, EnterCourt(courtNoon))
	// Lines the checks on villagers' speech refuse: a name of somebody absent, a
	// claim of payment, and the same man spoken to again before he has answered.
	lines := []string{
		"Anne, who is not here, says you have paid for the room.",
		"John Ellis,\n  hear the court.",
		"John Ellis, hear the court.",
	}
	for i, line := range lines {
		to := ""
		if i > 0 {
			to = "john ellis"
		}
		at := courtNoon.Add(time.Duration(i) * time.Second)
		said := mustCourt(t, w, SayInCourt(line, to, at)).(CourtSaid)
		if got := courtNames(said.HeardBy); got != "Constable Gideon Marsh, Elizabeth Ellis, John Ellis" {
			t.Errorf("line %d heard by %q", i, got)
		}
		if (said.To != nil) != (i > 0) || (said.To != nil && said.To.ID != "john") {
			t.Errorf("line %d said to %+v", i, said.To)
		}
	}
	if spoke == nil || spoke.Text != "John Ellis, hear the court." || spoke.AddressedID != "john" || len(spoke.RecipientIDs) != 3 {
		t.Fatalf("the last line on the wire: %+v", spoke)
	}
	h := w.Huddles[w.Actors[MagistrateActorID].CurrentHuddleID]
	if len(h.RecentUtterances) != 3 || h.RecentUtterances[1].SpeakerName != "Magistrate" || h.RecentUtterances[1].Text != "John Ellis, hear the court." {
		t.Errorf("what the room heard: %+v", h.RecentUtterances)
	}
	if got := mustCourt(t, w, SayInCourt("Constable.", "Gideon Marsh", courtNoon)).(CourtSaid); got.To == nil || got.To.ID != "gideon" {
		t.Errorf("a name without its title reached %+v", got.To)
	}
	// Two people of one family name: nobody is guessed at.
	if _, err := SayInCourt("Stand.", "Ellis", courtNoon).Fn(w); err == nil {
		t.Error("\"Ellis\" was taken to mean one of the two")
	}
}

// An empty room is no error: he reads and rules with nobody there.
func TestCourtInAnEmptyRoom(t *testing.T) {
	w, _ := courtRoomWorld(t)
	for _, id := range []ActorID{"gideon", "elizabeth", "john"} {
		setActorInsideStructure(w, w.Actors[id], "")
	}
	if view := mustCourt(t, w, EnterCourt(courtNoon)).(CourtRoomView); !view.Sitting || len(view.People) != 0 {
		t.Errorf("view = %+v", view)
	}
	spoken := 0
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if _, ok := e.(*Spoke); ok {
			spoken++
		}
	}))
	if said := mustCourt(t, w, SayInCourt("The matter is closed.", "", courtNoon)).(CourtSaid); len(said.HeardBy) != 0 || spoken != 1 {
		t.Errorf("heard by %+v, lines spoken %d", said.HeardBy, spoken)
	}
	mustCourt(t, w, LeaveCourt(courtNoon))
	if len(w.actorsByHuddle) != 0 {
		t.Errorf("conversations left behind: %v", w.actorsByHuddle)
	}
}

// People come and go by their own choice. Whoever comes in hears what is said from
// then on; whoever is on the way out is not drawn back; nobody else gets a turn.
func TestCourtPeopleComeAndGo(t *testing.T) {
	w, sink := courtRoomWorld(t)
	mustCourt(t, w, EnterCourt(courtNoon))
	mustCourt(t, w, SayInCourt("The court is open.", "", courtNoon))

	setActorInsideStructure(w, w.Actors["anne"], meetingHouseID)
	said := mustCourt(t, w, SayInCourt("The court hears the matter of four shovels.", "", courtNoon.Add(time.Second))).(CourtSaid)
	if got := courtNames(said.HeardBy); !strings.HasPrefix(got, "Anne Walker, ") {
		t.Errorf("Anne came in, but the line was heard by %q", got)
	}
	sleeper := addCourtActor(w, &Actor{ID: "silence", DisplayName: "Silence Walker", Kind: KindNPCShared}, true)
	sleeper.State = StateSleeping
	stale := courtNoon.Add(-time.Hour)
	addCourtActor(w, &Actor{ID: "gone", DisplayName: "Closed Tab", Kind: KindPC, LastPCSeenAt: &stale}, true)
	evaluateFamiliars(w, courtNoon.Add(2*time.Second)) // the pass that runs every two seconds
	if sleeper.CurrentHuddleID != "" || w.Actors["gone"].CurrentHuddleID != "" {
		t.Error("a sleeper or an absent player was drawn in")
	}

	addCourtActor(w, &Actor{ID: "lewis", DisplayName: "Lewis Walker", Kind: KindNPCStateful}, true)
	evaluateFamiliars(w, courtNoon.Add(3*time.Second))
	if w.Actors["lewis"].CurrentHuddleID != w.Actors[MagistrateActorID].CurrentHuddleID {
		t.Error("Lewis came in, and the next pass did not bring him into the conversation")
	}

	john := w.Actors["john"]
	leaveCurrentHuddle(w, john, courtNoon.Add(3*time.Second))
	john.MoveIntent = &MoveIntent{}
	clearWarrants(w) // John's own turn for leaving
	evaluateFamiliars(w, courtNoon.Add(4*time.Second))
	if john.CurrentHuddleID != "" {
		t.Error("John was drawn back on his way out")
	}
	if got := courtNames(mustCourt(t, w, SayInCourt("Let him go.", "", courtNoon.Add(4*time.Second))).(CourtSaid).HeardBy); strings.Contains(got, "John") {
		t.Errorf("John has left, and the line was heard by %q", got)
	}
	setActorInsideStructure(w, john, "")
	leaveCurrentHuddle(w, w.Actors["elizabeth"], courtNoon.Add(5*time.Second))
	if got := warranted(w); got != "elizabeth" {
		t.Errorf("turns for %q when Elizabeth left, want only her own", got)
	}

	// Each villager has one row in the conversation, which is what lets the night's
	// note hold the lines they sat and heard.
	rows := map[ActorID]int{}
	for _, r := range sink.rows {
		if r.ActionType == actionTypeEnterHuddle && r.HuddleID == w.Actors[MagistrateActorID].CurrentHuddleID {
			rows[r.ActorID]++
		}
	}
	if len(rows) != 5 || rows["anne"] != 1 || rows["john"] != 1 || rows["silence"] != 0 {
		t.Errorf("rows in the conversation: %v, want one each for Gideon, Elizabeth, John, Anne and Lewis", rows)
	}
	evaluateFamiliars(w, courtNoon.Add(6*time.Second)) // Elizabeth, who never left the room

	// John comes back. His walk ended the first stretch, so a second row opens another.
	john.MoveIntent = nil
	setActorInsideStructure(w, john, meetingHouseID)
	evaluateFamiliars(w, courtNoon.Add(8*time.Second))
	last := sink.rows[len(sink.rows)-1]
	if last.ActorID != "john" || last.ActionType != actionTypeEnterHuddle || last.HuddleID != w.Actors[MagistrateActorID].CurrentHuddleID {
		t.Errorf("after John came back the last row is %+v, want one for him in the conversation", last)
	}
}

func TestSpeechListenersAtCourt(t *testing.T) {
	w, _ := courtRoomWorld(t)
	seen := courtNoon
	addCourtActor(w, &Actor{ID: "jeff", DisplayName: "Jefferey", Kind: KindPC, LastPCSeenAt: &seen}, true)
	mustCourt(t, w, EnterCourt(courtNoon))
	hud := w.Actors[MagistrateActorID].CurrentHuddleID
	if w.Actors["jeff"].CurrentHuddleID != hud {
		t.Fatal("the player is not in the court's conversation")
	}
	everyone := []ActorID{MagistrateActorID, "elizabeth", "gideon", "jeff", "john"}
	for _, tc := range []struct {
		name string
		s    Spoke
		want []ActorID
	}{
		{"the Magistrate to the room", Spoke{SpeakerID: MagistrateActorID, HuddleID: hud}, nil},
		{"the Magistrate to John", Spoke{SpeakerID: MagistrateActorID, HuddleID: hud, AddressedID: "john"}, nil},
		{"a player to the room", Spoke{SpeakerID: "jeff", HuddleID: hud}, nil},
		{"a player to John", Spoke{SpeakerID: "jeff", HuddleID: hud, AddressedID: "john"}, []ActorID{"john"}},
		{"John to the room", Spoke{SpeakerID: "john", HuddleID: hud}, nil},
		{"John to Elizabeth", Spoke{SpeakerID: "john", HuddleID: hud, AddressedID: "elizabeth"}, []ActorID{"elizabeth"}},
		{"John to somebody who did not hear", Spoke{SpeakerID: "john", HuddleID: hud, AddressedID: "anne"}, nil},
	} {
		tc.s.RecipientIDs = slices.DeleteFunc(slices.Clone(everyone), func(id ActorID) bool { return id == tc.s.SpeakerID })
		tc.s.At = courtNoon
		if got := SpeechListeners(w, &tc.s); !slices.Equal(got, tc.want) {
			t.Errorf("%s: turns for %v, want %v", tc.name, got, tc.want)
		}
	}
	// Another conversation goes on as it always does, and so does this one some time after
	// the court (TestAfterCourtTheRoomDoesNotAllTalk).
	other := Spoke{SpeakerID: "anne", HuddleID: "hud-elsewhere", RecipientIDs: []ActorID{"moses", "lewis"}}
	if got := SpeechListeners(w, &other); len(got) != 2 {
		t.Errorf("elsewhere: turns for %v, want both listeners", got)
	}
	mustCourt(t, w, LeaveCourt(courtNoon))
	w.courtAfter = nil
	after := Spoke{SpeakerID: "jeff", HuddleID: hud, RecipientIDs: []ActorID{"elizabeth", "gideon", "john"}}
	if got := SpeechListeners(w, &after); len(got) != 3 {
		t.Errorf("after the court: turns for %v, want all three listeners", got)
	}
}

// A conversation under way goes on with him in it, and while the court sits it
// neither grows old nor breaks up.
func TestCourtKeepsTheConversation(t *testing.T) {
	w, _ := courtRoomWorld(t)
	w.Settings.HuddleLoopTimeout = time.Minute
	mustCourt(t, w, EnsureColocatedHuddle("john", courtNoon.Add(-30*time.Minute)))
	old := w.Actors["john"].CurrentHuddleID
	h := w.Huddles[old]
	h.AppendUtterance("john", "John Ellis", "A cold morning.", courtNoon.Add(-time.Minute), 1)
	clearWarrants(w)

	mustCourt(t, w, EnterCourt(courtNoon))
	if got := w.Actors[MagistrateActorID].CurrentHuddleID; got != old || len(h.RecentUtterances) != 1 {
		t.Fatalf("he is in %q with %d lines, want %q with its one line", got, len(h.RecentUtterances), old)
	}
	if got := warranted(w); got != "" {
		t.Errorf("turns for %s because he joined them, want none", got)
	}
	// 40 minutes of the court, with the passes the engine runs meanwhile: in the first
	// half he speaks, in the second only John does.
	for at := courtNoon; at.Before(courtNoon.Add(40 * time.Minute)); at = at.Add(30 * time.Second) {
		if at.Before(courtNoon.Add(20 * time.Minute)) {
			mustCourt(t, w, SayInCourt("The court hears the matter of four shovels.", "", at))
		} else {
			mustCourt(t, w, Speak("john", "They were paid for, and never handed over.", at))
		}
		evaluateFamiliars(w, at)
		mustCourt(t, w, EvaluateHuddleLoopSweep(at))
		mustCourt(t, w, EvaluateHuddleSilenceSweep(at))
		sa := w.publishedActorSnapshot(w.Actors["john"], at, nil, nil)
		if !sa.AtCourt || sa.ConversationLingering || sa.ConversationRunLong || sa.ConversationLooping {
			t.Fatalf("%s in: at court %v, told to wind down %v %v %v", at.Sub(courtNoon), sa.AtCourt, sa.ConversationLingering, sa.ConversationRunLong, sa.ConversationLooping)
		}
	}
	if h.ConcludedAt != nil || w.Actors["john"].CurrentHuddleID != old {
		t.Fatal("the conversation broke up while the court sat")
	}
	// Three hours with no word said, past the time a silent conversation is ended.
	quiet := courtNoon.Add(40 * time.Minute)
	for at := quiet; at.Before(quiet.Add(3 * time.Hour)); at = at.Add(time.Minute) {
		evaluateFamiliars(w, at)
		mustCourt(t, w, EvaluateHuddleSilenceSweep(at))
	}
	if h.ConcludedAt != nil {
		t.Fatal("the conversation was ended for its silence while the court sat")
	}
	// Between two passes, right after a line that repeats the last ones.
	h.LastProgressAt = quiet
	for i := range 6 {
		h.AppendUtterance("john", "John Ellis", "They were paid for.", quiet.Add(3*time.Hour+time.Duration(i)*time.Second), 1)
	}
	for _, after := range []time.Duration{0, 6 * time.Second} { // the first latches, the second would end it
		w.Settings.HuddleLoopTimeout = 5 * time.Second
		mustCourt(t, w, EvaluateHuddleLoopSweep(quiet.Add(3*time.Hour+after)))
	}
	if h.ConcludedAt != nil {
		t.Fatal("the conversation was ended for repeating itself while the court sat")
	}
	if sa := w.publishedActorSnapshot(w.Actors["john"], quiet.Add(3*time.Hour+6*time.Second), nil, nil); sa.ConversationLooping || sa.ConversationRunLong || sa.ConversationLingering {
		t.Error("John is told to wind down between two passes")
	}
	// An operator ends it: the next pass brings the room together again.
	mustCourt(t, w, ConcludeHuddle(old, courtNoon.Add(4*time.Hour)))
	evaluateFamiliars(w, courtNoon.Add(4*time.Hour))
	if got := w.Actors[MagistrateActorID].CurrentHuddleID; got == "" || got == old || w.Actors["john"].CurrentHuddleID != got {
		t.Errorf("after it was ended: he is in %q, John in %q", got, w.Actors["john"].CurrentHuddleID)
	}
}

func TestLeaveCourt(t *testing.T) {
	w, _ := courtRoomWorld(t)
	var departed ActorID
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if d, ok := e.(*ActorDeparted); ok {
			departed = d.ActorID
		}
	}))
	mustCourt(t, w, EnterCourt(courtNoon))
	hud := w.Actors["john"].CurrentHuddleID
	setActorInsideStructure(w, w.Actors["anne"], meetingHouseID) // in the moment before he goes
	mustCourt(t, w, LeaveCourt(courtNoon.Add(time.Minute)))

	if w.Actors[MagistrateActorID] != nil || w.courtRoom != nil || departed != MagistrateActorID {
		t.Errorf("he is still here (clients told of %q leaving)", departed)
	}
	for at, people := range w.actorsByStructure {
		if _, in := people[MagistrateActorID]; in {
			t.Errorf("still counted in %s", at)
		}
	}
	if _, out := w.outdoorActors[MagistrateActorID]; out {
		t.Error("still counted outdoors")
	}
	if _, in := w.Huddles[hud].Members[MagistrateActorID]; in || w.Actors["john"].CurrentHuddleID != hud {
		t.Error("want the others still talking, without him")
	}
	// Nobody gets a turn at that moment: they get it one after the other
	// (court_after.go), Anne too, who has just come in.
	if got := warranted(w); got != "" {
		t.Errorf("turns for %q at once", got)
	}
	if got := w.courtAfter.Queue; !slices.Equal(got, []ActorID{"anne", "elizabeth", "gideon", "john"}) {
		t.Errorf("turns to come: %v, want everyone who was there", got)
	}
	if atCourt(w, w.Actors["john"]) {
		t.Error("John is still at court")
	}
	// And the room is ready for another day.
	mustCourt(t, w, EnterCourt(courtNoon.Add(24*time.Hour)))
}

// Deleted in the editor, he takes the court with him.
func TestCourtEndsWithoutHim(t *testing.T) {
	w, _ := courtRoomWorld(t)
	mustCourt(t, w, EnterCourt(courtNoon))
	a := w.Actors[MagistrateActorID]
	leaveHuddleBeforeRemoval(w, a, courtNoon)
	setActorInsideStructure(w, a, "")
	delete(w.Actors, a.ID)
	evaluateFamiliars(w, courtNoon.Add(2*time.Second))
	if w.courtRoom != nil || atCourt(w, w.Actors["john"]) {
		t.Error("the court still sits without him")
	}
}

// The pulpit is his: nobody is put there, walks there or drifts there, however full
// the room is, and he does not leave it.
func TestCourtPlace(t *testing.T) {
	w, _ := courtRoomWorld(t)
	pulpit := roomlayout.For(string(meetingHouseID)).Court.Square
	for i := range 120 {
		a := addCourtActor(w, &Actor{ID: ActorID(fmt.Sprintf("guest-%03d", i)), Kind: KindNPCShared}, true)
		if a.RoomSquare != nil && *a.RoomSquare == pulpit {
			t.Fatalf("a villager was put in the pulpit")
		}
	}
	seen := courtNoon
	jeff := addCourtActor(w, &Actor{ID: "jeff", DisplayName: "Jefferey", Kind: KindPC, LastPCSeenAt: &seen}, true)
	if walkInRoom(w, jeff, pulpit) != nil {
		t.Fatal("the player walked into the pulpit")
	}
	mustCourt(t, w, EnterCourt(courtNoon))
	him := w.Actors[MagistrateActorID]
	if him.RoomSquare == nil || *him.RoomSquare != pulpit {
		t.Fatalf("he stands at %v, want the pulpit %v with the room full", him.RoomSquare, pulpit)
	}
	rng := rand.New(rand.NewSource(1))
	for i := range 50 {
		mustCourt(t, w, DriftInRooms(courtNoon.Add(time.Duration(i)*10*time.Minute), rng))
	}
	if *him.RoomSquare != pulpit {
		t.Errorf("he wandered to %v", *him.RoomSquare)
	}
	for id, a := range w.Actors {
		if id != MagistrateActorID && a.RoomSquare != nil && *a.RoomSquare == pulpit {
			t.Errorf("%s drifted into the pulpit", id)
		}
	}
}

// A villager who names him in a trade, a gift or a hire finds nobody of that name
// here, and nobody can send a messenger for him. Speech does reach him.
func TestNobodyDealsWithTheMagistrate(t *testing.T) {
	w, _ := courtRoomWorld(t)
	seen := courtNoon
	addCourtActor(w, &Actor{ID: "jeff", DisplayName: "Jefferey", Kind: KindPC, Coins: 20, LastPCSeenAt: &seen}, true)
	mustCourt(t, w, EnterCourt(courtNoon))
	john := w.Actors["john"]
	john.Attributes = map[string][]byte{AttrWorker: nil}
	john.Goods = GoodsOf(map[ItemKind]int{"ale": 3})
	w.ItemKinds = map[ItemKind]*ItemKindDef{"ale": {Name: "ale", DisplayLabel: "Ale", Capabilities: []string{"portable"}}}
	for name, cmd := range map[string]Command{
		"pay":          Pay("jeff", "Magistrate", 5, "for his trouble", courtNoon),
		"give":         GiveItems("john", "Magistrate", []PayItemInput{{Item: "ale", Qty: 1}}, "", courtNoon),
		"solicit work": SolicitWork("john", "Magistrate", 5, nil, 240, courtNoon),
		"offer work":   OfferWork("john", "Magistrate", 5, nil, 240, courtNoon),
	} {
		_, err := cmd.Fn(w)
		if err == nil || !strings.Contains(err.Error(), "Magistrate") {
			t.Errorf("%s: %v, want a refusal that names him", name, err)
		}
	}
	for _, name := range []string{"Magistrate", "magistrate.", string(MagistrateActorID)} {
		if id, ok, _ := resolveSummonTarget(w, nil, name); ok {
			t.Errorf("a messenger would fetch %q for %q", id, name)
		}
	}
	for _, to := range []string{"Magistrate", "the Magistrate"} {
		if got := resolveAddressee(nil, to, "May I speak?", w, []ActorID{MagistrateActorID, "elizabeth"}); got != MagistrateActorID {
			t.Errorf("speech to %q reaches %q", to, got)
		}
	}
	if got := resolveAddressee(nil, "", "Magistrate, may I speak?", w, []ActorID{MagistrateActorID, "elizabeth"}); got != MagistrateActorID {
		t.Errorf("\"Magistrate, ...\" reaches %q", got)
	}
}

// No rumor passes on his lines, and he never picks one up to pass on.
func TestNoRumorThroughTheMagistrate(t *testing.T) {
	w, _ := courtRoomWorld(t)
	mustCourt(t, w, EnterCourt(courtNoon))
	john, elizabeth := w.Actors["john"], w.Actors["elizabeth"]
	mustCourt(t, w, Speak("elizabeth", "Good day.", courtNoon))
	mustCourt(t, w, SayInCourt("The court is open.", "", courtNoon.Add(time.Second)))
	john.Rumors = []KnownRumor{{Topic: RumorTopicShortOnCoin, SubjectID: "anne", SubjectName: "Anne Walker", HeardAt: courtNoon}}
	mustCourt(t, w, Speak("john", "Have you heard about Anne?", courtNoon.Add(2*time.Second)))
	if len(elizabeth.Rumors) != 1 {
		t.Fatalf("Elizabeth heard %v, want John's rumor: the test proves nothing", elizabeth.Rumors)
	}
	him := w.Actors[MagistrateActorID]
	if len(him.Rumors) != 0 {
		t.Errorf("the Magistrate carries %v", him.Rumors)
	}
	// Even one he had would stay with him.
	him.Rumors = []KnownRumor{{Topic: RumorTopicShortOnCoin, SubjectID: "moses", SubjectName: "Moses James", HeardAt: courtNoon}}
	mustCourt(t, w, SayInCourt("Silence.", "", courtNoon.Add(3*time.Second)))
	if len(elizabeth.Rumors) != 1 {
		t.Errorf("a rumor passed on his line: %v", elizabeth.Rumors)
	}
}

// What is saved under another person's id leaves him out.
func TestNothingIsSavedAboutTheMagistrate(t *testing.T) {
	w, sink := courtRoomWorld(t)
	mustCourt(t, w, EnterCourt(courtNoon))
	mustCourt(t, w, SpeakTo("elizabeth", "I did hand them over.", "Magistrate", nil, true, courtNoon))
	mustCourt(t, w, SayInCourt("The court has heard you.", "Elizabeth Ellis", courtNoon.Add(time.Second)))
	elizabeth := w.Actors["elizabeth"]
	if elizabeth.Relationships[MagistrateActorID] != nil {
		t.Error("Elizabeth keeps a relationship with him")
	}
	if elizabeth.Relationships["john"] == nil {
		t.Error("Elizabeth keeps none with John either: the test proves nothing")
	}
	if len(w.ContactLedger["elizabeth"]) != 0 {
		t.Errorf("Elizabeth's contacts: %v", w.ContactLedger["elizabeth"])
	}
	if len(elizabeth.awaitingReplyFrom) != 0 {
		t.Error("he has answered, and Elizabeth still waits")
	}
	w.AppendActionLogDurable(DurableActionLogRow{ActorID: MagistrateActorID, SpeakerName: MagistrateName, ActionType: ActionTypeSpoke, OccurredAt: courtNoon})
	if row := sink.rows[len(sink.rows)-1]; row.ActorID != "" || row.SpeakerName != "Magistrate" {
		t.Errorf("his line is logged under id %q as %q, want no id and his name", row.ActorID, row.SpeakerName)
	}
}

// A player whose client closes stays in the conversation, as in any other, but the
// court is not told that they are there.
func TestCourtPeopleLeavesOutAnAbsentPlayer(t *testing.T) {
	w, _ := courtRoomWorld(t)
	seen := courtNoon
	addCourtActor(w, &Actor{ID: "jeff", DisplayName: "Jefferey", Kind: KindPC, LastPCSeenAt: &seen}, true)
	view := mustCourt(t, w, EnterCourt(courtNoon)).(CourtRoomView)
	if !strings.Contains(courtNames(view.People), "Jefferey") {
		t.Fatalf("the player is not there: %q", courtNames(view.People))
	}
	view = mustCourt(t, w, CourtRoom(courtNoon.Add(time.Hour))).(CourtRoomView)
	if got := courtNames(view.People); strings.Contains(got, "Jefferey") || !strings.Contains(got, "John Ellis") {
		t.Errorf("an hour after the player's client closed, in the room: %q", got)
	}
	said := mustCourt(t, w, SayInCourt("Silence.", "", courtNoon.Add(time.Hour))).(CourtSaid)
	if got := courtNames(said.HeardBy); strings.Contains(got, "Jefferey") || !strings.Contains(got, "John Ellis") || w.Actors["jeff"].CurrentHuddleID == "" {
		t.Errorf("a line then was heard by %q (the player's conversation: %q)", got, w.Actors["jeff"].CurrentHuddleID)
	}
}

// A player walks in and speaks before the next pass: everyone there hears it, and
// the one who is named gets the turn.
func TestPlayerSpeaksOnArrival(t *testing.T) {
	w, _ := courtRoomWorld(t)
	mustCourt(t, w, EnterCourt(courtNoon))
	var spoke *Spoke
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if s, ok := e.(*Spoke); ok {
			spoke = s
		}
	}))
	seen := courtNoon
	addCourtActor(w, &Actor{ID: "jeff", DisplayName: "Jefferey", Kind: KindPC, LastPCSeenAt: &seen}, true)
	// What the player's speak route runs.
	mustCourt(t, w, EnsureColocatedHuddle("jeff", courtNoon))
	mustCourt(t, w, Speak("jeff", "John, what have you done?", courtNoon))
	if spoke == nil || !slices.Equal(spoke.RecipientIDs, []ActorID{MagistrateActorID, "elizabeth", "gideon", "john"}) {
		t.Fatalf("heard by %+v", spoke)
	}
	if got := SpeechListeners(w, spoke); !slices.Equal(got, []ActorID{"john"}) {
		t.Errorf("turns for %v, want John alone", got)
	}
	if got := warranted(w); got != "" {
		t.Errorf("turns for %q because the player came in", got)
	}
}

// LLM-1342 moved the Meeting House's back wall and furniture. Somebody saved on a square
// that the wall or a table takes now is dealt another at the next start, and nobody is
// left in the wall, in furniture or on a square with somebody else.
func TestMeetingHouseSavedSquaresAfterTheWallMoved(t *testing.T) {
	w, _ := courtRoomWorld(t)
	plan := roomlayout.For(string(meetingHouseID))
	inWall, inTable, kept := roomlayout.Square{X: 4, Y: 4}, roomlayout.Square{X: 9, Y: 9}, roomlayout.Square{X: 2, Y: 7}
	for _, sq := range []roomlayout.Square{inWall, inTable} {
		if plan.Open(sq) {
			t.Fatalf("%v is open floor, so it tests nothing", sq)
		}
	}
	save := func(id ActorID, sq roomlayout.Square) { w.Actors[id].RoomSquare = &sq }
	save("elizabeth", inWall)
	save("john", inTable)
	addCourtActor(w, &Actor{ID: "lewis", Kind: KindNPCShared}, true)
	save("lewis", kept)
	w.placeRoomSquaresOnLoad()

	seen := map[roomlayout.Square]ActorID{}
	for _, id := range []ActorID{"gideon", "elizabeth", "john", "lewis"} {
		sq := w.Actors[id].RoomSquare
		if sq == nil || !plan.Open(*sq) {
			t.Errorf("%s is at %v after the start, want open floor", id, sq)
			continue
		}
		if other, taken := seen[*sq]; taken {
			t.Errorf("%s and %s are both at %v", id, other, *sq)
		}
		seen[*sq] = id
	}
	if got := w.Actors["lewis"].RoomSquare; got == nil || *got != kept {
		t.Errorf("the one on a square that still holds is at %v, want %v", got, kept)
	}
}
