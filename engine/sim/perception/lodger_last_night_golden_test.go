package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// lodger_last_night_golden_test.go — LLM-1501. A keeper beside a lodger in the last
// night of the stay: at the tavern the page offers a renewal and spells out the sell
// call; before the court, where sell is withheld, it keeps only the fact. The tavern
// scenario in the list also goes before the court in TestNoTradeToolIsNamedAtCourt.
//
// LLM-1504 adds the two states where the section said what is not so: the guest's own
// offer waits for the keeper's answer, and the two meet in another house.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "keeper_lodger_last_night",
			summary: "Ezekiel Crane is in the last night of his stay at John Ellis's tavern and nothing is arranged for the next " +
				"(LLM-1501). The golden pins the renewal offer under '## Already lodging with you', with the sell call spelled out. " +
				"Contrast keeper_lodger_last_night_at_court.",
			build: keeperLodgerLastNight,
		},
		perceptionScenario{
			name: "keeper_lodger_last_night_at_court",
			summary: "LLM-1501: John Ellis and his lodger Ezekiel Crane, whose stay ends today, both in the Meeting House while the " +
				"Magistrate sits there. The golden pins that John still reads that Ezekiel holds a room and until when, and " +
				"nothing about a renewal: sell is withheld there.",
			build: keeperLodgerLastNightAtCourt,
		},
		perceptionScenario{
			name: "keeper_lodger_last_night_guest_offer",
			summary: "LLM-1504: keeper_lodger_last_night, but Ezekiel has offered 4 coins for another night and John has not " +
				"answered. The golden pins that the lodger line says the offer awaits John's answer, as '## Offers awaiting " +
				"your decision' does, and not that John offered a renewal and should await theirs.",
			build: keeperLodgerLastNightGuestOffer,
		},
		perceptionScenario{
			name: "keeper_lodger_last_night_elsewhere",
			summary: "LLM-1504: keeper_lodger_last_night, but John and Ezekiel meet in the Smithy. The golden pins that " +
				"Ezekiel holds a room with John, not a room 'here'.",
			build: keeperLodgerLastNightElsewhere,
		},
	)
}

// keeperLodgerLastNight is keeperLodgerRenewalAlreadyPaid with nothing paid for
// tomorrow night, so the renewal is still to be offered.
func keeperLodgerLastNight() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, john, _ := keeperLodgerRenewalAlreadyPaid()
	snap.Orders = nil
	return snap, john, nil
}

// offerNightFromEzekiel adds Ezekiel's offer to John for one more night, not yet answered.
func offerNightFromEzekiel(snap *sim.Snapshot) {
	snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{6: {
		ID: 6, BuyerID: "ezekiel", SellerID: "john", ItemKind: "nights_stay", Qty: 1, Amount: 4,
		State: sim.PayLedgerStatePending, CreatedAt: snap.PublishedAt, ExpiresAt: snap.PublishedAt.Add(time.Hour),
	}}
}

func keeperLodgerLastNightGuestOffer() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, john, _ := keeperLodgerLastNight()
	offerNightFromEzekiel(snap)
	return snap, john, nil
}

func keeperLodgerLastNightElsewhere() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, john, _ := keeperLodgerLastNight()
	snap.Structures["smithy"] = &sim.Structure{ID: "smithy", DisplayName: "Smithy"}
	snap.Actors[john].InsideStructureID = "smithy"
	snap.Actors["ezekiel"].InsideStructureID = "smithy"
	return snap, john, nil
}

// keeperLodgerLastNightAtCourt is courtRoomScene as John reads it, with a room to let at
// his tavern, taken by Ezekiel until checkout at three this afternoon.
func keeperLodgerLastNightAtCourt() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, john, warrants := courtRoomScene("john")
	snap.LodgingDefaultWeeklyRate = 28 // 4 coins a night
	snap.LodgingBedtimeMinute, snap.LodgingCheckOutMinute = 22*60, 15*60
	snap.LocalDateUTC = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	snap.LocalDateStartsAt = snap.PublishedAt.Add(-time.Duration(*snap.LocalMinuteOfDay) * time.Minute)
	snap.Structures["tavern"].Rooms = []*sim.Room{{ID: 1, StructureID: "tavern", Kind: sim.RoomKindPrivate, Name: "bedroom_1"}}
	checkout := snap.LocalDateStartsAt.Add(15 * time.Hour)
	keeper := snap.Actors[john]
	snap.Actors["ezekiel"] = &sim.ActorSnapshot{
		Kind: sim.KindNPCStateful, DisplayName: "Ezekiel Crane", Role: "blacksmith", State: sim.StateIdle,
		InsideStructureID: keeper.InsideStructureID, CurrentHuddleID: keeper.CurrentHuddleID, AtCourt: true,
		Coins: 9, Needs: map[sim.NeedKey]int{},
		RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
			{RoomID: 1, Source: sim.AccessSourceLedger}: {RoomID: 1, Source: sim.AccessSourceLedger, LedgerID: 70, ExpiresAt: &checkout, Active: true},
		},
	}
	snap.Huddles[keeper.CurrentHuddleID].Members["ezekiel"] = struct{}{}
	keeper.Acquaintances["Ezekiel Crane"] = sim.Acquaintance{}
	return snap, john, warrants
}

// TestRenewalWaitsForTheCourt reads one lodger line at the inn, in another house, and
// before, during and after the court, for each state a renewal can be in. The stay is a
// fact in all of them; the renewal is spoken of only away from the court, and is back
// when it is over. Who has to answer is said as it is: the guest a standing quote, the
// keeper a waiting offer, also when the guest made it with the quote still standing.
func TestRenewalWaitsForTheCourt(t *testing.T) {
	const (
		toOffer  = "offer a renewal: call sell"
		offered  = "you have offered them a renewal. Await their answer"
		toAnswer = "They have made you an offer, and it awaits your answer."
		neither  = "their stay is ending." // nothing to answer, and no second offer to make
	)
	quoteOf := func(item sim.ItemKind) func(*sim.Snapshot) {
		return func(snap *sim.Snapshot) {
			snap.Quotes = map[sim.QuoteID]*sim.SceneQuote{5: {
				ID: 5, SellerID: "john", TargetBuyer: "ezekiel", State: sim.SceneQuoteStateActive,
				Lines:     []sim.QuoteLine{{ItemKind: item, Qty: 1}},
				ExpiresAt: snap.PublishedAt.Add(time.Hour),
			}}
		}
	}
	gift := func(snap *sim.Snapshot) {
		offerNightFromEzekiel(snap)
		snap.PayLedger[6].ItemKind, snap.PayLedger[6].Amount, snap.PayLedger[6].IsGift = "ale", 0, true
	}
	for _, tc := range []struct {
		name    string
		prepare func(*sim.Snapshot)
		renewal string // what the page says of a renewal away from court
	}{
		{"to offer", func(*sim.Snapshot) {}, toOffer},
		{"offered", quoteOf("nights_stay"), offered},
		{"ale offered", quoteOf("ale"), neither},
		{"pay pending", offerNightFromEzekiel, toAnswer},
		{"offered and pay pending", func(snap *sim.Snapshot) { quoteOf("nights_stay")(snap); offerNightFromEzekiel(snap) }, toAnswer},
		{"gift pending", gift, neither},
		{"offered and gift pending", func(snap *sim.Snapshot) { quoteOf("nights_stay")(snap); gift(snap) }, offered},
	} {
		snap, id, warrants := keeperLodgerLastNightAtCourt()
		snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
			"nights_stay": {Name: "nights_stay", DisplayLabel: "a night's stay", Capabilities: []string{"service", "lodging"}},
			"ale":         {Name: "ale", DisplayLabel: "ale"},
		}
		tc.prepare(snap)
		meetingHouse := snap.Actors[id].InsideStructureID
		for _, at := range []struct {
			place sim.StructureID
			court bool
		}{{"tavern", false}, {meetingHouse, false}, {meetingHouse, true}, {meetingHouse, false}} {
			snap.Actors[id].InsideStructureID, snap.Actors["ezekiel"].InsideStructureID = at.place, at.place
			snap.Actors[id].AtCourt = at.court
			text := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
			_, section, found := strings.Cut(text, "## Already lodging with you\n")
			section, _, _ = strings.Cut(section, "\n\n")
			const fact = "Ezekiel Crane already holds a room with you, paid through the day"
			if !found || !strings.HasPrefix(section, fact) {
				t.Fatalf("%s, at %s, court %v: the page does not say that the guest lodges with him:\n%s", tc.name, at.place, at.court, text)
			}
			if at.court {
				if section != fact+"." {
					t.Errorf("%s, at court: got %q, want only %q", tc.name, section, fact)
				}
				continue
			}
			if tc.renewal == neither && section != fact+" — "+neither {
				t.Errorf("%s, at %s: got %q, want only that the stay is ending", tc.name, at.place, section)
			}
			for _, line := range []string{toOffer, offered, toAnswer} {
				if got, want := strings.Contains(section, line), line == tc.renewal; got != want {
					t.Errorf("%s, at %s: %q in the section is %v, want %v: %q", tc.name, at.place, line, got, want, section)
				}
			}
			if asks := strings.Contains(text, "## Offers awaiting your decision"); asks != (tc.renewal == toAnswer) {
				t.Errorf("%s, at %s: the section for a waiting offer renders: %v", tc.name, at.place, asks)
			}
		}
	}
}

// TestAnsweredOfferNoLongerAwaits: a page read again within the turn still has the
// answered offer in its snapshot. The lodger line then speaks of no offer, as the
// section for waiting offers does, and does not cue a second renewal.
func TestAnsweredOfferNoLongerAwaits(t *testing.T) {
	snap, id, warrants := keeperLodgerLastNightGuestOffer()
	text := combinedPrompt(Render(Build(snap, id, warrants, WithResolvedPayOffers(map[sim.LedgerID]struct{}{6: {}})), DefaultRenderConfig()))
	if want := "already holds a room with you, paid through the day — their stay is ending.\n"; !strings.Contains(text, want) {
		t.Errorf("no %q in:\n%s", want, text)
	}
	if strings.Contains(text, "## Offers awaiting your decision") {
		t.Errorf("the answered offer is still up for decision:\n%s", text)
	}
}
