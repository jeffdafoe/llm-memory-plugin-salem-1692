package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// panel_names_test.go — LLM-1333. Both tabs of the talk panel after the one who spoke
// has left the village: the Magistrate and a traveler are in the world only for a while.
// The log is written by the real commands and subscribers, not by hand.

// panelWorld is the Meeting House with Josiah Thorne, Hannah Boggs, a traveler and the
// player "tester" in it, and Constable Gideon Marsh out on his rounds.
func panelWorld(t *testing.T) *sim.World {
	t.Helper()
	const meetingHouse = sim.StructureID("019d9dd0-27db-728f-843a-5c9276b340d1")
	repo, seeds := mem.NewRepository()
	door := 2
	seeds.Assets.Seed(map[sim.AssetID]*sim.Asset{"house": {ID: "house", DoorOffsetX: &door, DoorOffsetY: &door}})
	seeds.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(meetingHouse): {ID: sim.VillageObjectID(meetingHouse), AssetID: "house", Pos: sim.WorldPos{X: 320, Y: 320}},
	})
	seeds.Structures.Seed(map[sim.StructureID]*sim.Structure{meetingHouse: {ID: meetingHouse, DisplayName: "Meeting House"}})
	person := func(id sim.ActorID, name string, in sim.StructureID) *sim.Actor {
		return &sim.Actor{ID: id, DisplayName: name, Kind: sim.KindNPCStateful, LLMAgent: string(id), State: sim.StateIdle, InsideStructureID: in, Coins: 20,
			Inventory: map[sim.ItemKind]int{}, Attributes: map[string][]byte{}}
	}
	gideon := person("gideon", "Constable Gideon Marsh", "")
	gideon.Attributes[sim.AttrConstable] = nil
	player := person("player", "Tester", meetingHouse)
	player.Kind, player.LLMAgent, player.LoginUsername = sim.KindPC, "", "tester"
	seeds.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"gideon": gideon,
		"josiah": person("josiah", "Josiah Thorne", meetingHouse),
		"hannah": person("hannah", "Hannah Boggs", meetingHouse),
		"player": player,
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	cascade.RegisterActionLog(ctx, w)
	go w.Run(ctx)
	change(t, w, func(w *sim.World) error {
		traveler := person(travelerID, "Elias Drum the peddler", meetingHouse)
		traveler.VisitorState = &sim.VisitorState{Archetype: "peddler", ExpiresAt: time.Now().Add(time.Hour)}
		w.Actors[travelerID] = traveler
		return nil
	})
	return w
}

const travelerID = sim.ActorID("vstr-0a1b2c3d")

func change(t *testing.T, w *sim.World, fn func(w *sim.World) error) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { return nil, fn(w) }}); err != nil {
		t.Fatal(err)
	}
}

func sendCmd(t *testing.T, w *sim.World, cmd sim.Command) any {
	t.Helper()
	out, err := w.Send(cmd)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func villageFeed(t *testing.T, w *sim.World, query string) VillageActivityDTO {
	t.Helper()
	rec := req(t, NewServer(w, permAuth{operatorPerms}).Handler(), "/api/village/activity/recent"+query, "tok")
	if rec.Code != http.StatusOK {
		t.Fatalf("activity = %d: %s", rec.Code, rec.Body)
	}
	var out VillageActivityDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// villageLines is the Village tab, each line with its kind (which is its color).
func villageLines(t *testing.T, w *sim.World) []string {
	t.Helper()
	var out []string
	for _, e := range villageFeed(t, w, "").Entries {
		out = append(out, e.Kind+" | "+e.Line)
	}
	return out
}

// roomLines is the history of the Room tab for the player, who is in the Meeting House.
func roomLines(t *testing.T, w *sim.World) []string {
	t.Helper()
	var out []string
	for _, s := range pcMe(t, NewServer(w, okAuth{})).RecentSpeech {
		line := s.Text
		if s.Kind != "act" {
			line = s.SpeakerName + ": " + line
		}
		out = append(out, s.Kind+" | "+line)
	}
	return out
}

func wantLines(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n  %s\nwant:\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// fileMatter brings a matter between Josiah and Hannah before the court.
func fileMatter(t *testing.T, w *sim.World, now time.Time) sim.CourtCaseID {
	t.Helper()
	res := sendCmd(t, w, sim.FileCourtCase("gideon", []string{"Josiah Thorne", "Hannah Boggs"}, "The candles were short.", now, true))
	change(t, w, func(w *sim.World) error { w.ActionLog = nil; return nil }) // only the court's lines from here
	return res.(sim.CourtFileResult).Case.ID
}

var payTwelve = sim.CourtRuling{Result: sim.CourtResultPay, Payer: "Josiah Thorne", Payee: "Hannah Boggs", Amount: 12, Words: "Josiah Thorne sold short weight."}

func TestPanelKeepsTheMagistratesLines(t *testing.T) {
	w := panelWorld(t)
	now := time.Now().UTC()
	id := fileMatter(t, w, now)
	sendCmd(t, w, sim.EnterCourt(now))
	sendCmd(t, w, sim.SayInCourt("Hannah Boggs, what did you pay him?", "Hannah Boggs", now))
	change(t, w, func(w *sim.World) error {
		_, err := sim.SpeakTo("hannah", "Twelve coins, sir.", "", nil, false, now).Fn(w)
		return err
	})
	sendCmd(t, w, sim.RuleInCourt(now, id, payTwelve, now))

	const ruling = "act | The Magistrate has ruled on the matter concerning Josiah Thorne and Hannah Boggs. He ordered Josiah Thorne to hand Hannah Boggs 12 coins. The matter is closed."
	said := []string{
		"speech_npc | Magistrate: Hannah Boggs, what did you pay him?",
		"speech_npc | Hannah Boggs: Twelve coins, sir.",
	}
	after := []string{
		"act | Josiah Thorne pays Hannah Boggs 12 coins, by order of the Magistrate.",
		"speech_npc | Magistrate: Josiah Thorne sold short weight.",
	}
	village := slices.Concat(said, []string{ruling}, after)
	room := slices.Concat(said, after)
	wantLines(t, "the Village tab while he is there", villageLines(t, w), village...)
	wantLines(t, "the Room history while he is there", roomLines(t, w), room...)

	sendCmd(t, w, sim.LeaveCourt(now))
	if w.Published().Actors[sim.MagistrateActorID] != nil {
		t.Fatal("he has not left")
	}
	wantLines(t, "the Village tab after he has left", villageLines(t, w), village...)
	wantLines(t, "the Room history after he has left", roomLines(t, w), room...)
	if e := villageFeed(t, w, "").Entries[0]; e.ActorName != sim.MagistrateName || e.ActorID != string(sim.MagistrateActorID) {
		t.Errorf("his entry = %+v, want his name beside his id", e)
	}

	// The memory of the ruling is as it was. What the payer's own prompt and reflection
	// read of the payment names who gave the order (LLM-1334).
	var ruled []string
	for _, e := range w.Published().ActionLog {
		switch e.ActionType {
		case sim.ActionTypeRuled:
			ruled = append(ruled, e.ActorName)
			if !strings.Contains(e.Text, `"Josiah Thorne sold short weight."`) {
				t.Errorf("%s remembers: %q", e.ActorName, e.Text)
			}
		case sim.ActionTypePaid:
			if e.Text != "by order of the Magistrate" || !e.ByCourtOrder {
				t.Errorf("the payment's text = %q", e.Text)
			}
		}
	}
	wantLines(t, "who remembers the ruling", ruled, "Josiah Thorne", "Hannah Boggs", "Constable Gideon Marsh")
}

// LLM-1329: a new case reads as a sentence in the Village tab, whoever brought it. The Room
// history does not have it: nobody near them hears of it.
func TestVillageTabShowsWhoBringsAMatter(t *testing.T) {
	w := panelWorld(t)
	now := time.Now().UTC()
	change(t, w, func(w *sim.World) error { w.ActionLog = nil; return nil })
	sendCmd(t, w, sim.FileCourtCase("gideon", []string{"Josiah Thorne", "Hannah Boggs"}, "The candles were short.", now, true))
	change(t, w, func(w *sim.World) error { w.Settings.CourtLive = true; return nil })
	sendCmd(t, w, sim.FileCourtCase("hannah", []string{"Hannah Boggs", "Josiah Thorne"}, "I paid twice.", now, true))
	wantLines(t, "the Village tab", villageLines(t, w),
		`act | Constable Gideon Marsh brings a matter before the magistrates in Salem Town, concerning Josiah Thorne and Hannah Boggs: "The candles were short."`,
		`act | Hannah Boggs brings a matter before the Magistrate, concerning Josiah Thorne: "I paid twice."`)
	wantLines(t, "the Room history", roomLines(t, w))
}

// A ruling from Salem Town: nobody said it in the village, so the one line has the words.
// A party who has gone from the village does not take that line along.
func TestVillageTabShowsARulingFromAway(t *testing.T) {
	w := panelWorld(t)
	now := time.Now().UTC()
	first, second := fileMatter(t, w, now), fileMatter(t, w, now)
	sendCmd(t, w, sim.ApplyCourtRuling(first, payTwelve, now))
	wantLines(t, "a ruling from Salem Town", villageLines(t, w),
		`act | The magistrates in Salem Town have ruled on the matter concerning Josiah Thorne and Hannah Boggs. They ordered Josiah Thorne to hand Hannah Boggs 12 coins. The matter is closed. The ruling: "Josiah Thorne sold short weight."`,
		"act | Josiah Thorne pays Hannah Boggs 12 coins, by order of the magistrates in Salem Town.")

	change(t, w, func(w *sim.World) error { w.ActionLog, w.Settings.CourtLive = nil, true; return nil })
	sendCmd(t, w, sim.DeleteActor("josiah"))
	change(t, w, func(w *sim.World) error { w.ActionLog = nil; return nil })
	sendCmd(t, w, sim.ApplyCourtRuling(second, sim.CourtRuling{Result: sim.CourtResultNoCase, Words: "There is no case."}, now))
	wantLines(t, "the Magistrate's ruling without an audience", villageLines(t, w),
		`act | The Magistrate has ruled on the matter concerning Josiah Thorne and Hannah Boggs. He found no case. The matter is closed. The ruling: "There is no case."`)
}

// The rows that are not shown do not count for the limit: the client asks on from the
// newest row it got, so a page with none would stop it there for good.
func TestVillagePagesPastHiddenRulings(t *testing.T) {
	w := panelWorld(t)
	now := time.Now().UTC()
	id := fileMatter(t, w, now)
	sendCmd(t, w, sim.ApplyCourtRuling(id, payTwelve, now)) // seq: ruling, hidden, hidden, payment
	all := villageFeed(t, w, "")
	if all.Total != 4 || all.Returned != 2 || len(all.Entries) != 2 || all.LatestSeq != all.Entries[1].Seq {
		t.Fatalf("the whole feed: %+v", all)
	}
	for name, query := range map[string]string{"the newest": "?limit=1", "after the ruling": "?limit=1&since_seq=" + strconv.FormatUint(all.Entries[0].Seq, 10)} {
		if got := villageFeed(t, w, query); got.Returned != 1 || got.Entries[0].ActionType != "paid" {
			t.Errorf("%s: %+v, want the payment", name, got.Entries)
		}
	}
	if got := villageFeed(t, w, "?limit=2"); got.Returned != 2 || got.Entries[0].ActionType != "ruled" {
		t.Errorf("the newest two: %+v, want the ruling and the payment", got.Entries)
	}

	// With no payment the hidden rows are the last ones: nothing new to show, and the
	// client's cursor, which stays on the ruling, is not ahead of the log.
	id = fileMatter(t, w, now)
	sendCmd(t, w, sim.ApplyCourtRuling(id, sim.CourtRuling{Result: sim.CourtResultNoCase, Words: "There is no case."}, now))
	all = villageFeed(t, w, "")
	if all.Total != 3 || all.Returned != 1 || all.LatestSeq != all.Entries[0].Seq+2 {
		t.Fatalf("a ruling with no payment: %+v", all)
	}
	if got := villageFeed(t, w, "?since_seq="+strconv.FormatUint(all.Entries[0].Seq, 10)); got.Returned != 0 || got.LatestSeq != all.LatestSeq {
		t.Errorf("after it: %+v, want nothing", got)
	}
}

func TestPanelKeepsATravelersLines(t *testing.T) {
	w := panelWorld(t)
	now := time.Now().UTC()
	change(t, w, func(w *sim.World) error {
		for _, e := range []sim.ActionLogEntry{
			{ActionType: sim.ActionTypeWalked, Text: "Meeting House"},
			{ActionType: sim.ActionTypeSpoke, Text: "Needles and thread!"},
			{ActionType: sim.ActionTypePaid, Text: "stew", CounterpartyName: "Hannah Boggs", Amount: 3},
		} {
			e.ActorID, e.OccurredAt = travelerID, now
			if _, err := sim.AppendActionLogEntry(e).Fn(w); err != nil {
				return err
			}
		}
		w.Actors[travelerID].VisitorState.ExpiresAt = now.Add(-24 * time.Hour)
		return nil
	})
	want := []string{
		"act | Elias Drum the peddler arrives at the Meeting House.",
		"speech_npc | Elias Drum the peddler: Needles and thread!",
		"act | Elias Drum the peddler pays Hannah Boggs 3 coins for stew.",
	}
	wantLines(t, "the Room history while he is there", roomLines(t, w), want...)

	sendCmd(t, w, sim.TickVisitorCascade(sim.VisitorTickInputs{Now: now}))
	if w.Published().Actors[travelerID] != nil {
		t.Fatal("he has not left")
	}
	wantLines(t, "the Village tab after he has left", villageLines(t, w), want...)
	wantLines(t, "the Room history after he has left", roomLines(t, w), want...)

	// He comes back under the same id and another name on screen: the old lines stay.
	change(t, w, func(w *sim.World) error {
		w.Actors[travelerID] = &sim.Actor{ID: travelerID, DisplayName: "Elias Drum the peddler (2207)", Kind: sim.KindNPCShared, VisitorState: &sim.VisitorState{}}
		return nil
	})
	wantLines(t, "the Village tab on his next visit", villageLines(t, w), want...)
}

// A line keeps the name it was said under, and a player's line keeps the player's color.
func TestPanelNameIsTheOneAtTheTime(t *testing.T) {
	w := panelWorld(t)
	now := time.Now().UTC()
	say := func(id sim.ActorID, text string) {
		change(t, w, func(w *sim.World) error {
			_, err := sim.AppendActionLogEntry(sim.ActionLogEntry{ActorID: id, OccurredAt: now, ActionType: sim.ActionTypeSpoke, Text: text}).Fn(w)
			return err
		})
	}
	say("hannah", "Good day.")
	say("player", "And to you.")
	sendCmd(t, w, sim.SetActorDisplayName("hannah", "Hannah Thorne"))
	change(t, w, func(w *sim.World) error { w.Actors["player"].DisplayName = "Newname"; return nil })
	say("hannah", "I am wed.")
	say("ghost-7", "Boo.") // nobody has this id, so there is no name
	lines := []string{
		"speech_npc | Hannah Boggs: Good day.",
		"speech_player | Tester: And to you.",
		"speech_npc | Hannah Thorne: I am wed.",
	}
	wantLines(t, "the Room history", roomLines(t, w), lines...)
	wantLines(t, "the Village tab", villageLines(t, w), append(lines, "raw | ghost-7 — spoke: Boo.")...)
}
