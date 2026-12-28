package pg

import "github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"

// actors_guest.go — LLM-1544: the columns of the actor table that say from which village a
// guest is. All four are NULL for everybody who lives here, and none is for a guest (CHECK
// actor_guest_whole). The order in these functions is that of the columns: guest_village_id,
// guest_village, guest_home_id, guest_trip.

// guestArgs is what to write. A nil in an `any` is NULL for the driver.
func guestArgs(g *sim.GuestMark) [4]any {
	if g == nil {
		return [4]any{}
	}
	return [4]any{g.VillageID, g.VillageName, string(g.HomeActorID), g.Trip}
}

func guestFromSQL(c [4]*string) *sim.GuestMark {
	if c[0] == nil {
		return nil
	}
	return &sim.GuestMark{
		VillageID: *c[0], VillageName: deref(c[1]), HomeActorID: sim.ActorID(deref(c[2])), Trip: deref(c[3]),
	}
}
