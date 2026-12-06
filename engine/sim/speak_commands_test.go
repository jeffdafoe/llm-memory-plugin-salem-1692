package sim_test

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// speak_commands_test.go — sim-level coverage of the Speak Command's
// world-state validation, event emission, and bidirectional
// RecordInteraction matrix.
//
// Handler-level static validation (empty/length/control-char) lives in
// handlers/speak_test.go since it's tested through DecodeSpeakArgs +
// HandleSpeak. Subscriber tests (warrant minting) live in
// handlers/speech_reactor_test.go.

// buildSpeakTestWorld stands up a world with actors keyed by ID. Each
// actorSpec specifies kind, optional huddle membership, and optional
// MoveIntent presence (the walk-in-flight test toggles this on one
// actor). LoadWorld rebuilds actorsByHuddle from CurrentHuddleID so the
// peer set the Speak Command reads matches what tests assert against.
type actorSpec struct {
	id           sim.ActorID
	displayName  string
	kind         sim.ActorKind
	huddleID     sim.HuddleID
	moveInFlight bool
}

func buildSpeakTestWorld(t *testing.T, specs ...actorSpec) (*sim.World, func()) {
	t.Helper()
	repo, handles := mem.NewRepository()
	seed := make(map[sim.ActorID]*sim.Actor, len(specs))
	for _, s := range specs {
		a := &sim.Actor{
			ID:              s.id,
			DisplayName:     s.displayName,
			Kind:            s.kind,
			State:           sim.StateIdle,
			CurrentHuddleID: s.huddleID,
			RecentActions:   sim.NewRingBuffer[sim.Action](4),
		}
		if s.moveInFlight {
			// MoveIntent's contents are not the point — only its presence
			// (nil vs non-nil) gates the walk-in-flight reject. An empty
			// pointer is enough for the test, but build something
			// well-formed in case future Speak passes look at the fields.
			a.MoveIntent = &sim.MoveIntent{
				AttemptID: sim.MovementAttemptID(1),
			}
		}
		seed[s.id] = a
	}
	handles.Actors.Seed(seed)

	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	return w, func() { cancel(); <-done }
}

// captureSpoke registers a subscriber that records every emitted Spoke
// event into the returned slice. The Subscribe call routes through
// w.Send so it runs on the world goroutine — production wiring rule
// per the World.Subscribe doc: "call before World.Run or from inside a
// Command.Fn." Subscribers dispatch synchronously, so by the time the
// caller's w.Send(Speak(...)) returns the capture slice already
// reflects any emit from that command.
func captureSpoke(t *testing.T, w *sim.World) *[]sim.Spoke {
	t.Helper()
	var out []sim.Spoke
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if s, ok := evt.(*sim.Spoke); ok {
				out = append(out, *s) // value-copy: survives any caller mutation
			}
		}))
		return nil, nil
	}}); err != nil {
		t.Fatalf("captureSpoke subscribe: %v", err)
	}
	return &out
}

// --- TestSpeak_NoAudienceNPCRejected: an NPC speaking with no huddle peers is
// REJECTED (ZBBS-HOME-402). The line would reach no one; committing it only
// produced inert void lines and, at scale, the empty-room re-pitch storm. No
// Spoke event is emitted and no relationships are written. (PC no-audience
// speaks still commit — covered by TestSpeakTo_NoHuddle_AddresseeEmpty.)
func TestSpeak_NoAudienceNPCRejected(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared},
		// ezekiel exists but is in NO huddle (separate from hannah)
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared},
	)
	defer stop()

	captured := captureSpoke(t, w)
	at := time.Now().UTC()
	if _, err := w.Send(sim.Speak("hannah", "Anyone there?", at)); err == nil {
		t.Fatal("Speak with no audience: want rejection error, got nil")
	}
	if len(*captured) != 0 {
		t.Fatalf("Spoke events emitted = %d, want 0 (no-audience NPC speak rejected)", len(*captured))
	}

	// Rejected speak writes no relationships.
	snap := w.Published()
	if rel := snap.Actors["hannah"].Relationships; len(rel) != 0 {
		t.Errorf("hannah Relationships = %v, want empty", rel)
	}
	if rel := snap.Actors["ezekiel"].Relationships; len(rel) != 0 {
		t.Errorf("ezekiel Relationships = %v, want empty", rel)
	}
}

// --- TestSpeak_PCBystanderAudience (ZBBS-HOME-437): a co-present PC outside
// the speaker's huddle rides the Spoke as a wire-frame bystander
// (PCBystanderIDs) so its talk panel overhears the room. The engine audience
// (RecipientIDs) is untouched; a PC who IS a huddle peer stays a recipient
// (not a bystander); a PC in a different structure hears nothing.
func TestSpeak_PCBystanderAudience(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "pc-peer", displayName: "Wendy", kind: sim.KindPC, huddleID: "h1"},
		actorSpec{id: "pc-bystander", displayName: "Jefferey", kind: sim.KindPC},
		actorSpec{id: "pc-elsewhere", displayName: "Roger", kind: sim.KindPC},
	)
	defer stop()
	for id, structure := range map[sim.ActorID]sim.StructureID{
		"hannah": "tavern", "ezekiel": "tavern", "pc-peer": "tavern",
		"pc-bystander": "tavern", "pc-elsewhere": "inn",
	} {
		setActor(t, w, id, func(a *sim.Actor) { a.InsideStructureID = structure })
	}

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("hannah", "Fresh meat today.", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("Spoke events = %d, want 1", len(*captured))
	}
	got := (*captured)[0]
	if want := []sim.ActorID{"ezekiel", "pc-peer"}; !reflect.DeepEqual(got.RecipientIDs, want) {
		t.Errorf("RecipientIDs = %v, want %v (huddle peers only)", got.RecipientIDs, want)
	}
	if want := []sim.ActorID{"pc-bystander"}; !reflect.DeepEqual(got.PCBystanderIDs, want) {
		t.Errorf("PCBystanderIDs = %v, want %v (co-present non-peer PC only)", got.PCBystanderIDs, want)
	}
}

// --- TestSpeak_PCBystanderOutdoorRange (ZBBS-HOME-437): open-ground speech
// reaches a bystanding PC within OutdoorEarshotTiles (Chebyshev) and not one
// beyond it. An indoor PC never overhears outdoor speech — and neither does
// an outdoor PC whose conversational scope resolves to a loiter pin (it
// hears the stall, not the road; code_review).
func TestSpeak_PCBystanderOutdoorRange(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "pc-near", displayName: "Near", kind: sim.KindPC},
		actorSpec{id: "pc-far", displayName: "Far", kind: sim.KindPC},
		actorSpec{id: "pc-inside", displayName: "Inside", kind: sim.KindPC},
		actorSpec{id: "pc-stall", displayName: "Loiterer", kind: sim.KindPC},
	)
	defer stop()
	// A named stall whose loiter pin sits at WorldToTile(0,0) (per-instance
	// zero offsets). The loiter-scoped PC stands ON the pin; the speaker
	// stands 3 tiles east — outside the stall's AudienceScopeTiles (so the
	// speaker stays open-ground) but within earshot of every PC here.
	pin := sim.WorldToTile(0, 0)
	zero := 0
	sendT(t, w, sim.Command{Fn: func(world *sim.World) (any, error) {
		// ResolveLoiteringObject skips objects with a dangling asset_id, so
		// the stall needs a (minimal) asset on the world.
		world.Assets["a"] = &sim.Asset{ID: "a"}
		world.VillageObjects["stall"] = &sim.VillageObject{
			ID: "stall", DisplayName: "Stall", AssetID: "a",
			Pos: sim.WorldPos{X: 0, Y: 0}, LoiterOffsetX: &zero, LoiterOffsetY: &zero,
		}
		return nil, nil
	}})
	speakerPos := sim.TilePos{X: pin.X + 3, Y: pin.Y}
	setActor(t, w, "hannah", func(a *sim.Actor) { a.Pos = speakerPos })
	setActor(t, w, "pc-near", func(a *sim.Actor) { a.Pos = sim.TilePos{X: speakerPos.X + sim.OutdoorEarshotTiles, Y: speakerPos.Y} })
	setActor(t, w, "pc-far", func(a *sim.Actor) {
		a.Pos = sim.TilePos{X: speakerPos.X + sim.OutdoorEarshotTiles + 1, Y: speakerPos.Y}
	})
	setActor(t, w, "pc-inside", func(a *sim.Actor) {
		a.Pos = speakerPos
		a.InsideStructureID = "tavern"
	})
	setActor(t, w, "pc-stall", func(a *sim.Actor) { a.Pos = pin })

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("hannah", "Hail, the road.", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("Spoke events = %d, want 1", len(*captured))
	}
	got := (*captured)[0]
	if want := []sim.ActorID{"pc-near"}; !reflect.DeepEqual(got.PCBystanderIDs, want) {
		t.Errorf("PCBystanderIDs = %v, want %v (in earshot, open-ground scope only)", got.PCBystanderIDs, want)
	}
}

// --- TestSpeak_SinglePeerHuddle: one peer in huddle, both shared, both
// directions write. One Spoke event, RecipientIDs = [ezekiel].
func TestSpeak_SinglePeerHuddle(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	captured := captureSpoke(t, w)
	at := time.Now().UTC()
	if _, err := w.Send(sim.Speak("hannah", "Hello friend.", at)); err != nil {
		t.Fatalf("Speak: %v", err)
	}

	if len(*captured) != 1 {
		t.Fatalf("Spoke events = %d, want 1", len(*captured))
	}
	got := (*captured)[0]
	if got.HuddleID != "h1" {
		t.Errorf("HuddleID = %q, want h1", got.HuddleID)
	}
	if len(got.RecipientIDs) != 1 || got.RecipientIDs[0] != "ezekiel" {
		t.Errorf("RecipientIDs = %v, want [ezekiel]", got.RecipientIDs)
	}

	snap := w.Published()
	// Hannah speaks → "spoke" salient fact on her side toward ezekiel.
	hannah := snap.Actors["hannah"]
	if rel := hannah.Relationships["ezekiel"]; rel == nil {
		t.Fatal("hannah.Relationships[ezekiel] missing")
	} else if len(rel.SalientFacts) != 1 {
		t.Errorf("hannah→ezekiel SalientFacts = %d, want 1", len(rel.SalientFacts))
	} else if rel.SalientFacts[0].Kind != sim.InteractionSpoke {
		t.Errorf("hannah→ezekiel fact.Kind = %q, want Spoke", rel.SalientFacts[0].Kind)
	}
	// Ezekiel hears → "heard" salient fact on his side toward hannah.
	ezekiel := snap.Actors["ezekiel"]
	if rel := ezekiel.Relationships["hannah"]; rel == nil {
		t.Fatal("ezekiel.Relationships[hannah] missing")
	} else if len(rel.SalientFacts) != 1 {
		t.Errorf("ezekiel→hannah SalientFacts = %d, want 1", len(rel.SalientFacts))
	} else if rel.SalientFacts[0].Kind != sim.InteractionHeard {
		t.Errorf("ezekiel→hannah fact.Kind = %q, want Heard", rel.SalientFacts[0].Kind)
	}
}

// --- TestSpeak_ThreePeerHuddle: speaker + 3 peers in the same huddle.
// Three Spoke→Heard pairs (6 facts total when all 4 are shared).
// RecipientIDs is sorted by ActorID for deterministic ordering.
func TestSpeak_ThreePeerHuddle(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "carol", displayName: "Carol", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	captured := captureSpoke(t, w)
	at := time.Now().UTC()
	if _, err := w.Send(sim.Speak("hannah", "Greetings all.", at)); err != nil {
		t.Fatalf("Speak: %v", err)
	}

	if len(*captured) != 1 {
		t.Fatalf("Spoke events = %d, want 1", len(*captured))
	}
	got := (*captured)[0]
	// RecipientIDs must be sorted by ActorID, speaker excluded.
	wantIDs := []sim.ActorID{"alice", "bob", "carol"}
	if len(got.RecipientIDs) != len(wantIDs) {
		t.Fatalf("RecipientIDs len = %d, want %d", len(got.RecipientIDs), len(wantIDs))
	}
	for i, w := range wantIDs {
		if got.RecipientIDs[i] != w {
			t.Errorf("RecipientIDs[%d] = %q, want %q", i, got.RecipientIDs[i], w)
		}
	}
	// No self-warrant: speaker not in own RecipientIDs.
	for _, r := range got.RecipientIDs {
		if r == "hannah" {
			t.Errorf("speaker hannah in own RecipientIDs")
		}
	}

	// Hannah's Relationships should hold 3 Spoke facts (one per peer).
	snap := w.Published()
	hannah := snap.Actors["hannah"]
	if len(hannah.Relationships) != 3 {
		t.Errorf("hannah Relationships len = %d, want 3", len(hannah.Relationships))
	}
	for _, peerID := range wantIDs {
		rel := hannah.Relationships[peerID]
		if rel == nil {
			t.Errorf("hannah.Relationships[%s] missing", peerID)
			continue
		}
		if len(rel.SalientFacts) != 1 {
			t.Errorf("hannah→%s SalientFacts = %d, want 1", peerID, len(rel.SalientFacts))
		}
		// And each peer should have a single Heard fact toward hannah.
		peer := snap.Actors[peerID]
		prel := peer.Relationships["hannah"]
		if prel == nil {
			t.Errorf("%s.Relationships[hannah] missing", peerID)
			continue
		}
		if len(prel.SalientFacts) != 1 || prel.SalientFacts[0].Kind != sim.InteractionHeard {
			t.Errorf("%s→hannah facts = %+v, want one Heard", peerID, prel.SalientFacts)
		}
	}
}

// --- TestSpeak_KindNPCSharedGate_Matrix: persistence matrix from the
// design — 4 combinations of (speaker kind, peer kind). The
// KindNPCShared gate inside RecordInteraction filters writes on the
// rememberer side. Each case puts two actors in a huddle and verifies
// which side(s) actually wrote a SalientFact.
func TestSpeak_KindNPCSharedGate_Matrix(t *testing.T) {
	cases := []struct {
		name          string
		speakerKind   sim.ActorKind
		peerKind      sim.ActorKind
		speakerWrites bool // (speaker, peer, Spoke) persists?
		peerWrites    bool // (peer, speaker, Heard) persists?
	}{
		{"shared_shared", sim.KindNPCShared, sim.KindNPCShared, true, true},
		{"shared_stateful", sim.KindNPCShared, sim.KindNPCStateful, true, false},
		{"stateful_shared", sim.KindNPCStateful, sim.KindNPCShared, false, true},
		{"stateful_stateful", sim.KindNPCStateful, sim.KindNPCStateful, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildSpeakTestWorld(t,
				actorSpec{id: "s", displayName: "Speaker", kind: tc.speakerKind, huddleID: "h1"},
				actorSpec{id: "p", displayName: "Peer", kind: tc.peerKind, huddleID: "h1"},
			)
			defer stop()

			if _, err := w.Send(sim.Speak("s", "test", time.Now().UTC())); err != nil {
				t.Fatalf("Speak: %v", err)
			}
			snap := w.Published()
			speakerSideWrote := snap.Actors["s"].Relationships["p"] != nil
			peerSideWrote := snap.Actors["p"].Relationships["s"] != nil
			if speakerSideWrote != tc.speakerWrites {
				t.Errorf("speaker side wrote = %v, want %v", speakerSideWrote, tc.speakerWrites)
			}
			if peerSideWrote != tc.peerWrites {
				t.Errorf("peer side wrote = %v, want %v", peerSideWrote, tc.peerWrites)
			}
		})
	}
}

// TestSpeak_ContactLedgerIgnoresTheRelationshipKindGate is the LLM-547 mirror of
// TestSpeak_KindNPCSharedGate_Matrix above, and the two are meant to be read
// together: the SAME four kind pairings that make the relationship write drop out
// must ALL credit the contact ledger — the speaker's side of it (LLM-1253).
//
// This is the ticket's load-bearing design decision, so it gets a test rather
// than a comment. RecordInteraction is gated to KindNPCShared because a stateful
// NPC gets its per-peer continuity from its own VA's memory — correct for what
// that gate does, and exactly wrong here. The constable who prompted this ticket
// and the innkeeper who prompted LLM-546 are BOTH stateful; under the
// relationship gate neither would have been told anything. Widening that gate
// would have dragged salient facts and nightly consolidation onto stateful NPCs,
// so the ledger is a separate pass over the same peer set instead.
//
// If someone later "tidies" the two loops in sim.Speak into one, this fails for
// three of the four pairings.
func TestSpeak_ContactLedgerIgnoresTheRelationshipKindGate(t *testing.T) {
	kinds := []struct {
		name        string
		speakerKind sim.ActorKind
		peerKind    sim.ActorKind
	}{
		{"shared_shared", sim.KindNPCShared, sim.KindNPCShared},
		{"shared_stateful", sim.KindNPCShared, sim.KindNPCStateful},
		{"stateful_shared", sim.KindNPCStateful, sim.KindNPCShared},
		{"stateful_stateful", sim.KindNPCStateful, sim.KindNPCStateful},
	}
	for _, tc := range kinds {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildSpeakTestWorld(t,
				actorSpec{id: "s", displayName: "Speaker", kind: tc.speakerKind, huddleID: "h1"},
				actorSpec{id: "p", displayName: "Peer", kind: tc.peerKind, huddleID: "h1"},
			)
			defer stop()

			now := time.Now().UTC()
			if _, err := w.Send(sim.Speak("s", "test", now)); err != nil {
				t.Fatalf("Speak: %v", err)
			}
			snap := w.Published()
			// Read once the talk has gone quiet. Only the speaker is credited: the
			// peer was spoken to and said nothing (LLM-1253).
			now = now.Add(10 * time.Minute)
			if tier, _ := snap.ContactTierFor("s", "p", now); tier != sim.ContactTierBrakeQuiet {
				t.Errorf("speaker→peer tier = %v, want ContactTierBrakeQuiet — the contact ledger must "+
					"credit every kind pairing, unlike the relationship write", tier)
			}
			if tier, _ := snap.ContactTierFor("p", "s", now); tier != sim.ContactTierNone {
				t.Errorf("peer→speaker tier = %v, want ContactTierNone — being spoken to is not having your word", tier)
			}
		})
	}
}

// TestSpeak_ContactLedgerCreditsOnlyThePersonSpokenTo (LLM-1196) — a bystander has
// not been talked with.
//
// The live case: Anne Walker spoke twice to her employer while a player stood by.
// When he said his first hello an hour later, her scene said the two of them had
// little left unsaid, and she walked out without a word.
func TestSpeak_ContactLedgerCreditsOnlyThePersonSpokenTo(t *testing.T) {
	cases := []struct {
		name       string
		to         string
		text       string
		wantSpoken bool
	}{
		{"said to the employer", "Ezekiel Crane", "I'll step out and back sharp.", true},
		{"said to nobody in a crowd", "", "The fire wants wood.", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildSpeakTestWorld(t,
				actorSpec{id: "anne", displayName: "Anne Walker", kind: sim.KindNPCShared, huddleID: "h1"},
				actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCStateful, huddleID: "h1"},
				actorSpec{id: "player", displayName: "Jefferey", kind: sim.KindPC, huddleID: "h1"},
			)
			defer stop()

			at := time.Now().UTC()
			if _, err := w.Send(sim.SpeakTo("anne", tc.text, tc.to, nil, true, at)); err != nil {
				t.Fatalf("SpeakTo: %v", err)
			}
			// Read once the talk has gone quiet, so it counts as history.
			snap, later := w.Published(), at.Add(10*time.Minute)
			wantEzekiel := sim.ContactTierNone
			if tc.wantSpoken {
				wantEzekiel = sim.ContactTierBrakeQuiet
			}
			if tier, _ := snap.ContactTierFor("anne", "ezekiel", later); tier != wantEzekiel {
				t.Errorf("anne→ezekiel tier = %v, want %v", tier, wantEzekiel)
			}
			// Ezekiel was spoken to and did not answer, so nothing is on his side
			// (LLM-1253).
			for _, pair := range [][2]sim.ActorID{{"ezekiel", "anne"}, {"anne", "player"}, {"player", "anne"}, {"ezekiel", "player"}} {
				if tier, _ := snap.ContactTierFor(pair[0], pair[1], later); tier != sim.ContactTierNone {
					t.Errorf("%s→%s tier = %v, want ContactTierNone — he only overheard", pair[0], pair[1], tier)
				}
			}
		})
	}
}

// TestSpeak_FirstHelloIsNotHistory replays Anne Walker's evening (LLM-1196) through
// real Speak commits: two lines to her employer with a player standing by, then the
// player's first hello, which must reach her with no "had your word" line beside it.
func TestSpeak_FirstHelloIsNotHistory(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "anne", displayName: "Anne Walker", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCStateful, huddleID: "h1"},
		actorSpec{id: "player", displayName: "Jefferey", kind: sim.KindPC, huddleID: "h1"},
	)
	defer stop()

	now := time.Now().UTC()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["anne"].Acquaintances = map[string]sim.Acquaintance{"Jefferey": {}}
		// Present at the keyboard, or her scene only says he has stepped away.
		world.Actors["player"].LastPCSeenAt = &now
		world.Huddles["h1"] = &sim.Huddle{
			ID:             "h1",
			Members:        map[sim.ActorID]struct{}{"anne": {}, "ezekiel": {}, "player": {}},
			StartedAt:      now,
			LastActivityAt: now,
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	for _, line := range []struct {
		by   sim.ActorID
		to   string
		text string
		ago  time.Duration
	}{
		{"anne", "Ezekiel Crane", "I'll not leave the forge mid-task.", 70 * time.Minute},
		{"anne", "Ezekiel Crane", "Then I'll step out and back sharp.", 60 * time.Minute},
		{"player", "Anne Walker", "Hi Anne, why are you here so late?", 0},
	} {
		if _, err := w.Send(sim.SpeakTo(line.by, line.text, line.to, nil, true, now.Add(-line.ago))); err != nil {
			t.Fatalf("SpeakTo %q: %v", line.text, err)
		}
	}

	// The hello itself is on record (on the player's side, since he said it), so
	// the silence below is the live talk being left out, not a missing credit.
	if rec := w.Published().ContactLedger["player"]["anne"]; rec == nil || len(rec.At) != 1 {
		t.Fatalf("player→anne record = %+v, want exactly the hello", rec)
	}
	got := perception.Render(perception.Build(w.Published(), "anne", nil), perception.DefaultRenderConfig())
	if strings.Contains(got.EphemeralText, "your word with Jefferey") {
		t.Errorf("Anne is told she already talked with a player who has just said his first hello:\n%s", got.EphemeralText)
	}
	if strings.Contains(got.EphemeralText, "Jefferey has stepped away") {
		t.Errorf("the player does not count as present, so the check above proves nothing:\n%s", got.EphemeralText)
	}
}

// TestSpeak_ContactLedgerReachesPerception is the end-to-end seam: a REAL Speak
// commit, then perception built off the PUBLISHED snapshot, asserting the
// rendered sentence.
//
// Everything else about this feature is tested on one side of the republish or
// the other — ledger writes against the world, tiers and prose against
// hand-built snapshot fixtures. Both sets stay green if the publish step drops
// ContactLedger or either window, and the village goes quiet with nothing
// failing. This is the test that notices. (code_review, LLM-547.)
func TestSpeak_ContactLedgerReachesPerception(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "s", displayName: "Gideon Marsh", kind: sim.KindNPCStateful, huddleID: "h1"},
		actorSpec{id: "p", displayName: "Prudence Ward", kind: sim.KindNPCStateful, huddleID: "h1"},
	)
	defer stop()

	// The speaker must KNOW the listener by name, or the contact line is
	// withheld along with the name (an unacquainted peer renders as "a stranger",
	// and this line cannot say "a stranger" — it must carry the verbatim
	// DisplayName resolveAddressee matches on).
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["s"].Acquaintances = map[string]sim.Acquaintance{"Prudence Ward": {}}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed acquaintance: %v", err)
	}

	now := time.Now().UTC()
	// buildSpeakTestWorld stamps CurrentHuddleID on the actors but mints no
	// Huddle: Speak reaches its peers through actorsByHuddle, which needs only
	// the actor field. Perception reads snap.Huddles, so the huddle has to exist
	// for the two to be co-present in a built scene — which is the entire point
	// of this test.
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Huddles["h1"] = &sim.Huddle{
			ID:             "h1",
			Members:        map[sim.ActorID]struct{}{"s": {}, "p": {}},
			StartedAt:      now,
			LastActivityAt: now,
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed huddle: %v", err)
	}

	// Spoken ten minutes ago, so the talk is over and reads as history.
	if _, err := w.Send(sim.Speak("s", "Goodwife Ward, good day to you.", now.Add(-10*time.Minute))); err != nil {
		t.Fatalf("Speak: %v", err)
	}

	snap := w.Published()
	// The windows must survive publish too — perception cannot reach back into
	// live World.Settings, so a dropped window silently collapses every pair to
	// ContactTierNone.
	if snap.ContactRecallHorizon <= 0 || snap.ContactBrakeWindow <= 0 {
		t.Fatalf("published windows = brake %v, horizon %v — both must ride the snapshot",
			snap.ContactBrakeWindow, snap.ContactRecallHorizon)
	}

	got := perception.Render(perception.Build(snap, "s", nil), perception.DefaultRenderConfig())
	// EphemeralText carries "## Around you" — the contact line is per-tick
	// decision support, not durable history the adapter replays. The speaker is
	// on no round, so the phrasing is the bare time form rather than "this round".
	const want = "You had your word with Prudence Ward a short while ago."
	if !strings.Contains(got.EphemeralText, want) {
		t.Errorf("the speaker's prompt does not carry the contact line.\nwant substring: %q\ngot:\n%s", want, got.EphemeralText)
	}
}

// TestSpeak_BeingSpokenToIsNotHavingYourWord replays the LLM-1253 live case
// through real Speak commits. The smith spoke to the constable twice and the
// constable never answered. Then the constable arrives at the forge: his scene
// must not say he has had his word with the smith. Live it said "twice already
// this round — there was little left unsaid", and he walked off without raising
// the matter he had come about.
func TestSpeak_BeingSpokenToIsNotHavingYourWord(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "gideon", displayName: "Gideon Marsh", kind: sim.KindNPCStateful, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCStateful, huddleID: "h1"},
	)
	defer stop()

	now := time.Now().UTC()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["gideon"].Acquaintances = map[string]sim.Acquaintance{"Ezekiel Crane": {}}
		world.Huddles["h1"] = &sim.Huddle{
			ID:             "h1",
			Members:        map[sim.ActorID]struct{}{"gideon": {}, "ezekiel": {}},
			StartedAt:      now,
			LastActivityAt: now,
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	for _, ago := range []time.Duration{60 * time.Minute, 11 * time.Minute} {
		if _, err := w.Send(sim.SpeakTo("ezekiel", "Constable, what brings you to my bench?", "Gideon Marsh", nil, true, now.Add(-ago))); err != nil {
			t.Fatalf("SpeakTo: %v", err)
		}
	}

	snap := w.Published()
	if tier, _ := snap.ContactTierFor("ezekiel", "gideon", now); tier != sim.ContactTierBrakeWeighted {
		t.Fatalf("ezekiel→gideon tier = %v, want ContactTierBrakeWeighted — the smith did speak twice, "+
			"so without it the check below proves nothing", tier)
	}
	got := perception.Render(perception.Build(snap, "gideon", nil), perception.DefaultRenderConfig())
	if strings.Contains(got.EphemeralText, "your word with Ezekiel Crane") {
		t.Errorf("the constable is told he had his word with a smith he never spoke to:\n%s", got.EphemeralText)
	}
}

// TestSpeak_AlternatingExchangeIsOneTalkEach is the regression code_review caught
// in LLM-1253. With only the speaker credited, A's two lines in A, B, A are eight
// minutes apart, past the five-minute same-talk window, although the talk never
// stopped. B's line must keep A's talk open. While the exchange is live neither
// side has a finished talk; once it goes quiet each has exactly one; a silent
// listener has none.
func TestSpeak_AlternatingExchangeIsOneTalkEach(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "a", displayName: "Gideon Marsh", kind: sim.KindNPCStateful, huddleID: "h1"},
		actorSpec{id: "b", displayName: "Josiah Thorne", kind: sim.KindNPCStateful, huddleID: "h1"},
		actorSpec{id: "c", displayName: "Prudence Ward", kind: sim.KindNPCStateful, huddleID: "h1"},
	)
	defer stop()

	start := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	for _, line := range []struct {
		by, to string
		at     time.Duration
	}{
		{"a", "Josiah Thorne", 0},
		{"b", "Gideon Marsh", 4 * time.Minute},
		{"a", "Josiah Thorne", 8 * time.Minute},
	} {
		if _, err := w.Send(sim.SpeakTo(sim.ActorID(line.by), "A word.", line.to, nil, true, start.Add(line.at))); err != nil {
			t.Fatalf("SpeakTo by %s: %v", line.by, err)
		}
	}
	snap := w.Published()

	live := start.Add(9 * time.Minute)
	for _, pair := range [][2]sim.ActorID{{"a", "b"}, {"b", "a"}} {
		if tier, _ := snap.ContactTierFor(pair[0], pair[1], live); tier != sim.ContactTierNone {
			t.Errorf("while live: %s→%s tier = %v, want ContactTierNone — the talk is still going on", pair[0], pair[1], tier)
		}
	}

	quiet := start.Add(30 * time.Minute)
	for _, pair := range [][2]sim.ActorID{{"a", "b"}, {"b", "a"}} {
		if tier, n := snap.ContactTierFor(pair[0], pair[1], quiet); tier != sim.ContactTierBrakeQuiet || n != 1 {
			t.Errorf("after: %s→%s = %v (%d talks), want ContactTierBrakeQuiet with one talk", pair[0], pair[1], tier, n)
		}
	}
	for _, pair := range [][2]sim.ActorID{{"c", "a"}, {"c", "b"}} {
		if tier, _ := snap.ContactTierFor(pair[0], pair[1], quiet); tier != sim.ContactTierNone {
			t.Errorf("%s→%s tier = %v, want ContactTierNone — she said nothing", pair[0], pair[1], tier)
		}
	}
}

// --- TestSpeak_WalkInFlight_Rejected: actor.MoveIntent != nil rejects.
// The error message should mention "walking" so the model can read it.
func TestSpeak_WalkInFlight_Rejected(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1", moveInFlight: true},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	captured := captureSpoke(t, w)
	at := time.Now().UTC()
	_, err := w.Send(sim.Speak("hannah", "On my way.", at))
	if err == nil {
		t.Fatal("Speak: want error for walk-in-flight, got nil")
	}
	if !strings.Contains(err.Error(), "walking") {
		t.Errorf("error message lacks 'walking' guidance: %v", err)
	}
	if len(*captured) != 0 {
		t.Errorf("Spoke event emitted on rejected speak: %v", *captured)
	}
	// No relationship writes either.
	snap := w.Published()
	if len(snap.Actors["hannah"].Relationships) != 0 {
		t.Errorf("hannah Relationships after reject: %v", snap.Actors["hannah"].Relationships)
	}
}

// --- TestSpeak_VocativeStale_Rejected: speech addresses someone who
// exists in the world but is NOT in the speaker's current huddle.
// Reject with a "no longer in your conversation" message.
func TestSpeak_VocativeStale_Rejected(t *testing.T) {
	// Hannah & Bob are in the huddle. Ezekiel exists but is not in the
	// huddle. The model addresses Ezekiel in vocative position.
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared}, // NOT in huddle
	)
	defer stop()

	captured := captureSpoke(t, w)
	_, err := w.Send(sim.Speak("hannah", "Ezekiel, you look hungry.", time.Now().UTC()))
	if err == nil {
		t.Fatal("Speak: want error for vocative-stale, got nil")
	}
	if !strings.Contains(err.Error(), "Ezekiel") {
		t.Errorf("error message should name the absent actor; got: %v", err)
	}
	if !strings.Contains(err.Error(), "no longer in your conversation") {
		t.Errorf("error message lacks expected guidance: %v", err)
	}
	if len(*captured) != 0 {
		t.Errorf("Spoke emitted on rejected speak: %v", *captured)
	}
}

// --- TestSpeak_PCWalkInFlight_NotRejected: a PC is EXEMPT from the
// walk-in-flight gate (ZBBS-WORK-360). The gate disciplines an NPC LLM;
// a human player may type while their avatar walks. Same setup as
// TestSpeak_WalkInFlight_Rejected but with a PC speaker — the speak
// commits and reaches the huddle instead of 422'ing.
func TestSpeak_PCWalkInFlight_NotRejected(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "jeff", displayName: "Jeff", kind: sim.KindPC, huddleID: "h1", moveInFlight: true},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("jeff", "On my way — wait there.", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v (PC must be exempt from the walk-in-flight gate)", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("Spoke events = %d, want 1", len(*captured))
	}
	if got := (*captured)[0]; len(got.RecipientIDs) != 1 || got.RecipientIDs[0] != "ezekiel" {
		t.Errorf("RecipientIDs = %v, want [ezekiel]", got.RecipientIDs)
	}
}

// --- TestSpeak_PCVocativeStale_NotRejected: a PC is EXEMPT from the
// vocative stale-addressee gate (ZBBS-WORK-360). A player may call out to
// someone they can see even if that actor isn't a huddle peer (e.g. an
// asleep keeper). Same setup as TestSpeak_VocativeStale_Rejected but with
// a PC speaker — the speak commits, reaching whoever IS in the huddle.
func TestSpeak_PCVocativeStale_NotRejected(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "jeff", displayName: "Jeff", kind: sim.KindPC, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared}, // NOT in huddle
	)
	defer stop()

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("jeff", "Ezekiel, are you awake?", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v (PC must be exempt from the vocative gate)", err)
	}
	if len(*captured) != 1 {
		t.Errorf("Spoke events = %d, want 1", len(*captured))
	}
}

// --- TestSpeak_VocativeNonStale_PeerInHuddle: addressing a peer who IS
// in the huddle is fine.
func TestSpeak_VocativeNonStale_PeerInHuddle(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("hannah", "Ezekiel, you look hungry.", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v (expected success — peer is in huddle)", err)
	}
	if len(*captured) != 1 {
		t.Errorf("Spoke events = %d, want 1", len(*captured))
	}
}

// --- TestSpeak_VocativeNonStale_PeerSharesAbsenteeFirstName: a peer and
// an absent actor share a first name (LLM-872: Nathaniel Pratt the carter
// in the room, the resident Nathaniel Cole away). "Nathaniel, ..." is
// answered by the peer, so it commits and resolves to the peer.
func TestSpeak_VocativeNonStale_PeerSharesAbsenteeFirstName(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "josiah", displayName: "Josiah Thorne", kind: sim.KindNPCStateful, huddleID: "h1"},
		actorSpec{id: "pratt", displayName: "Nathaniel Pratt the carter", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "cole", displayName: "Nathaniel Cole", kind: sim.KindNPCShared}, // NOT in huddle
	)
	defer stop()

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("josiah", "Nathaniel, eleven coin is more than I can pay.", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v (expected success — a present peer answers to the name)", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("Spoke events = %d, want 1", len(*captured))
	}
	if got := (*captured)[0].AddressedID; got != "pratt" {
		t.Errorf("AddressedID = %q, want pratt", got)
	}
}

// --- TestSpeak_VocativeStale_SharedFirstNameBothAbsent: when no peer
// answers to the name, every absent namesake is still flagged.
func TestSpeak_VocativeStale_SharedFirstNameBothAbsent(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "josiah", displayName: "Josiah Thorne", kind: sim.KindNPCStateful, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "pratt", displayName: "Nathaniel Pratt the carter", kind: sim.KindNPCShared}, // NOT in huddle
		actorSpec{id: "cole", displayName: "Nathaniel Cole", kind: sim.KindNPCShared},              // NOT in huddle
	)
	defer stop()

	captured := captureSpoke(t, w)
	_, err := w.Send(sim.Speak("josiah", "Nathaniel, eleven coin is more than I can pay.", time.Now().UTC()))
	if err == nil {
		t.Fatal("Speak: want error for vocative-stale, got nil")
	}
	if !strings.Contains(err.Error(), "Nathaniel Cole and Nathaniel Pratt the carter") {
		t.Errorf("error should name both absent namesakes; got: %v", err)
	}
	if len(*captured) != 0 {
		t.Errorf("Spoke emitted on rejected speak: %v", *captured)
	}
}

// --- TestSpeak_VocativeNonStale_NonVocativeReference: mid-sentence
// reference to an absent person is NOT vocative and should NOT reject.
// "I told Ezekiel to be careful" passes; "Ezekiel, ..." would not.
func TestSpeak_VocativeNonStale_NonVocativeReference(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared}, // absent
	)
	defer stop()

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("hannah", "I told Ezekiel to be careful.", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v (expected success — non-vocative reference)", err)
	}
	if len(*captured) != 1 {
		t.Errorf("Spoke events = %d, want 1", len(*captured))
	}
}

// --- TestSpeak_VocativeStale_GreetingDoesNotFalsePositive: a stray
// capitalized salutation ("Hello, friend") at sentence start triggers
// the vocative regex but the candidate doesn't match any actor → no
// reject. Documents the false-positive avoidance.
func TestSpeak_VocativeStale_GreetingDoesNotFalsePositive(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("hannah", "Hello, friend.", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v", err)
	}
	if len(*captured) != 1 {
		t.Errorf("Spoke events = %d, want 1", len(*captured))
	}
}

// --- TestSpeak_NoSelfWarrant_RecipientsExcludeSpeaker: ensure that
// even if the index ever contained the speaker, RecipientIDs excludes
// them. Belt-and-braces.
func TestSpeak_NoSelfRecipient(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	captured := captureSpoke(t, w)
	if _, err := w.Send(sim.Speak("hannah", "Greetings.", time.Now().UTC())); err != nil {
		t.Fatalf("Speak: %v", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("Spoke events = %d, want 1", len(*captured))
	}
	for _, r := range (*captured)[0].RecipientIDs {
		if r == "hannah" {
			t.Errorf("self in RecipientIDs: %v", (*captured)[0].RecipientIDs)
		}
	}
}

// --- TestSpeak_UnknownSpeaker: speakerID not in w.Actors errors.
func TestSpeak_UnknownSpeaker(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared},
	)
	defer stop()
	_, err := w.Send(sim.Speak("ghost", "boo", time.Now().UTC()))
	if err == nil {
		t.Fatal("Speak: want error for unknown speaker, got nil")
	}
	if !strings.Contains(err.Error(), "not in world") {
		t.Errorf("error message = %v, want 'not in world'", err)
	}
}

// --- TestSpeak_AtTimeOnRelationshipFact: the `at` passed to Speak is
// the timestamp on every SalientFact written. Verifies temporal
// alignment between the Spoke event and the relationship writes.
func TestSpeak_AtTimeOnRelationshipFact(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	at := time.Date(2026, 5, 15, 12, 30, 45, 0, time.UTC)
	if _, err := w.Send(sim.Speak("hannah", "Test", at)); err != nil {
		t.Fatalf("Speak: %v", err)
	}
	snap := w.Published()
	rel := snap.Actors["hannah"].Relationships["bob"]
	if rel == nil {
		t.Fatal("hannah.Relationships[bob] missing")
	}
	if len(rel.SalientFacts) != 1 {
		t.Fatalf("SalientFacts = %d, want 1", len(rel.SalientFacts))
	}
	if !rel.SalientFacts[0].At.Equal(at) {
		t.Errorf("SalientFact.At = %v, want %v", rel.SalientFacts[0].At, at)
	}
}

// --- TestSpeak_ErrorIsNotEvent: a rejected speak must not emit Spoke
// (defensive — covers walk-in-flight + vocative-stale paths).
func TestSpeak_RejectionEmitsNoSpoke(t *testing.T) {
	cases := []struct {
		name string
		set  func(t *testing.T) (*sim.World, func(), sim.ActorID, string)
	}{
		{
			name: "walk_in_flight",
			set: func(t *testing.T) (*sim.World, func(), sim.ActorID, string) {
				w, stop := buildSpeakTestWorld(t,
					actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1", moveInFlight: true},
					actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
				)
				return w, stop, "hannah", "On the way."
			},
		},
		{
			name: "vocative_stale",
			set: func(t *testing.T) (*sim.World, func(), sim.ActorID, string) {
				w, stop := buildSpeakTestWorld(t,
					actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
					actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
					actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared},
				)
				return w, stop, "hannah", "Ezekiel, where are you?"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, speakerID, text := tc.set(t)
			defer stop()
			captured := captureSpoke(t, w)
			_, err := w.Send(sim.Speak(speakerID, text, time.Now().UTC()))
			if err == nil {
				t.Fatal("Speak: want error, got nil")
			}
			if len(*captured) != 0 {
				t.Errorf("Spoke events emitted on reject: %d", len(*captured))
			}
		})
	}
}

// --- TestSpeak_SortedAbsenteeList: when two absent actors are
// addressed, the error message lists them deterministically (sorted).
func TestSpeak_SortedAbsenteeList(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "ezekiel", displayName: "Ezekiel Crane", kind: sim.KindNPCShared},
		actorSpec{id: "alice", displayName: "Alice Stone", kind: sim.KindNPCShared},
	)
	defer stop()

	_, err := w.Send(sim.Speak("hannah", "Ezekiel, please leave. Alice, you too.", time.Now().UTC()))
	if err == nil {
		t.Fatal("Speak: want error, got nil")
	}
	// "Alice Stone" sorts before "Ezekiel Crane". Both names must appear.
	msg := err.Error()
	if !strings.Contains(msg, "Alice Stone") {
		t.Errorf("error msg missing Alice Stone: %v", err)
	}
	if !strings.Contains(msg, "Ezekiel Crane") {
		t.Errorf("error msg missing Ezekiel Crane: %v", err)
	}
	aliceIdx := strings.Index(msg, "Alice Stone")
	ezekielIdx := strings.Index(msg, "Ezekiel Crane")
	if aliceIdx > ezekielIdx {
		t.Errorf("absentees not sorted: %q", msg)
	}
}

// --- TestSpeak_LastInteractionAtBumps: after Speak, the Relationship
// row's InteractionCount and LastInteractionAt advance.
func TestSpeak_LastInteractionAtBumps(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	first := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	if _, err := w.Send(sim.Speak("hannah", "Hi.", first)); err != nil {
		t.Fatalf("Speak first: %v", err)
	}
	second := first.Add(time.Minute)
	if _, err := w.Send(sim.Speak("hannah", "Still here.", second)); err != nil {
		t.Fatalf("Speak second: %v", err)
	}
	snap := w.Published()
	rel := snap.Actors["hannah"].Relationships["bob"]
	if rel == nil {
		t.Fatal("hannah.Relationships[bob] missing")
	}
	if rel.InteractionCount != 2 {
		t.Errorf("InteractionCount = %d, want 2", rel.InteractionCount)
	}
	if rel.LastInteractionAt == nil || !rel.LastInteractionAt.Equal(second) {
		t.Errorf("LastInteractionAt = %v, want %v", rel.LastInteractionAt, second)
	}
	if len(rel.SalientFacts) != 2 {
		t.Errorf("SalientFacts len = %d, want 2", len(rel.SalientFacts))
	}
}

// --- assertion helper: assert sorted ActorID slice equals expectation
// without depending on sort import in every test.
func assertSortedActorIDs(t *testing.T, got, want []sim.ActorID) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("len = %d, want %d", len(got), len(want))
		return
	}
	sorted := append([]sim.ActorID(nil), got...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	for i := range got {
		if got[i] != sorted[i] {
			t.Errorf("[%d] = %q, but sorted = %q (input not sorted)", i, got[i], sorted[i])
			return
		}
		if got[i] != want[i] {
			t.Errorf("[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// --- TestSpeak_RecipientIDsOrderedDeterministically: multiple speak calls
// to the same huddle produce the same sorted RecipientIDs every time.
func TestSpeak_RecipientIDsOrderedDeterministically(t *testing.T) {
	w, stop := buildSpeakTestWorld(t,
		actorSpec{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "zelda", displayName: "Zelda", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1"},
		actorSpec{id: "carol", displayName: "Carol", kind: sim.KindNPCShared, huddleID: "h1"},
	)
	defer stop()

	captured := captureSpoke(t, w)
	for i := 0; i < 3; i++ {
		if _, err := w.Send(sim.Speak("hannah", "msg", time.Now().UTC())); err != nil {
			t.Fatalf("Speak[%d]: %v", i, err)
		}
	}
	if len(*captured) != 3 {
		t.Fatalf("Spoke events = %d, want 3", len(*captured))
	}
	want := []sim.ActorID{"alice", "carol", "zelda"}
	for i, evt := range *captured {
		assertSortedActorIDs(t, evt.RecipientIDs, want)
		if t.Failed() {
			t.Fatalf("Spoke[%d] RecipientIDs not as expected", i)
		}
	}
}
