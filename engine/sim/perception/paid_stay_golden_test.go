package perception

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// paid_stay_golden_test.go — LLM-1181. Ezekiel Crane lodges at John Ellis's tavern and
// has paid for the next night. He keeps his room at checkout, so neither side is told of
// a room still to be handed over, before the stay continues or after.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "lodger_paid_for_next_night",
			summary: "LLM-1181: Ezekiel's last evening before checkout, with the next night paid for. He is settled: no " +
				"renewal, no order he is waiting on, and no keeper to wait for.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return paidStay(false), "ezekiel", nil
			},
		},
		perceptionScenario{
			name:    "lodger_paid_stay_continued",
			summary: "LLM-1181: Ezekiel once the engine has given him the paid night in the same room.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return paidStay(true), "ezekiel", nil
			},
		},
		perceptionScenario{
			name: "keeper_paid_stay_continued",
			summary: "LLM-1181: John once the engine has given Ezekiel the paid night. Nothing to deliver and no room to " +
				"offer: Ezekiel already lodges here. keeper_lodger_renewal_already_paid is the evening before.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return paidStay(true), "john", nil
			},
		},
	)
}

// paidStay is keeperLodgerRenewalAlreadyPaid, or the next morning at 8, after
// ContinuePaidStays has used the order.
func paidStay(continued bool) *sim.Snapshot {
	snap, _, _ := keeperLodgerRenewalAlreadyPaid()
	if continued {
		minute := 8 * 60
		snap.PublishedAt = snap.PublishedAt.Add(13 * time.Hour)
		snap.LocalMinuteOfDay = &minute
		snap.LocalDateUTC = snap.LocalDateUTC.AddDate(0, 0, 1)
		snap.LocalDateStartsAt = snap.LocalDateUTC
		snap.LodgingBedtimeMinute, snap.LodgingCheckOutMinute = 22*60, 11*60
		until := snap.LocalDateStartsAt.Add(35 * time.Hour) // 11:00 tomorrow
		for _, ra := range snap.Actors["ezekiel"].RoomAccess {
			ra.ExpiresAt = &until
		}
		snap.Orders[77].State = sim.OrderStateDelivered
	}
	return snap
}
