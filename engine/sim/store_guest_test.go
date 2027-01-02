package sim

import (
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// store_guest_test.go — LLM-1702. The guest of the store room: his days, his talk apart from the
// Tavern's, and what he says at the tray. His way in from the road: visitor_spawn_force_test.go.

// guestTexts are made up here: the village's own are not in the repository.
func guestTexts() map[TextKey]string {
	out := map[TextKey]string{}
	for i, text := range map[int]string{
		storeTextName: "Abel Test", storeTextCharacter: "He tests things.", storeTextCharacter + 1: "He is patient.",
		storeTextSit: "Sit.", storeTextBack: "As it was.", storeTextLeave: "It will keep.", storeTextCracked: "It cracked.",
		storeTextLate: "I go early.", storeTextAllTold: "That was all.", storeTextTale: "One.", storeTextTale + 1: "Two.",
	} {
		out[TextKey{StoreGuestTexts, i, DefaultLanguage}] = text
	}
	return out
}

// guestWorld is storeWorld with him at his table, until two days from now.
func guestWorld(t *testing.T, now time.Time) *World {
	w := storeWorld(t)
	w.Texts = guestTexts()
	guest := &Actor{ID: StoreGuestID, DisplayName: "Abel Test", Kind: KindNPCShared, State: StateIdle,
		VisitorState: &VisitorState{Archetype: StoreGuestArchetype, ExpiresAt: now.Add(48 * time.Hour), Phase: VisitorPhaseArriving}}
	w.Actors[guest.ID] = guest
	setActorInsideStructure(w, guest, upTavern)
	if !seatStoreGuest(w, guest, now) {
		t.Fatal("he found no seat")
	}
	for _, id := range []ActorID{"ann", "ben"} {
		seen := now
		w.Actors[id].LastPCSeenAt = &seen
	}
	return w
}

func TestStoreGuestStay(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	w := storeWorld(t)
	w.Settings.Location, w.Settings.DawnTime, w.Settings.DuskTime = loc, "07:00", "19:00"
	// 2027-01-01 is a Friday.
	until := time.Date(2027, 1, 3, 7, 0, 0, 0, loc)
	for _, c := range []struct {
		name      string
		day, hour int
		stay, due bool
	}{
		{"Friday before dusk", 1, 18, false, false},
		{"Friday at dusk", 1, 19, true, true},
		{"Friday late", 1, 22, true, false},
		{"Saturday by day", 2, 12, true, false},
		{"Saturday evening", 2, 20, true, true},
		{"Sunday before daybreak", 3, 6, true, false},
		{"Sunday at daybreak", 3, 7, false, false},
		{"Sunday evening", 3, 20, false, false},
		{"Thursday evening", 7, 20, false, false},
		{"the next Friday", 8, 20, true, true},
	} {
		now := time.Date(2027, 1, c.day, c.hour, 0, 0, 0, loc)
		_, end, stay := storeGuestStay(w, now)
		if stay != c.stay {
			t.Errorf("%s: in his stay %v, want %v", c.name, stay, c.stay)
		}
		if c.day < 7 && stay && !end.Equal(until) {
			t.Errorf("%s: stays until %v, want %v", c.name, end, until)
		}
		if _, due := storeGuestDue(w, now); due != c.due {
			t.Errorf("%s: due %v, want %v", c.name, due, c.due)
		}
	}
	// Sent away on Friday, he does not come back on Saturday, but the next week.
	w.Texts = guestTexts()
	w.RecurringVisitors = map[RecurringVisitorID]*RecurringVisitor{"r": {ID: "r", Name: "Abel Test", VisitCount: 1,
		LastSeenAt: time.Date(2027, 1, 1, 21, 0, 0, 0, loc)}}
	if _, due := storeGuestDue(w, time.Date(2027, 1, 2, 20, 0, 0, 0, loc)); due {
		t.Error("sent away on Friday, he is due on Saturday")
	}
	if _, due := storeGuestDue(w, time.Date(2027, 1, 8, 20, 0, 0, 0, loc)); !due {
		t.Error("not due in the next week")
	}
}

func TestStoreTalkIsApartFromTheTavern(t *testing.T) {
	now := time.Date(2027, 1, 2, 1, 0, 0, 0, time.UTC)
	w := guestWorld(t, now)
	w.Scenes = map[SceneID]*Scene{}
	w.VillageObjects = map[VillageObjectID]*VillageObject{VillageObjectID(upTavern): {ID: VillageObjectID(upTavern)}}
	guest := w.Actors[StoreGuestID]
	if sq := guest.RoomSquare; sq == nil || sq.X != 4 || sq.Y != 4 {
		t.Errorf("he sits at %v, want his stool (4, 4)", sq)
	}
	// A restart put him elsewhere: the next tick he is on his stool again.
	setRoomSquare(w, guest, &roomlayout.Square{X: 6, Y: 4})
	tendStoreGuest(w, now, nil)
	if sq := guest.RoomSquare; sq == nil || sq.X != 4 || sq.Y != 4 {
		t.Errorf("after a restart he sits at %v, want his stool (4, 4)", sq)
	}
	// Ben talks in the Tavern: Ann and Lewis hear him, the guest does not.
	if _, err := EnsureColocatedHuddle("ben", now).Fn(w); err != nil {
		t.Fatal(err)
	}
	tavern := w.Actors["ben"].CurrentHuddleID
	if tavern == "" || w.Actors["ann"].CurrentHuddleID != tavern || guest.CurrentHuddleID != "" {
		t.Fatalf("huddles: ben %q, ann %q, guest %q", tavern, w.Actors["ann"].CurrentHuddleID, guest.CurrentHuddleID)
	}
	if got := colocatedAudienceIDs(w, guest, now); len(got) != 0 {
		t.Errorf("alone in the store, he would be heard by %v", got)
	}
	// Ann goes in to him: the two have a talk of their own.
	if _, err := goRoom(t, w, "ann", "store", now); err != nil {
		t.Fatal(err)
	}
	store := guest.CurrentHuddleID
	if store == "" || store == tavern || w.Actors["ann"].CurrentHuddleID != store || w.Huddles[store].RoomID != storeRoom {
		t.Fatalf("in the store: guest %q, ann %q (the Tavern's is %q)", store, w.Actors["ann"].CurrentHuddleID, tavern)
	}
	if len(w.Huddles[tavern].Members) != 3 || len(w.Huddles[store].Members) != 2 {
		t.Errorf("members: %v in the Tavern, %v in the store", w.Huddles[tavern].Members, w.Huddles[store].Members)
	}
	if id, ok := findActiveHuddleAt(w, upTavern); !ok || id != tavern {
		t.Errorf("the Tavern's conversation is %q, want %q", id, tavern)
	}
	if a, b := tickScopeKey(w, guest), tickScopeKey(w, w.Actors["lewis"]); a == b {
		t.Errorf("both conversations wait for each other: %q", a)
	}
	// Out again, and into the Tavern's.
	if _, err := goRoom(t, w, "ann", "common", now); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureColocatedHuddle("ann", now).Fn(w); err != nil || w.Actors["ann"].CurrentHuddleID != tavern {
		t.Errorf("back in the Tavern she is in %q (%v), want %q", w.Actors["ann"].CurrentHuddleID, err, tavern)
	}
}

func TestWhatTheGuestSaysAtTheTray(t *testing.T) {
	now := time.Date(2027, 1, 2, 1, 0, 0, 0, time.UTC)
	w := guestWorld(t, now)
	say := func(who ActorID, moment TrayMoment, begun bool) string {
		t.Helper()
		line, err := AtTheTray(who, moment, begun, now).Fn(w)
		if err != nil {
			t.Fatalf("%s %s: %v", who, moment, err)
		}
		return line.(string)
	}
	if got := say("ann", TraySat, false); got != "" {
		t.Errorf("from the Tavern she hears %q", got)
	}
	if _, err := goRoom(t, w, "ann", "store", now); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		moment TrayMoment
		begun  bool
		want   string
	}{
		{TraySat, false, "Sit."},
		{TraySat, false, ""}, // once in a visit
		{TrayRose, false, ""},
		{TrayRose, true, "It will keep."},
		{TraySat, true, "As it was."},
		{TrayCracked, true, "It cracked."},
		{TrayDone, true, "One."},
		{TraySat, false, ""},
		{TrayDone, true, "Two."},
		{TraySat, false, "That was all."},
		{TraySat, false, ""}, // and never again
		{TrayDone, true, ""},
	} {
		if got := say("ann", c.moment, c.begun); got != c.want {
			t.Errorf("step %d, %s: %q, want %q", i+1, c.moment, got, c.want)
		}
	}
	h := w.Huddles[w.Actors[StoreGuestID].CurrentHuddleID]
	if h == nil || !slices.ContainsFunc(h.RecentUtterances, func(u Utterance) bool { return u.SpeakerID == StoreGuestID && u.Text == "Two." }) {
		t.Error("he did not say it aloud")
	}
	// His last evening, and in the next visit everything but the tales is said again.
	w.Actors[StoreGuestID].VisitorState.ExpiresAt = now.Add(5 * time.Hour)
	if got := say("ann", TrayRose, true); got != "I go early." {
		t.Errorf("on his last evening: %q", got)
	}
	w.storeGuestSaid = nil
	if got := say("ann", TraySat, true); got != "As it was." {
		t.Errorf("in the next visit: %q", got)
	}
}

func TestNobodyComesWithoutTexts(t *testing.T) {
	w := guestWorld(t, time.Now())
	if got := StoreGuestCharacter(w.Texts); got != "He tests things.\n\nHe is patient." {
		t.Errorf("character %q", got)
	}
	delete(w.Texts, TextKey{StoreGuestTexts, storeTextCharacter, DefaultLanguage})
	delete(w.Texts, TextKey{StoreGuestTexts, storeTextCharacter + 1, DefaultLanguage})
	if name := storeGuestName(w.Texts); name != "" {
		t.Errorf("%q comes without a character", name)
	}
}

// The Tavern shuts for the night: the closing call and the turning out are for the customers, and
// for a player who is in the store with him, but not for him.
func TestStoreGuestIsNotAskedToLeaveAtClosing(t *testing.T) {
	now := time.Date(2027, 1, 2, 8, 0, 0, 0, time.UTC)
	w := guestWorld(t, now)
	setActorRoom(w, w.Actors["ann"], storeRoom)
	keeper := closeupKeeper("john")
	keeper.WorkStructureID = upTavern
	w.Actors[keeper.ID] = keeper
	setActorInsideStructure(w, keeper, upTavern)
	w.NarrationPools = keeperTavernWorld(true).NarrationPools
	rec := &spokeRecorder{}
	w.Subscribe(rec)

	maybeBeginEstablishmentCloseup(w, keeper, now)

	if len(rec.spokes) != 1 {
		t.Fatalf("%d closing calls, want 1", len(rec.spokes))
	}
	if got := rec.spokes[0].RecipientIDs; !slices.Equal(got, []ActorID{"guest", "lewis"}) {
		t.Errorf("villagers asked to leave: %v, want the two customers", got)
	}
	if got := rec.spokes[0].PCBystanderIDs; !slices.Equal(got, []ActorID{"ann", "ben"}) {
		t.Errorf("players asked to leave: %v, want ann (in the store) and ben", got)
	}

	// He belongs to this house alone, and no longer when he is leaving.
	guest := w.Actors[StoreGuestID]
	if structureMembershipAllows(w, guest, "elsewhere", now) {
		t.Error("a shut door elsewhere lets him in")
	}
	guest.VisitorState.Phase = VisitorPhaseDeparting
	if structureMembershipAllows(w, guest, upTavern, now) {
		t.Error("on his way out of the village, the shut Tavern lets him in again")
	}
}
