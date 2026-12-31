package perception

import (
	"fmt"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// court_call.go — LLM-1322, the call to court as the villager reads it. One
// section in one of four forms: a summons, an invitation, the wait in the Meeting
// House, or the time after the Magistrate has left it (LLM-1327). nil view: nothing is
// written.
//
// The two calls differ in strength. A summons is the one voice about where to go:
// applyCourtCall takes out every cue that would send the villager somewhere else,
// as a messenger's summons does (sim.SummonsActive). An invitation takes out nothing:
// a keeper reads it beside the line that says to look after the shop, and weighs
// the two. Once a villager has set out, or is there, the choice is made, and the
// other cues are silent for them too.
//
// In the room the section says why the villager waits there and that nothing calls
// them away. Once the Magistrate has come in, court_room.go speaks for the room and
// this section is not written there.

// CourtCallView is the payload of the section.
type CourtCallView struct {
	Place   string
	PlaceID sim.StructureID
	Matter  string
	// When is the hour the court sits, as the village says it ("noon").
	When string
	// Sitting: that hour has come.
	Sitting bool
	// Summoned, Here and Coming are as in sim.CourtCallSnapshot.
	Summoned bool
	Here     bool
	Coming   bool
	// NeedFirst: an urgent need comes before the court.
	NeedFirst bool
	// Floor: he may open the floor when he has ruled (the setting court_floor, LLM-1510).
	Floor bool
	// Over: the Magistrate has left, and they are still there (LLM-1327).
	Over bool
	// Free: the talk after the court is over as well, and they are let go (LLM-1332).
	Free bool
}

// HoldsTurn reports whether the section alone is a reason for a turn (the no-op
// gate, handlers.shouldSkipNoop): a summons not yet answered. It stands in for the
// duty steer it silences, which is what kept the villager ticking before.
func (v *CourtCallView) HoldsTurn() bool {
	return v != nil && v.Summoned && !v.Here && !v.Coming
}

// Waiting reports whether the villager is in the Meeting House for a court that is not
// over.
func (v *CourtCallView) Waiting() bool {
	return v != nil && v.Here && !v.Over
}

// buildCourtCall lifts the call off the snapshot, or nil when none concerns the
// subject. An urgent need outranks an invitation, so that is left out until the
// need is eased; a summons stays and says to see to the need first. So does the time
// after the court, also for somebody who is let go: it keeps them no longer, and says so.
func buildCourtCall(snap *sim.Snapshot, a *sim.ActorSnapshot) *CourtCallView {
	if snap == nil || a == nil || a.CourtCall == nil {
		return nil
	}
	c := a.CourtCall
	red := hasRedNeed(a, snap)
	if red && !c.Answering() && !c.Over {
		return nil
	}
	place, ok := sim.ResolveStructureLabel(snap, c.At)
	if !ok || place == "" {
		place = "Meeting House"
	}
	return &CourtCallView{
		Place:     place,
		PlaceID:   c.At,
		Matter:    c.Matter,
		When:      sim.ClockHourProse(c.SitsMinute),
		Sitting:   !snap.PublishedAt.Before(c.SitsAt),
		Summoned:  c.Summoned,
		Here:      c.Here,
		Coming:    c.Coming,
		NeedFirst: red,
		Floor:     snap.CourtFloor,
		Over:      c.Over,
		Free:      c.Free,
	}
}

// applyCourtCall sets the section and, for somebody who is answering the court,
// takes out every cue that names another place to go or a reason to stay. Build
// calls it last, when all the views it takes out are there. The views for needs,
// for talk and for goods that can change hands in the room stay.
func applyCourtCall(p *Payload, snap *sim.Snapshot, a *sim.ActorSnapshot) {
	p.CourtCall = buildCourtCall(snap, a)
	// Somebody whom the Magistrate asks is at the court too, also when an operator
	// brought him in and nobody was called (LLM-1328).
	answering := a != nil && (a.CourtCall.Answering() || a.CourtQuestion != nil)
	// Wakes of this turn that no longer fit: the call, when the section is gone
	// since the turn started, and for somebody answering the court those that would
	// send them away. A new list, because the caller keeps the old one.
	var kept []sim.WarrantMeta
	for _, w := range p.Warrants {
		r, ok := w.Reason.(sim.CourtCallWarrantReason)
		if (ok && !r.Over && p.CourtCall == nil) || (answering && sim.CourtSilencesKind(w.Kind())) {
			continue
		}
		kept = append(kept, w)
	}
	p.Warrants = kept
	if !answering {
		return
	}
	p.DutySteer = nil
	p.DutyPending = false
	p.EveningLeisure = nil
	p.SummonsForYou = nil // a neighbor's messenger gives way to the Magistrate
	p.TurnInChoice = nil
	p.KnockWake = nil
	p.BakeChoice = nil
	p.Restocking = nil
	p.FarmUpkeep = p.FarmUpkeep.LossOnly() // the errand goes, the loss stays (LLM-1005)
	holdCollectWalks(p)
	p.StallRepairBuy = nil
	p.Forage = nil
	p.WorkClothes = nil
	p.WardWant = nil
	p.HomeWood = p.HomeWood.WorryOnly()
	p.SeekWorkPlaces = nil
	p.WrightRounds = nil
	p.PublicWorks = nil
	p.Actor.Rounds = nil
	if p.StallRepair.HasWalkToSupplier() {
		p.StallRepair = nil
	}
	if p.Hearth.HasWalkToSupplier() {
		p.Hearth = nil
	}
	if p.Lodging != nil && p.Lodging.RenewalDue {
		p.Lodging.RenewalPullDeferred = true // "renew when next at the inn", not "go now"
	}
	// The places and their ids stay as facts, without "head there whenever you
	// wish". A hired job wants the same of that line, so it is the same switch. Once the
	// court is over they may.
	if p.Anchors != nil && (a.CourtQuestion != nil || !a.CourtCall.IsOver()) {
		p.Anchors.HeldByJob = true
	}
	if p.Laboring != nil {
		p.Laboring.AtCourt = true
	}
	if p.LaborEnRoute != nil {
		p.LaborEnRoute.AtCourt = true
	}
	for i := range p.HandsOnTheWay {
		p.HandsOnTheWay[i].AtCourt = true
	}
	if p.BookedWork != nil {
		p.BookedWork.AtCourt = true
	}
	for i := range p.BookedHands {
		p.BookedHands[i].AtCourt = true
	}
	for i := range p.WageDebts {
		p.WageDebts[i].AtCourt = true
	}
}

// courtCallFloorText tells a villager who is not there yet that the court can be the place
// for a matter of their own (LLM-1510). "may": he decides whether he opens the floor, and
// there is none when the court's time runs out. It stands after the matter of the day, so
// that the two are not taken for one. Whoever waits in the room does not read it: the
// Magistrate opens the floor there in his own words.
const courtCallFloorText = "When he has ruled, he may also hear people who have a matter of their own. "

// renderCourtCall writes the section. The place's id rides in the line, as in the
// duty steer, so move_to works from anywhere in the village.
func renderCourtCall(b *strings.Builder, v *CourtCallView) {
	if v == nil {
		return
	}
	place := sim.WithDefiniteArticle(sanitizeInline(v.Place))
	target := fmt.Sprintf("%s (destination: %s)", place, sanitizeInline(string(v.PlaceID)))
	matter := sanitizeInline(v.Matter)
	when := "at " + v.When
	if v.When == "" {
		when = "soon"
	}
	switch {
	case v.Over:
		b.WriteString("## The court is over\n")
		fmt.Fprintf(b, "The Magistrate has closed his court at %s and gone, and hears nothing more that is said here. ", place)
		if !v.Free {
			b.WriteString("Those who are still here may talk over what was said. ")
		}
		switch {
		case v.NeedFirst:
			b.WriteString("Your own need is urgent: see to it first.\n\n")
		case v.Free:
			// Speaking ends the turn, so a goodbye alone leaves them standing there.
			b.WriteString("The court keeps you here no longer. If you mean to go, walk there (move_to): a goodbye by itself takes you nowhere.\n\n")
		default:
			b.WriteString("Nothing calls you away just yet: stay a while, or go about your day.\n\n")
		}
	case v.Here:
		b.WriteString("## The Magistrate's court\n")
		if v.Sitting {
			fmt.Fprintf(b, "The Magistrate holds his court here, at %s. ", place)
		} else {
			fmt.Fprintf(b, "The Magistrate holds his court here, at %s, %s. ", place, when)
		}
		fmt.Fprintf(b, "The matter: %s\n", matter)
		if v.Summoned {
			b.WriteString("He would hear you on it. ")
		}
		if v.NeedFirst {
			b.WriteString("Your own need is urgent: you may go and see to it, and come back.\n\n")
		} else {
			b.WriteString("Nothing calls you away while the court lasts: stay for it, or leave if you choose.\n\n")
		}
	case v.Summoned:
		b.WriteString("## The Magistrate has sent for you\n")
		if v.Sitting {
			fmt.Fprintf(b, "The Magistrate is holding his court at %s now, and would hear you. ", target)
		} else {
			fmt.Fprintf(b, "The Magistrate holds his court at %s %s, and would hear you there. ", target, when)
		}
		fmt.Fprintf(b, "The matter: %s\n", matter)
		if v.Floor {
			b.WriteString(courtCallFloorText)
		}
		if v.NeedFirst {
			b.WriteString("See to your urgent need first. ")
		}
		if v.Coming {
			b.WriteString("You are on your way there.\n\n")
		} else {
			b.WriteString("Walk there (move_to) to answer him, or stay and let it go unanswered.\n\n")
		}
	default:
		b.WriteString("## The Magistrate holds court today\n")
		if v.Sitting {
			fmt.Fprintf(b, "The Magistrate is hearing a matter at %s now, and all are welcome. ", target)
		} else {
			fmt.Fprintf(b, "The Magistrate hears a matter at %s %s, and all are welcome. ", target, when)
		}
		fmt.Fprintf(b, "The matter: %s\n", matter)
		if v.Floor {
			b.WriteString(courtCallFloorText)
		}
		if v.Coming {
			b.WriteString("You are on your way there.\n\n")
		} else {
			b.WriteString("You may walk there (move_to) to hear it, or go on with your own day.\n\n")
		}
	}
}

// renderCourtCallWarrantLine is why the villager has a turn now. The section
// carries the place, the hour and the matter.
func renderCourtCallWarrantLine(n int, r sim.CourtCallWarrantReason) string {
	var line string
	switch {
	case r.Free:
		line = "The Magistrate's court is over, and it keeps you at the Meeting House no longer."
	case r.Left:
		line = "The Magistrate has closed the court and left the Meeting House."
	case r.Over && r.Sat:
		line = "Word goes round that the Magistrate's court is over. Everyone is free to go about their day."
	case r.Over:
		line = "Word has come that the Magistrate's court will not sit after all. Everyone is free to go about their day."
	case r.Woken:
		line = "A knock at the door has woken you: the Magistrate has sent for you."
	case r.Summoned && r.Again:
		line = "The Magistrate still waits for your answer, and you have not set out."
	case r.Summoned:
		line = "Word has come to you: the Magistrate has sent for you."
	default:
		line = "Word goes round the village: the Magistrate holds court today."
	}
	return fmt.Sprintf("%d. %s\n", n, line)
}
