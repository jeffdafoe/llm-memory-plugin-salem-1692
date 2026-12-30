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

	Places []GuestPlace // where he can go here

	FreeDay *GuestFreeDay // nil but for a whole day between the one he came and the one he goes

	Fog GuestFogTier // he is called home (sim/guest_fog.go)
}

// GuestFogTier is how thick the fog is that comes for him. fogNone is no fog.
type GuestFogTier int

const (
	fogNone GuestFogTier = iota
	fogThin
	fogThick
	fogClosing
)

// guestFogTier divides the time of the fog into three parts. Each of his turns should find another
// one: he has a turn when it begins, and perhaps two more.
func guestFogTier(f sim.GuestFog, now time.Time) GuestFogTier {
	third := f.Closes.Sub(f.Began) / 3
	switch at := now.Sub(f.Began); {
	case at < third:
		return fogThin
	case at < 2*third:
		return fogThick
	}
	return fogClosing
}

// buildGuestScene is pure over the snapshot.
func buildGuestScene(snap *sim.Snapshot, id sim.ActorID, a *sim.ActorSnapshot) *GuestSceneView {
	if snap == nil || a == nil || a.Guest == nil {
		return nil
	}
	visit := a.Guest.Visit
	road, sign := sim.RoadHome(snap.VillageObjects, a.Guest, a.Pos)
	v := &GuestSceneView{
		Name: a.DisplayName, Home: a.Guest.VillageName, Village: sim.VillageNameOr(snap.VillageName),
		Again: visit.Count > 1, Shop: visit.Shop,
		Road: road, RoadSign: sign != nil, Going: a.Guest.MeansToLeave(snap.PublishedAt),
		Places: guestPlaces(snap, a, guestCalls(snap, id, a)), FreeDay: buildGuestFreeDay(snap, a),
	}
	if !visit.Since.IsZero() && !visit.LeavesOn.IsZero() {
		v.Known = true
		v.Came = guestCame(guestDay(snap, snap.PublishedAt) - guestDay(snap, visit.Since))
		v.Leaves = guestLeaves(snap, visit.LeavesOn)
	}
	if fog, called := snap.GuestFogs[id]; called {
		v.Fog = guestFogTier(fog, snap.PublishedAt)
		// What he could do here in the next days is nothing to think of now.
		v.Leaves, v.FreeDay, v.Places, v.Going = "and now you are called home", nil, nil, false
	}
	return v
}

// guestPaceAsOfNow makes the line of his wake agree with the scene below it. The caller's
// list is not changed.
func guestPaceAsOfNow(warrants []sim.WarrantMeta, v *GuestSceneView) []sim.WarrantMeta {
	if v == nil || !v.Going && v.Fog == fogNone {
		return warrants
	}
	out := slices.Clone(warrants)
	for i := range out {
		if _, ok := out[i].Reason.(sim.GuestPaceWarrantReason); ok {
			out[i].Reason = sim.GuestPaceWarrantReason{GoingHome: v.Going, Called: v.Fog != fogNone}
		}
	}
	return out
}

// guestDay numbers the dates of the village, as guestLeavesOn counts them.
func guestDay(snap *sim.Snapshot, at time.Time) int {
	loc := snap.VillageLocation
	if loc == nil {
		loc = time.UTC
	}
	local := at.In(loc)
	return int(time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC).Unix() / (24 * 60 * 60))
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
	case days == 0 && snap.PublishedAt.Before(on):
		return "and you mean to go home as soon as it is light"
	case days == 0:
		return "and this is the morning you mean to go home"
	case days == 1:
		return "and you mean to go home tomorrow morning"
	}
	return "and you mean to go home in " + countWord(days) + " days, in the morning"
}

// GuestPlace is a place that he has heard named here.
type GuestPlace struct {
	RoundsShop
	Shut   bool   // nobody tends it now
	Hours  string // for a shut one, "until 3 in the afternoon"; "" when it should be open
	Called int    // how often he has walked there today
	Talked bool   // and he said something there
}

// guestPlaces is what he has heard named here: the shops that are open now, and the inn and
// the tavern at any hour, because a stranger needs them. A shop that he went to today is
// named too when it is shut, so that he reads what came of it. The shops are those of the
// rounds of an invented traveler (buildTravelerRounds). Where he stands is left out,
// "## Around you" has it.
func guestPlaces(snap *sim.Snapshot, a *sim.ActorSnapshot, today map[sim.StructureID]guestCall) []GuestPlace {
	var out []GuestPlace
	for id, o := range snap.VillageObjects {
		at := sim.StructureID(id)
		st := snap.Structures[at]
		if o == nil || st == nil || st.DisplayName == "" || at == a.InsideStructureID || actorAtStructure(snap, a, at) {
			continue
		}
		inn, tavern := structureSnapIsLodging(snap, at), o.HasTag(sim.VisitorTagTavern)
		if !inn && !tavern && !structureSnapIsBusiness(snap, at) {
			continue
		}
		open, call := snapshotKeeperPresent(snap, at), today[at]
		if !open && !inn && !tavern && call.times == 0 {
			continue
		}
		name := st.DisplayName
		if inn {
			name += " (rooms and meals)"
		}
		tile := o.Pos.Tile()
		p := GuestPlace{RoundsShop: RoundsShop{
			Name:      name,
			Direction: cardinalDirection(float64(a.Pos.X), float64(a.Pos.Y), float64(tile.X), float64(tile.Y)),
			Steps:     a.Pos.Chebyshev(tile),
		}, Shut: !open, Called: call.times, Talked: call.talked}
		if p.Shut && snap.LocalMinuteOfDay != nil {
			p.Hours = sim.ShutHoursPhrase(snapshotKeeperShiftWindows(snap, at, snap.PublishedAt), *snap.LocalMinuteOfDay)
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(x, y GuestPlace) int {
		if x.Steps != y.Steps {
			return x.Steps - y.Steps
		}
		return strings.Compare(x.Name, y.Name)
	})
	return out
}

// guestCall is what came of his walks to one place today.
type guestCall struct {
	times  int
	talked bool
}

// guestCalls reads from the action log where he has walked today, since he came in. The list
// of his last deeds has five of them, and in a trial he had forgotten by then that he had
// been at the same shut door. The log begins again when the engine restarts, and so does this.
func guestCalls(snap *sim.Snapshot, id sim.ActorID, a *sim.ActorSnapshot) map[sim.StructureID]guestCall {
	out := map[sim.StructureID]guestCall{}
	if snap.PublishedAt.IsZero() {
		return out
	}
	today := guestDay(snap, snap.PublishedAt)
	for _, e := range snap.ActionLog {
		if e.ActorID != id || e.OccurredAt.Before(a.Guest.Visit.Since) || guestDay(snap, e.OccurredAt) != today {
			continue
		}
		switch {
		case e.ActionType == sim.ActionTypeWalked && e.DestStructureID != "":
			c := out[e.DestStructureID]
			c.times++
			out[e.DestStructureID] = c
		case e.ActionType == sim.ActionTypeSpoke && out[e.StructureID].times > 0:
			c := out[e.StructureID]
			c.talked = true
			out[e.StructureID] = c
		}
	}
	return out
}

// GuestFreeDay is what a whole day here can be good for.
type GuestFreeDay struct {
	Work bool        // somebody may hire him (sim.SubjectForHire), and he has no job now
	Seat *RoundsShop // the nearest place to sit, nil when there is none or he is there
	// SeatID is that place as move_to takes it.
	SeatID sim.VillageObjectID
}

// buildGuestFreeDay is nil on every other day of his visit, and in the evening, which has its
// own cues.
func buildGuestFreeDay(snap *sim.Snapshot, a *sim.ActorSnapshot) *GuestFreeDay {
	if !a.GuestIsVillager() || !a.Guest.FreeDay(snap.PublishedAt, snap.VillageLocation) || snap.LocalMinuteOfDay == nil ||
		!snap.DawnDuskMinuteOK || *snap.LocalMinuteOfDay < snap.DawnMinute || *snap.LocalMinuteOfDay >= snap.DuskMinute {
		return nil
	}
	v := &GuestFreeDay{Work: a.State != sim.StateLaboring}
	// Where he stands is known by the place where people stand at a thing, not by its corner:
	// a picnic ground is wide, and in a trial he was sent to the one that he sat in.
	at := sim.VillageObjectID("")
	if a.InsideStructureID == "" {
		at, _ = sim.ResolveLoiteringObject(snap.VillageObjects, snap.Assets, a.Pos, sim.LoiterAttributionTiles)
	}
	for _, o := range snap.VillageObjects {
		if !o.Attributable() || tirednessRefreshMagnitude(o) <= 0 {
			continue
		}
		if o.ID == at {
			v.Seat, v.SeatID = nil, "" // he sits there
			return v
		}
		tile := o.Pos.Tile()
		s := RoundsShop{Name: objectLabel(o), Steps: a.Pos.Chebyshev(tile),
			Direction: cardinalDirection(float64(a.Pos.X), float64(a.Pos.Y), float64(tile.X), float64(tile.Y))}
		if v.Seat == nil || s.Steps < v.Seat.Steps || s.Steps == v.Seat.Steps && o.ID < v.SeatID {
			v.Seat, v.SeatID = &s, o.ID
		}
	}
	return v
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
	switch {
	case v.Known:
		fmt.Fprintf(b, " You came in by %s %s to see the place and hear its news, %s.", road, v.Came, v.Leaves)
	case v.Fog != fogNone:
		fmt.Fprintf(b, " You came in by %s to see the place and hear its news, and now you are called home.", road)
	default:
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
	renderGuestFog(b, v)
	renderGuestFreeDay(b, v)
	renderGuestPlaces(b, village, v.Places)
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

// renderGuestFog is the fog in which he is called home. Only he sees it, and he has to know that: else
// he speaks of it, and in this century people know what to call it.
func renderGuestFog(b *strings.Builder, v *GuestSceneView) {
	home := sanitizeInline(v.Home)
	switch v.Fog {
	case fogThin:
		b.WriteString("A strange fog is coming in from the road, thin yet, and somebody in it calls your name, in a voice that you know from home. Nobody else here looks up. They do not see it and do not hear it: it has come for you alone, and in these times that is nothing to speak of aloud. There is time enough to take leave of whoever is with you.\n")
	case fogThick:
		fmt.Fprintf(b, "The fog stands thick around you now, though the people here walk through it as through clear air and see nothing of it. The voice from home calls your name again, nearer than before. Not much longer, and it closes, and then you are on your way to %s. A word of farewell still finds its way out of it.\n", home)
	case fogClosing:
		fmt.Fprintf(b, "The fog is white and close about you, and you can hardly make out your own hand, or who stands before you. They see you as plainly as ever, and nothing else. The voice from home is at your ear. Any moment now it closes, and when it lifts you will stand at the road in %s.\n", home)
	}
}

// renderGuestFreeDay says what the day is. In the trials he took it for the day on which he
// goes home, and stood at the road at half past seven in the morning.
func renderGuestFreeDay(b *strings.Builder, v *GuestSceneView) {
	d := v.FreeDay
	if d == nil {
		return
	}
	b.WriteString("Today is not the day for the road: it is a whole day to spend here, with nobody waiting for you, and another night comes before you go. There is no hurry in it.")
	if d.Work {
		b.WriteString(" Whoever keeps shop here may be glad of a hand for some hours, and pay for it.")
	}
	b.WriteString(" At home they will ask what you saw and heard: who keeps which trade here, what things cost, what people talk about.")
	if d.Seat != nil {
		fmt.Fprintf(b, " And it is no shame to sit an hour or two: %s, %s, is a good place for it (destination: %s).",
			sanitizeInline(d.Seat.Name), roundsDistPhrase(d.Seat.Steps, d.Seat.Direction), d.SeatID)
	} else {
		b.WriteString(" And it is no shame to stay an hour or two where you are.")
	}
	b.WriteString("\n")
}

// renderGuestPlaces names the open places as places to go to, and the shut ones apart, with
// the hour at which they open. In the trials the shut Tavern stood among the others, and he
// walked to it all morning.
func renderGuestPlaces(b *strings.Builder, village string, places []GuestPlace) {
	var open, shut []string
	for _, p := range places {
		s := sanitizeInline(p.Name) + ", " + roundsDistPhrase(p.Steps, p.Direction)
		if !p.Shut {
			switch {
			case p.Talked:
				s += ", where you have called " + guestTimes(p.Called) + " today and had your talk"
			case p.Called > 0:
				s += ", where you have called " + guestTimes(p.Called) + " today"
			}
			open = append(open, s)
			continue
		}
		s = sanitizeInline(p.Name) + ", "
		if p.Hours != "" {
			s += "shut " + p.Hours
		} else {
			s += "shut, with no one tending it"
		}
		switch {
		case p.Talked:
			s += " (you have been there " + guestTimes(p.Called) + " today, and had your talk)"
		case p.Called > 0:
			s += " (you have been there " + guestTimes(p.Called) + " today)"
		}
		shut = append(shut, s)
	}
	if len(open) > 0 {
		fmt.Fprintf(b, "Places you have heard named in %s: %s.\n", village, strings.Join(open, "; "))
	}
	if len(shut) > 0 {
		fmt.Fprintf(b, "Not open now: %s.\n", strings.Join(shut, "; "))
	}
}

func guestTimes(n int) string {
	switch n {
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return countWord(n) + " times"
}
