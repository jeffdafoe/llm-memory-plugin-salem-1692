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

// TestRenewalWaitsForTheCourt reads one room before, during and after the court, for each
// state a renewal can be in. The stay is a fact in all of them; the renewal is spoken of
// only away from the court, and is back when it is over.
func TestRenewalWaitsForTheCourt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(*sim.Snapshot)
		renewal string // what the page says of a renewal away from court
	}{
		{"to offer", func(*sim.Snapshot) {}, "offer a renewal: call sell"},
		{"offered", func(snap *sim.Snapshot) {
			snap.Quotes = map[sim.QuoteID]*sim.SceneQuote{5: {
				ID: 5, SellerID: "john", TargetBuyer: "ezekiel", State: sim.SceneQuoteStateActive,
				Lines:     []sim.QuoteLine{{ItemKind: "nights_stay", Qty: 1}},
				ExpiresAt: snap.PublishedAt.Add(time.Hour),
			}}
		}, "Await their answer"},
		{"pay pending", func(snap *sim.Snapshot) {
			snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{6: {
				ID: 6, BuyerID: "ezekiel", SellerID: "john", ItemKind: "nights_stay", Qty: 1, Amount: 4,
				State: sim.PayLedgerStatePending, CreatedAt: snap.PublishedAt, ExpiresAt: snap.PublishedAt.Add(time.Hour),
			}}
		}, "Await their answer"},
	} {
		snap, id, warrants := keeperLodgerLastNightAtCourt()
		tc.prepare(snap)
		for _, atCourt := range []bool{false, true, false} {
			snap.Actors[id].AtCourt = atCourt
			text := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
			_, section, found := strings.Cut(text, "## Already lodging here\n")
			section, _, _ = strings.Cut(section, "\n\n")
			if !found || !strings.Contains(section, "Ezekiel Crane already holds a room") || !strings.Contains(section, "paid through the day") {
				t.Fatalf("%s, court %v: the page does not say that the guest lodges with him:\n%s", tc.name, atCourt, text)
			}
			if !atCourt && !strings.Contains(section, tc.renewal) {
				t.Errorf("%s, no court: no %q in %q", tc.name, tc.renewal, section)
			}
			if want := "Ezekiel Crane already holds a room with you, paid through the day."; atCourt && section != want {
				t.Errorf("%s, at court: got %q, want %q", tc.name, section, want)
			}
		}
	}
}
