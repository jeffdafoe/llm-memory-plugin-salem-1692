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

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "keeper_lodger_last_night",
			summary: "Ezekiel Crane is in the last night of his stay at John Ellis's tavern and nothing is arranged for the next " +
				"(LLM-1501). The golden pins the renewal offer under '## Already lodging here', with the sell call spelled out. " +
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
	)
}

// keeperLodgerLastNight is keeperLodgerRenewalAlreadyPaid with nothing paid for
// tomorrow night, so the renewal is still to be offered.
func keeperLodgerLastNight() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, john, _ := keeperLodgerRenewalAlreadyPaid()
	snap.Orders = nil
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

// TestRenewalWaitsForTheCourt reads the same room with and without the court, and with a
// renewal offered before it sat. The stay is a fact in all of them; the renewal is
// spoken of only away from the court.
func TestRenewalWaitsForTheCourt(t *testing.T) {
	const fact = "Ezekiel Crane already holds a room here, paid through the day"
	offered := func(snap *sim.Snapshot) {
		snap.Quotes = map[sim.QuoteID]*sim.SceneQuote{5: {
			ID: 5, SellerID: "john", TargetBuyer: "ezekiel", State: sim.SceneQuoteStateActive,
			Lines:     []sim.QuoteLine{{ItemKind: "nights_stay", Qty: 1}},
			ExpiresAt: snap.PublishedAt.Add(time.Hour),
		}}
	}
	for _, tc := range []struct {
		name    string
		atCourt bool
		offered bool
		renewal string // what the page says of a renewal, "" for nothing
	}{
		{name: "no court", renewal: "offer a renewal: call sell"},
		{name: "no court, offered", offered: true, renewal: "you have offered them a renewal"},
		{name: "court", atCourt: true},
		{name: "court, offered", atCourt: true, offered: true},
	} {
		snap, id, warrants := keeperLodgerLastNightAtCourt()
		snap.Actors[id].AtCourt = tc.atCourt
		if tc.offered {
			offered(snap)
		}
		text := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		if !strings.Contains(text, fact) {
			t.Errorf("%s: the page does not say that the guest lodges with him:\n%s", tc.name, text)
		}
		if tc.renewal != "" && !strings.Contains(text, tc.renewal) {
			t.Errorf("%s: no %q in the prompt:\n%s", tc.name, tc.renewal, text)
		}
		if tc.renewal == "" && (strings.Contains(text, "renewal") || strings.Contains(text, "already settled")) {
			t.Errorf("%s: the page speaks of a renewal, or calls an ending stay settled:\n%s", tc.name, text)
		}
	}
}
