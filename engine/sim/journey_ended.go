package sim

import "time"

// journey_ended.go — LLM-1641: what somebody took on a journey and what he brought home, for the
// coordinator. It compares what goes into a village with what comes out of it, over many
// journeys. It asks each minute, so a journey that began and ended in between must be told
// afterwards. All of it is in memory only: a restart loses some, and that is accepted.

// Purse is coins and goods by kind, without wear and without the names of sellers. Nobody
// changes one that is made.
type Purse struct {
	Coins int
	Goods map[ItemKind]int
}

func purseOf(coins int, pack []AwayGoods) Purse {
	p := Purse{Coins: coins}
	for _, g := range pack {
		if p.Goods == nil {
			p.Goods = make(map[ItemKind]int, len(pack))
		}
		p.Goods[g.Kind] += g.Qty
	}
	return p
}

// EndedTrip is a journey of one of our own people that is over.
type EndedTrip struct {
	Trip, VillageID string
	How             string    // EndBack, EndRefused or EndSilent
	At              time.Time // when he was home
	Took            *Purse    // nil when this engine did not see him leave
	Brought         Purse
}

const (
	endedTripsTold = 10 * time.Minute
	endedTripsKept = 1000
)

// tripEnded keeps a journey for the coordinator. The snapshot has the same slice, so this makes
// a new one.
func (w *World) tripEnded(t *Trip, how string, brought Purse, now time.Time) {
	j := w.journeysNow(now)
	j.ended = append(j.recentlyEnded(now), EndedTrip{Trip: t.ID, VillageID: t.VillageID, How: how, At: now.UTC(), Took: j.took[t.ID], Brought: brought})
	delete(j.took, t.ID)
}

// forgetEndedTrips drops those that were told long enough.
func (w *World) forgetEndedTrips(now time.Time) {
	if j := &w.journeys; len(j.ended) > 0 && now.Sub(j.ended[0].At) >= endedTripsTold {
		j.ended = j.recentlyEnded(now)
	}
}

// recentlyEnded is a new slice of those that are not told long enough, with room for one more.
func (j *journeys) recentlyEnded(now time.Time) []EndedTrip {
	out := make([]EndedTrip, 0, len(j.ended)+1)
	for _, e := range j.ended[max(0, len(j.ended)-endedTripsKept+1):] {
		if now.Sub(e.At) < endedTripsTold {
			out = append(out, e)
		}
	}
	return out
}
