package perception

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// guest_scene.go — LLM-1547: what a guest from another village reads before everything else.
//
// His mind is at home, and so are his memories: in his last turns he stood in his own shop,
// and every village has a General Store and a John Ellis. In a trial with the real model he
// never understood that he was in another village (0 of 40 replies). With full names alone he
// took the people for visitors in his own. With these sentences it was 40 of 40.
//
// It is in the names of the world, like every section (guest.go). One thing follows from
// that: "You are Josiah Thorne of Salem" would lose its "of Salem", because that is how a
// guest reads his own name. So the text says "from Salem".

// GuestSceneView is the section. nil for everybody who is not a guest.
type GuestSceneView struct {
	Name    string // as in the world, with his village
	Home    string // his village
	Village string // this one

	// Known is false for a guest without the dates of his visit; Came and Leaves are "" then.
	Known  bool
	Came   string // "today", "yesterday", "three days ago"
	Leaves string // the end of the sentence about it, "and you mean to go home tomorrow morning"

	Again bool   // he has been here before
	Shop  string // his shop at home, or ""

	Road string // his way home as move_to takes it, "the Salem road"
	// RoadSign is false when no sign stands there; then he only came "by the road".
	RoadSign bool
	Going    bool // his last morning has come, so the way home is named as a place to go to

	Places []RoundsShop // where he can go here
}

// buildGuestScene is pure over the snapshot.
func buildGuestScene(snap *sim.Snapshot, a *sim.ActorSnapshot) *GuestSceneView {
	if snap == nil || a == nil || a.Guest == nil {
		return nil
	}
	visit := a.Guest.Visit
	road, sign := sim.RoadHome(snap.VillageObjects, a.Guest, a.Pos)
	v := &GuestSceneView{
		Name: a.DisplayName, Home: a.Guest.VillageName, Village: sim.VillageNameOr(snap.VillageName),
		Again: visit.Count > 1, Shop: visit.Shop,
		Road: road, RoadSign: sign != nil, Going: a.Guest.MeansToLeave(snap.PublishedAt),
		Places: guestPlaces(snap, a),
	}
	if !visit.Since.IsZero() && !visit.LeavesOn.IsZero() {
		v.Known = true
		v.Came = guestCame(guestDay(snap, snap.PublishedAt) - guestDay(snap, visit.Since))
		v.Leaves = guestLeaves(snap, visit.LeavesOn)
	}
	return v
}

// guestDay numbers the days of the village. For people who are awake in the small hours it is
// still the day before, so a day begins at dawn.
func guestDay(snap *sim.Snapshot, at time.Time) int {
	dawn := 6 * 60
	if snap.DawnDuskMinuteOK {
		dawn = snap.DawnMinute
	}
	loc := snap.VillageLocation
	if loc == nil {
		loc = time.UTC
	}
	local := at.In(loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC).Unix() / (24 * 60 * 60)
	if local.Hour()*60+local.Minute() < dawn {
		day--
	}
	return int(day)
}

func guestCame(days int) string {
	switch {
	case days <= 0:
		return "today"
	case days == 1:
		return "yesterday"
	}
	return countWord(days) + " days ago"
}

func guestLeaves(snap *sim.Snapshot, on time.Time) string {
	days := guestDay(snap, on) - guestDay(snap, snap.PublishedAt)
	noon := snap.LocalMinuteOfDay != nil && *snap.LocalMinuteOfDay >= 12*60
	switch {
	case days < 0, days == 0 && noon:
		return "and you meant to be on your way home before now"
	case days == 0:
		return "and this is the morning you mean to go home"
	case days == 1:
		return "and you mean to go home tomorrow morning"
	}
	return "and you mean to go home in " + countWord(days) + " days, in the morning"
}

// guestPlaces is what he has heard named here: the shops that are open now, the inn and the
// tavern. The shops are those of the rounds of an invented traveler (buildTravelerRounds).
// Where he stands is left out, "## Around you" has it.
func guestPlaces(snap *sim.Snapshot, a *sim.ActorSnapshot) []RoundsShop {
	var out []RoundsShop
	for id, o := range snap.VillageObjects {
		at := sim.StructureID(id)
		st := snap.Structures[at]
		if o == nil || st == nil || st.DisplayName == "" || at == a.InsideStructureID {
			continue
		}
		inn, tavern := structureSnapIsLodging(snap, at), o.HasTag(sim.VisitorTagTavern)
		if !inn && !tavern && !(structureSnapIsBusiness(snap, at) && snapshotKeeperPresent(snap, at)) {
			continue
		}
		name := st.DisplayName
		if inn {
			name += " (rooms and meals)"
		}
		tile := o.Pos.Tile()
		out = append(out, RoundsShop{
			Name:      name,
			Direction: cardinalDirection(float64(a.Pos.X), float64(a.Pos.Y), float64(tile.X), float64(tile.Y)),
			Steps:     a.Pos.Chebyshev(tile),
		})
	}
	slices.SortFunc(out, func(x, y RoundsShop) int {
		if x.Steps != y.Steps {
			return x.Steps - y.Steps
		}
		return strings.Compare(x.Name, y.Name)
	})
	return out
}

func renderGuestScene(b *strings.Builder, v *GuestSceneView) {
	if v == nil {
		return
	}
	home, village := sanitizeInline(v.Home), sanitizeInline(v.Village)
	fmt.Fprintf(b, "You are %s, from %s, and you are away from home. This is %s, another village, some hours down the road.",
		sanitizeInline(v.Name), home, village)
	road := "the road"
	if v.RoadSign {
		road = sanitizeInline(v.Road)
	}
	if v.Known {
		fmt.Fprintf(b, " You came in by %s %s to see the place and hear its news, %s.", road, v.Came, v.Leaves)
	} else {
		fmt.Fprintf(b, " You came in by %s to see the place and hear its news, and you mean to go home when you have done so.", road)
	}
	if v.Again {
		b.WriteString(" You have been here before, so some of the people here know you.")
	} else {
		b.WriteString(" This is your first visit, so the people here are strangers to you, or were until you came.")
	}
	fmt.Fprintf(b, " Someone here may carry the same name as a neighbor of yours in %s; he is not the same person.", home)
	if v.Shop != "" {
		fmt.Fprintf(b, " Your own place in %s, %s, is shut while you are away, and here you have only what you carry.\n", home, sanitizeInline(sim.WithDefiniteArticle(v.Shop)))
	} else {
		fmt.Fprintf(b, " Your work in %s waits until you are back, and here you have only what you carry.\n", home)
	}
	if len(v.Places) > 0 {
		fmt.Fprintf(b, "Places you have heard named in %s: ", village)
		for i, p := range v.Places {
			if i > 0 {
				b.WriteString("; ")
			}
			fmt.Fprintf(b, "%s, %s", sanitizeInline(p.Name), roundsDistPhrase(p.Steps, p.Direction))
		}
		b.WriteString(".\n")
	}
	if v.Going {
		road := sanitizeInline(v.Road)
		if v.RoadSign {
			fmt.Fprintf(b, "%s takes you home (destination: %s).\n", strings.ToUpper(road[:1])+road[1:], road)
		} else {
			fmt.Fprintf(b, "The road out of the village takes you home (destination: %s).\n", road)
		}
	}
	b.WriteString("\n")
}
