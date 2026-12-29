package pg

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_guest.go — LLM-1544 and LLM-1547: the columns of the actor table that say from
// which village a guest is, and about his visit. All are NULL for everybody who lives here.
// For a guest the first four are never NULL (CHECK actor_guest_whole). The order in these
// functions is that of the columns: guest_village_id, guest_village, guest_home_id,
// guest_trip, guest_since, guest_leaves_on, guest_shop, guest_visits.

// guestArgs is what to write. A nil in an `any` is NULL for the driver.
func guestArgs(g *sim.GuestMark) [8]any {
	if g == nil {
		return [8]any{}
	}
	args := [8]any{g.VillageID, g.VillageName, string(g.HomeActorID), g.Trip,
		nilOnZeroTime(g.Visit.Since), nilOnZeroTime(g.Visit.LeavesOn), nilOnEmpty(g.Visit.Shop), nil}
	if g.Visit.Count > 0 {
		args[7] = g.Visit.Count
	}
	return args
}

// guestColumns is one row as it is read.
type guestColumns struct {
	villageID, village, homeID, trip *string
	since, leavesOn                  *time.Time
	shop                             *string
	visits                           *int
}

func (c guestColumns) mark() *sim.GuestMark {
	if c.villageID == nil {
		return nil
	}
	g := &sim.GuestMark{
		VillageID: *c.villageID, VillageName: deref(c.village), HomeActorID: sim.ActorID(deref(c.homeID)), Trip: deref(c.trip),
		Visit: sim.GuestVisit{Shop: deref(c.shop)},
	}
	if c.since != nil {
		g.Visit.Since = c.since.UTC()
	}
	if c.leavesOn != nil {
		g.Visit.LeavesOn = c.leavesOn.UTC()
	}
	if c.visits != nil {
		g.Visit.Count = *c.visits
	}
	return g
}
