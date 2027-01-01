package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// store_guest_golden_test.go — LLM-1702: the guest of the store room and a player at his tray.

// It is not among perceptionScenarios: what those tests ask of every prompt (the own name, the
// purse, the court) is in sections that he does not have.

const storeGuestPrompt = `You are Abel Test.

Abel Test goes from village to village and tries out trays.

He speaks low, in short sentences.

You have come through Salem a few times before. You know Anne Hale here — you last saw them some days back. She is quick with the tiles, and asked after the burying ground.

# Your turn

## Since your last turn
1. Anne Hale said: "Who was he?" (just now)


## Around you
You sit at the table in the store room of the Tavern, behind an old blanket, by the light of one candle. Your tray of tiles lies on the table. With you is Anne Hale. Nobody else can hear you.

## Recent conversation here
- You said (3m ago): An old man had it before me.


Tell nothing new of the old man.

If you have something to say, say it with speak, in one to three short sentences. Else call done.
`

func storeGuestIsAskedAboutTheTray() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	at := time.Date(2027, 1, 9, 1, 30, 0, 0, time.UTC)
	seen, evening := at.Add(-time.Minute), 20*60+30
	guest := &sim.ActorSnapshot{
		DisplayName: "Abel Test", Kind: sim.KindNPCShared, State: sim.StateIdle, InsideStructureID: "tavern", InsideRoomID: 17,
		CurrentHuddleID: "h1", Needs: map[sim.NeedKey]int{"hunger": 0, "tiredness": 0},
		Acquaintances: map[string]sim.Acquaintance{"Anne Hale": {}},
		VisitorState:  &sim.VisitorState{Archetype: sim.StoreGuestArchetype, ExpiresAt: at.Add(36 * time.Hour), Phase: sim.VisitorPhaseArriving},
		Returner: &sim.ReturnerSnapshot{VisitCount: 3, KnownHere: []sim.ReturnerKnownPC{
			{PCActorID: "anne", DisplayName: "Anne Hale", Recency: sim.RecencyTier(1), Summary: "She is quick with the tiles, and asked after the burying ground."}}},
	}
	anne := &sim.ActorSnapshot{DisplayName: "Anne Hale", Kind: sim.KindPC, LoginUsername: "anne", State: sim.StateIdle,
		InsideStructureID: "tavern", InsideRoomID: 17, CurrentHuddleID: "h1", LastPCSeenAt: &seen}
	snap := &sim.Snapshot{
		PublishedAt: at, LocalMinuteOfDay: &evening,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{sim.StoreGuestID: guest, "anne": anne},
		Structures: map[sim.StructureID]*sim.Structure{"tavern": {ID: "tavern", DisplayName: "Tavern", Rooms: []*sim.Room{
			{ID: 1, StructureID: "tavern", Kind: sim.RoomKindCommon, Name: "common"},
			{ID: 17, StructureID: "tavern", Kind: sim.RoomKindStore, Name: "store"}}}},
		Huddles: map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", StructureID: "tavern", RoomID: 17, StartedAt: at.Add(-10 * time.Minute), LastActivityAt: at,
			Members: map[sim.ActorID]struct{}{sim.StoreGuestID: {}, "anne": {}},
			RecentUtterances: []sim.Utterance{
				{SpeakerID: sim.StoreGuestID, SpeakerName: "Abel Test", Text: "An old man had it before me.", At: at.Add(-3 * time.Minute), SpeechID: 1},
				{SpeakerID: "anne", SpeakerName: "Anne Hale", Text: "Who was he?", At: at, SpeechID: 2},
			}}},
		Texts: map[sim.TextKey]string{
			{Group: sim.StoreGuestTexts, Index: 1, Language: "en"}: "Abel Test",
			{Group: sim.StoreGuestTexts, Index: 2, Language: "en"}: "Abel Test goes from village to village and tries out trays.",
			{Group: sim.StoreGuestTexts, Index: 3, Language: "en"}: "He speaks low, in short sentences.",
			{Group: sim.StoreGuestTexts, Index: 6, Language: "en"}: "Tell nothing new of the old man.",
		},
	}
	return snap, sim.StoreGuestID, []sim.WarrantMeta{{TriggerActorID: "anne", SourceActorID: "anne", HuddleID: "h1", OccurredAt: at,
		Reason: sim.PCSpeechWarrantReason{SpeechID: 2, Speaker: "anne", Excerpt: "Who was he?"}}}
}

func TestStoreGuestPrompt(t *testing.T) {
	snap, id, warrants := storeGuestIsAskedAboutTheTray()
	if out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig())); strings.TrimSpace(out) != strings.TrimSpace(storeGuestPrompt) {
		t.Errorf("the prompt is:\n%s", out)
	}
}
