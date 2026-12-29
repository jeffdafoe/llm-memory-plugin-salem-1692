package perception

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_booking.go — LLM-1352: what both sides read of a job agreed for the employer's
// next opening, and when a hire made now can begin. The rules are sim's
// (sim/labor_booking.go); this is their snapshot side.

// nextShopOpening is the next opening of the employer's workplace, or ok=false when there
// is none to meet at. The snapshot side of sim's function of the same name.
func nextShopOpening(snap *sim.Snapshot, employer *sim.ActorSnapshot) (time.Time, bool) {
	if employer == nil || !sim.LaborHoldsWorker(employer.WorkStructureID) {
		return time.Time{}, false
	}
	start, end, ok := sim.ShiftWindowBounds(snap, employer)
	if !ok {
		return time.Time{}, false
	}
	return sim.NextOpening(start, end, snap.PublishedAt, snap.VillageLocation)
}

// workplaceLabel is the employer's workplace with its article, or "the workplace" when
// it has no name.
func workplaceLabel(snap *sim.Snapshot, employer *sim.ActorSnapshot) string {
	if employer != nil {
		if label, ok := sim.ResolveStructureLabel(snap, employer.WorkStructureID); ok && label != "" {
			return sim.WithDefiniteArticle(sanitizeInline(label))
		}
	}
	return unnamedWorkplace
}

// unnamedWorkplace is workplaceLabel's answer for a workplace with no name.
const unnamedWorkplace = "the workplace"

// bookingOf returns the job workerID has promised and not begun, or nil.
func bookingOf(snap *sim.Snapshot, workerID sim.ActorID) *sim.LaborOffer {
	var best *sim.LaborOffer
	for _, o := range snap.LaborLedger {
		if o == nil || o.State != sim.LaborStateBooked || o.WorkerID != workerID {
			continue
		}
		if best == nil || o.ID < best.ID {
			best = o
		}
	}
	return best
}

// promisedSoon reports whether the worker has promised a job that begins too soon to take
// another before it. mayWait: that other one may begin with a wait for its owner.
func promisedSoon(snap *sim.Snapshot, workerID sim.ActorID, mayWait bool) bool {
	b := bookingOf(snap, workerID)
	return b != nil && sim.BookingCrowdsNow(b.StartsAt, snap.PublishedAt, mayWait)
}

// promisedTo reports whether the worker has promised this employer a job. The two have
// their deal, and neither cue draws them into another before it is done; left in, each
// would be asked again on the very next turn. This is the cue's alone: sim would let them.
func promisedTo(snap *sim.Snapshot, workerID, employerID sim.ActorID) bool {
	b := bookingOf(snap, workerID)
	return b != nil && b.EmployerID == employerID
}

// laborStarts reports when a job between the two could begin: now, at the employer's next
// opening, either or neither. The snapshot side of sim's resolveLaborStart; a job for now
// is judged by the shortest length there is, because its length is not known yet.
func laborStarts(snap *sim.Snapshot, employer *sim.ActorSnapshot, workerID sim.ActorID) (now, later bool) {
	now = !awayFromShutPost(snap, employer) && !partyGuest(snap.Actors[workerID]) && !promisedSoon(snap, workerID, hireSendsToWorkplace(snap, employer, snap.Actors[workerID]))
	if _, opens := nextShopOpening(snap, employer); opens {
		later = bookingOf(snap, workerID) == nil
	}
	if worker := snap.Actors[workerID]; worker != nil && worker.Guest != nil { // sim's guestLeavesBeforeJob
		opens, _ := nextShopOpening(snap, employer)
		now = now && worker.Guest.HasTimeForJob(snap.PublishedAt.Add(sim.LaborEnRouteWaitDefault), sim.MinLaborDurationMinutes)
		later = later && worker.Guest.HasTimeForJob(opens, sim.MinLaborDurationMinutes)
	}
	return now, later
}

// applyHireStarts fills the hiring cue's split of HireableWorkers.
func applyHireStarts(p *Payload, snap *sim.Snapshot, subject *sim.ActorSnapshot) {
	for _, id := range p.HireableWorkers {
		now, later := laborStarts(snap, subject, id)
		if now {
			p.HireNow = append(p.HireNow, id)
		}
		if later {
			p.HireLater = append(p.HireLater, id)
		}
	}
	p.HireSendsToWorkplace = len(p.HireNow) > 0 && hireSendsToWorkplace(snap, subject, nil)
	if len(p.HireLater) > 0 {
		opens, _ := nextShopOpening(snap, subject)
		p.HireOpens = sim.LaborStartProse(opens, snap.PublishedAt, snap.VillageLocation)
		p.HirePlace = workplaceLabel(snap, subject)
	}
}

// applySolicitStarts fills when the solicit audience could take the subject on, and which
// of the employers the cue names can do only one of the two.
func applySolicitStarts(p *Payload, snap *sim.Snapshot, subjectID sim.ActorID, subject *sim.ActorSnapshot) {
	for _, group := range [][]HuddleMember{p.Surroundings.HuddleMembers, p.Surroundings.CoPresent} {
		for _, m := range group {
			if !isSolicitableEmployer(snap, subjectID, subject, m.ID) {
				continue
			}
			now, later := laborStarts(snap, snap.Actors[m.ID], subjectID)
			p.SolicitNow, p.SolicitLater = p.SolicitNow || now, p.SolicitLater || later
		}
	}
	for _, id := range p.SolicitableEmployers {
		switch now, later := laborStarts(snap, snap.Actors[id], subjectID); {
		case now && !later:
			p.SolicitOnlyNow = append(p.SolicitOnlyNow, id)
		case later && !now:
			p.SolicitOnlyLater = append(p.SolicitOnlyLater, id)
		}
	}
}

// pendingStart is when an offer still to be answered begins, in words, or "" when an
// accept now would begin it: always for a job for now, and for one whose opening has
// passed while the offer stood (sim's laborAcceptStart).
func pendingStart(snap *sim.Snapshot, o *sim.LaborOffer) string {
	if !o.StartsAt.After(snap.PublishedAt) {
		return ""
	}
	return sim.LaborStartProse(o.StartsAt, snap.PublishedAt, snap.VillageLocation)
}

// bookedView projects a booked offer for one of its two sides.
func bookedView(snap *sim.Snapshot, o *sim.LaborOffer, subject, other sim.ActorID) BookedJobView {
	s, with := snap.Actors[subject], snap.Actors[other]
	return BookedJobView{
		LaborID:     o.ID,
		Other:       other,
		WithYou:     s != nil && with != nil && s.CurrentHuddleID != "" && s.CurrentHuddleID == with.CurrentHuddleID,
		When:        sim.LaborStartProse(o.StartsAt, snap.PublishedAt, snap.VillageLocation),
		Place:       workplaceLabel(snap, snap.Actors[o.EmployerID]),
		Due:         !snap.PublishedAt.Before(o.StartsAt),
		Reward:      o.Reward,
		RewardItems: o.RewardItems,
		DurationMin: o.DurationMin,
	}
}

func buildBookedWork(snap *sim.Snapshot, subject sim.ActorID) *BookedJobView {
	if snap == nil {
		return nil
	}
	o := bookingOf(snap, subject)
	if o == nil {
		return nil
	}
	v := bookedView(snap, o, subject, o.EmployerID)
	return &v
}

// buildBookedHands lists the jobs promised to the subject, by LaborID.
func buildBookedHands(snap *sim.Snapshot, subject sim.ActorID) []BookedJobView {
	if snap == nil {
		return nil
	}
	var ids []sim.LaborID
	for id, o := range snap.LaborLedger {
		if o != nil && o.State == sim.LaborStateBooked && o.EmployerID == subject {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var out []BookedJobView
	for _, id := range ids {
		o := snap.LaborLedger[id]
		out = append(out, bookedView(snap, o, subject, o.WorkerID))
	}
	return out
}

// CanCallOffWork reports whether call_off_work is on offer: the subject reads of a promised
// job whose other party is in the conversation (LLM-1352). The line and the tool read the
// same views.
func CanCallOffWork(p Payload) bool {
	if p.BookedWork != nil && p.BookedWork.canCallOff() {
		return true
	}
	for _, h := range p.BookedHands {
		if h.canCallOff() {
			return true
		}
	}
	return false
}

func (v BookedJobView) canCallOff() bool { return v.WithYou && !v.AtCourt }

// renderCallOff is the way out of a promise, given only while the other one is there.
func renderCallOff(b *strings.Builder, v BookedJobView, name string) {
	if v.canCallOff() {
		fmt.Fprintf(b, "%s is here with you: only if the promise cannot be kept, call it off with call_off_work (labor_id %d), telling them in say.\n", name, v.LaborID)
	}
}

// renderBookedWork is the worker's line for a job he has promised. Before its time it
// leaves him free; once it is due it says where he is expected.
func renderBookedWork(b *strings.Builder, v *BookedJobView, nameOf func(sim.ActorID) string, nouns itemNouns) {
	if v == nil {
		return
	}
	terms := fmt.Sprintf("about %s of work for %s", humanizeWorkMinutes(v.DurationMin), formatOfferPayment(v.Reward, v.RewardItems, nouns))
	switch {
	case v.AtCourt:
		fmt.Fprintf(b, "You have promised to work for %s at %s: %s. It has not begun yet.\n", nameOf(v.Other), v.Place, terms)
	case v.Due:
		fmt.Fprintf(b, "You have promised to work for %s at %s: %s. It was to begin %s, and they expect you there.\n", nameOf(v.Other), v.Place, terms, v.When)
	default:
		fmt.Fprintf(b, "You have promised to work for %s: %s. You are expected there %s, when %s opens; until then your time is your own.\n", nameOf(v.Other), terms, v.When, v.Place)
	}
	renderCallOff(b, *v, nameOf(v.Other))
}

// renderBookedHands is the owner's side: who comes, when, and what they are owed.
func renderBookedHands(b *strings.Builder, hands []BookedJobView, nameOf func(sim.ActorID) string, nouns itemNouns) {
	if len(hands) == 0 {
		return
	}
	for _, h := range hands {
		worker := nameOf(h.Other)
		owed := formatOfferPayment(h.Reward, h.RewardItems, nouns)
		length := humanizeWorkMinutes(h.DurationMin)
		switch {
		case h.AtCourt:
			fmt.Fprintf(b, "%s has promised to work for you at %s, about %s. It has not begun yet; %s owed when it's done.\n", worker, h.Place, length, owed)
		case h.Due:
			fmt.Fprintf(b, "%s has promised to work for you at %s, about %s. It was to begin %s, and they have not come yet; %s owed when it's done.\n", worker, h.Place, length, h.When, owed)
		default:
			fmt.Fprintf(b, "%s has promised to work for you, about %s. They come %s, when you open %s, so be there then; %s owed when it's done.\n", worker, length, h.When, h.Place, owed)
		}
		renderCallOff(b, h, worker)
	}
	b.WriteString("Don't hire someone else for the same work meanwhile.\n\n")
}

// hireStartsClause is the hiring cue's word on when a hire can begin and which value of
// offer_work's starts says so. Only the starts that some worker here can keep are named.
func hireStartsClause(p *Payload, nameOf func(sim.ActorID) string) string {
	now := "as soon as they accept"
	if p.HireSendsToWorkplace {
		now = "they go to your workplace as soon as they accept, and it begins when you are both there"
	}
	later := fmt.Sprintf("it begins %s, when you open %s, and they come to you then", p.HireOpens, p.HirePlace)
	switch {
	case len(p.HireLater) == 0:
		return fmt.Sprintf("Pass starts as now: %s.", beginsAt(p.HireSendsToWorkplace, now))
	case len(p.HireNow) == 0:
		return fmt.Sprintf("The work cannot begin now, so pass starts as next_opening: %s.", later)
	}
	clause := fmt.Sprintf("Say in starts when the work begins. With now, %s. With next_opening, %s.", beginsAt(p.HireSendsToWorkplace, now), later)
	for _, id := range p.HireNow {
		if !containsActor(p.HireLater, id) {
			clause += fmt.Sprintf(" %s has other work promised, and can only do a job that starts now.", nameOf(id))
		}
	}
	for _, id := range p.HireLater {
		if !containsActor(p.HireNow, id) {
			clause += fmt.Sprintf(" %s can only promise work for the next opening.", nameOf(id))
		}
	}
	return clause
}

func beginsAt(sends bool, now string) string {
	if sends {
		return now
	}
	return "it begins " + now
}

func containsActor(ids []sim.ActorID, id sim.ActorID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// solicitStartsClause is the same word on the worker's side, also by name where the
// employers here differ.
func solicitStartsClause(p *Payload, nameOf func(sim.ActorID) string) string {
	switch {
	case !p.SolicitLater:
		return "Pass starts as now: it takes effect as soon as they accept. "
	case !p.SolicitNow:
		return "The work cannot begin now, so pass starts as next_opening: it begins when their workplace next opens. "
	}
	clause := "Say in starts when the work begins: now, taking effect as soon as they accept, or next_opening, when their workplace next opens. "
	for _, id := range p.SolicitOnlyNow {
		clause += fmt.Sprintf("%s can take you on only now. ", nameOf(id))
	}
	for _, id := range p.SolicitOnlyLater {
		clause += fmt.Sprintf("%s can take you on only for their next opening. ", nameOf(id))
	}
	return clause
}
