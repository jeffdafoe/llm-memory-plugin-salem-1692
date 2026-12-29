package sim

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// labor_lapse.go — LLM-1352: a job agreed for the next opening that did not come to pass,
// because one of the two called it off or the two did not meet to begin it.
//
// A job for now that comes to nothing within the half hour ends in silence. A promise for
// the morning does not: the one who waited is told that the other did not come, the one who
// stayed away that the job is lost, both remember it about each other, and each has a row
// on the record that the Magistrate reads (Jeff, 2026-12-17). The line says who came and
// who did not, and why when the engine knows it. It blames nobody, and no coins move.

// BookingOutcome is what became of a booked job that never began.
type BookingOutcome string

const (
	BookingCalledOff      BookingOutcome = "called_off"        // By called it off to the other's face
	BookingHandAbsent     BookingOutcome = "hand_absent"       // the worker did not come
	BookingOwnerAbsent    BookingOutcome = "owner_absent"      // the employer was not at the workplace
	BookingBothAbsent     BookingOutcome = "both_absent"       // neither came
	BookingMissed         BookingOutcome = "missed_each_other" // both came, not together
	BookingNotBegun       BookingOutcome = "not_begun"         // nothing came of it, and the engine does not know whose absence it was
	BookingOwnerCannotPay BookingOutcome = "owner_cannot_pay"  // both came, and the pay was not there
	BookingPartyGone      BookingOutcome = "party_gone"        // By has left the village
	BookingNoWorkplace    BookingOutcome = "no_workplace"      // the employer keeps the workplace no more
)

// The two roles in a job, as the rows and BookingLapse.By name them.
const (
	LaborRoleWorker   = "worker"
	LaborRoleEmployer = "employer"
)

// BookingLapse is the end of a booked job that never began, as LaborResolved carries it.
type BookingLapse struct {
	Outcome BookingOutcome
	By      string // LaborRoleWorker or LaborRoleEmployer, for CalledOff and PartyGone
	Why     string // what held the absent one ("asleep"); "" when the engine does not know
	Place   string // the workplace, with its article
	Payment string // the agreed pay, for OwnerCannotPay
}

// lapseParty is one of the two in a sentence: as subject, as object, and with the past of
// "to be".
type lapseParty struct{ subj, obj, was string }

func namedLapseParty(name, fallback string) lapseParty {
	if name == "" {
		name = fallback
	}
	return lapseParty{name, name, "was"}
}

var (
	lapseYou = lapseParty{"you", "you", "were"}
	lapseMe  = lapseParty{"I", "me", "was"}
)

// sentence is the lapse in one sentence without its full stop, told of the two parties as
// the caller sees them.
func (l BookingLapse) sentence(worker, employer lapseParty) string {
	by := worker
	if l.By == LaborRoleEmployer {
		by = employer
	}
	why := ""
	if l.Why != "" {
		why = ", being " + l.Why
	}
	end := ""
	switch l.Outcome {
	case BookingCalledOff:
		end = fmt.Sprintf("and %s called it off", by.subj)
	case BookingHandAbsent:
		end = fmt.Sprintf("but %s did not come%s", worker.subj, why)
	case BookingOwnerAbsent:
		end = fmt.Sprintf("but %s %s not there when it was to begin%s", employer.subj, employer.was, why)
	case BookingBothAbsent:
		end = "but neither of the two came"
	case BookingMissed:
		end = "but the two missed each other there"
	case BookingNotBegun:
		end = "but nothing came of it"
	case BookingOwnerCannotPay:
		end = fmt.Sprintf("but when it was to begin %s could not pay the %s agreed", employer.subj, l.Payment)
	case BookingPartyGone:
		end = fmt.Sprintf("but %s left the village before it", by.subj)
	default:
		end = fmt.Sprintf("but %s kept no workplace there any more", employer.subj)
	}
	place := l.Place
	if place == "" {
		place = "the workplace"
	}
	s := fmt.Sprintf("%s had promised to work for %s at %s, %s", worker.subj, employer.obj, place, end)
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// LineFor is the lapse as one party is told it, in the past tense, because it is also the
// text of that party's record.
func (l BookingLapse) LineFor(role, otherName string) string {
	worker, employer := lapseYou, namedLapseParty(otherName, "your employer")
	if role == LaborRoleEmployer {
		worker, employer = namedLapseParty(otherName, "the hand you took on"), lapseYou
	}
	return l.sentence(worker, employer) + ". The work never began, and nothing is owed for it."
}

// ThirdPersonLine is the lapse as the court reads it, without a full stop.
func (l BookingLapse) ThirdPersonLine(workerName, employerName string) string {
	return l.sentence(namedLapseParty(workerName, "a worker"), namedLapseParty(employerName, "an employer"))
}

// factFor is the lapse as one party remembers it about the other.
func (l BookingLapse) factFor(role, otherName string) string {
	worker, employer := lapseMe, namedLapseParty(otherName, "my employer")
	if role == LaborRoleEmployer {
		worker, employer = namedLapseParty(otherName, "the hand I took on"), lapseMe
	}
	return l.sentence(worker, employer) + "."
}

// laborPlace names the employer's workplace for a lapse line.
func laborPlace(w *World, employer *Actor) string {
	if employer == nil || employer.WorkStructureID == "" {
		return ""
	}
	if st := w.Structures[employer.WorkStructureID]; st == nil || st.DisplayName == "" {
		return ""
	}
	return WithDefiniteArticle(structureLabel(w, employer.WorkStructureID))
}

const heldByOtherWork = "at other work"

// heldBy says what keeps somebody from their promised work at now, or "".
func heldBy(w *World, a *Actor, now time.Time) string {
	switch {
	case a == nil:
		return ""
	case answersCourt(w, a, now):
		return "at the Magistrate's court"
	case actorAsleepAt(a, now):
		return "asleep"
	case workerHasLiveJob(w, a.ID):
		return heldByOtherWork
	}
	return ""
}

// lapseBooking ends a booked job that never began, or one that was booked and did not find
// the two together. World-goroutine-only.
func lapseBooking(w *World, offer *LaborOffer, lapse BookingLapse, at time.Time) {
	if lapse.Place == "" {
		lapse.Place = laborPlace(w, w.Actors[offer.EmployerID])
	}
	offer.lapse = &lapse
	terminal := LaborTerminalStateFailedUnavailable
	if lapse.Outcome == BookingCalledOff {
		terminal = LaborTerminalStateCalledOff
	}
	finalizeLaborTerminal(w, offer, terminal, false, at)
}

// bookingWatch is what the engine saw of the two from the opening to the cutoff, so that a
// lapse names somebody as missing only when that is known. Where each of them stands at the
// last moment does not tell it: an owner may have waited and gone. In memory only: a watch
// that a restart broke is not whole, and then nobody is named.
type bookingWatch struct {
	armed     bool // it ran before the opening, so it has seen all of the time since
	begun     bool
	handCame  bool
	ownerCame bool
	together  bool
	handWhy   string // what held them back, "" when nothing known did or it changed
	ownerWhy  string
}

// sameReason keeps what held somebody back only while it is the same at every look.
func sameReason(before, now string, first bool) string {
	if first || now == before {
		return now
	}
	return ""
}

// watchBooking takes one look at a booked job: at every sweep, and as either of the two
// arrives somewhere (labor_arrival.go), so that a short visit counts. A look past the
// cutoff does not count. World-goroutine-only.
func watchBooking(w *World, offer *LaborOffer, now time.Time) {
	worker, employer := w.Actors[offer.WorkerID], w.Actors[offer.EmployerID]
	if offer.StartsAt.IsZero() || worker == nil || employer == nil {
		return
	}
	b := &offer.watch
	switch {
	case offer.State == LaborStateBooked && now.Before(offer.StartsAt):
		b.armed = true
		return
	case offer.State == LaborStateBooked && now.After(bookingLatestStart(w, worker, employer, offer.StartsAt)):
		return
	case offer.State == LaborStateEnRoute && !now.Before(offer.EnRouteDeadline):
		return
	}
	first := !b.begun
	b.begun = true
	ws := employer.WorkStructureID
	owner := actorAtWorkpost(w, employer, ws)
	hand := atWorkplaceVicinity(w, worker, ws)
	b.together = b.together || (owner && hand)
	b.ownerCame = b.ownerCame || owner
	b.handCame = b.handCame || hand || offer.EnRouteWaiting
	handWhy := heldBy(w, worker, now)
	if offer.State == LaborStateEnRoute && handWhy == heldByOtherWork {
		handWhy = "" // the other work is this job
	}
	b.handWhy = sameReason(b.handWhy, handWhy, first)
	b.ownerWhy = sameReason(b.ownerWhy, heldBy(w, employer, now), first)
}

// unkeptBooking reports who was missing when a booked job has run out of time.
// World-goroutine-only.
func unkeptBooking(w *World, offer *LaborOffer) BookingLapse {
	worker, employer := w.Actors[offer.WorkerID], w.Actors[offer.EmployerID]
	b := offer.watch
	switch {
	case worker == nil:
		return BookingLapse{Outcome: BookingPartyGone, By: LaborRoleWorker}
	case employer == nil:
		return BookingLapse{Outcome: BookingPartyGone, By: LaborRoleEmployer}
	case !LaborHoldsWorker(employer.WorkStructureID):
		return BookingLapse{Outcome: BookingNoWorkplace}
	case !b.armed || !b.begun || b.together:
		// Together, and still it did not begin: something kept the worker from it.
		return BookingLapse{Outcome: BookingNotBegun}
	case b.handCame && b.ownerCame:
		return BookingLapse{Outcome: BookingMissed}
	case b.handCame:
		return BookingLapse{Outcome: BookingOwnerAbsent, Why: b.ownerWhy}
	case b.ownerCame:
		return BookingLapse{Outcome: BookingHandAbsent, Why: b.handWhy}
	default:
		return BookingLapse{Outcome: BookingBothAbsent}
	}
}

// LaborCallOffResult is CallOffWork's value.
type LaborCallOffResult struct {
	ID        LaborID
	OtherName string
}

// CallOffWork returns the Command for either party of a booked job to call it off with the
// words say, while the two are together (LLM-1352). A promise is not taken back behind
// somebody's back: without this a worker says "I can't come after all", and the engine still
// walks him to the shop in the morning. Once the worker has set out there is nothing left
// to call off.
//
// The words go first, and a call whose words are refused changes nothing. That is the other
// way round from the answers (SpeakAlongside), where a deal must not be lost to a rule of
// conversation: here the telling is the act.
func CallOffWork(callerID ActorID, laborID LaborID, say string, hasNewNews bool, at time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			caller, ok := w.Actors[callerID]
			if !ok {
				return nil, fmt.Errorf("CallOffWork: caller %q not in world", callerID)
			}
			offer := w.LaborLedger[laborID]
			if offer == nil || (offer.WorkerID != callerID && offer.EmployerID != callerID) {
				return nil, fmt.Errorf("call_off_work: you have no promised work with the id %d — re-check the labor_id.", laborID)
			}
			role, otherID := LaborRoleWorker, offer.EmployerID
			if offer.EmployerID == callerID {
				role, otherID = LaborRoleEmployer, offer.WorkerID
			}
			name := actorDisplayName(w, otherID)
			if offer.State != LaborStateBooked {
				return nil, fmt.Errorf("call_off_work: that work is not waiting for its day (it is %s), so there is nothing to call off.", offer.State)
			}
			if answersCourt(w, caller, at) {
				return nil, errors.New("call_off_work: you are answering the Magistrate's court — see to your promised work afterwards.")
			}
			other := w.Actors[otherID]
			if other == nil || caller.CurrentHuddleID == "" || other.CurrentHuddleID != caller.CurrentHuddleID {
				return nil, fmt.Errorf("call_off_work: %s is not in your conversation — a promise is called off to their face, when you are together.", name)
			}
			if _, err := SpeakTo(callerID, say, name, nil, hasNewNews, at).Fn(w); err != nil {
				return nil, fmt.Errorf("call_off_work: your words did not go out, so the promise stands. %w", err)
			}
			lapseBooking(w, offer, BookingLapse{Outcome: BookingCalledOff, By: role}, at)
			return LaborCallOffResult{ID: laborID, OtherName: name}, nil
		},
	}
}

// laborLapseParty is one present party of a lapse and the other's name.
type laborLapseParty struct {
	party, other *Actor // other is nil when gone
	role         string
	text         string
}

func laborLapseParties(w *World, res *LaborResolved) []laborLapseParty {
	if res == nil || res.Lapse == nil {
		return nil
	}
	worker, employer := w.Actors[res.WorkerID], w.Actors[res.EmployerID]
	var out []laborLapseParty
	for _, p := range []laborLapseParty{
		{party: worker, other: employer, role: LaborRoleWorker},
		{party: employer, other: worker, role: LaborRoleEmployer},
	} {
		if p.party == nil {
			continue
		}
		name := ""
		if p.other != nil {
			name = p.other.DisplayName
		}
		p.text = res.Lapse.LineFor(p.role, name)
		out = append(out, p)
	}
	return out
}

// RecordLaborLapseNotices tells each party of a lapsed booking, with the same line that
// their row carries. The one who called it off knows, and is not told. A party with a
// pending notice for this job is skipped, as in RecordLaborUnpaidNotices. MUST run on the
// world goroutine, inside the LaborResolved emit.
func RecordLaborLapseNotices(w *World, res *LaborResolved) {
	for _, p := range laborLapseParties(w, res) {
		if res.Lapse.Outcome == BookingCalledOff && res.Lapse.By == p.role {
			continue
		}
		told := false
		for _, n := range p.party.Notices {
			if c, ok := n.Data.(LaborLapsedChange); ok && c.LaborID == res.LaborID {
				told = true
			}
		}
		if !told {
			RecordChangeNotice(w, p.party, LaborLapsedChange{LaborID: res.LaborID, Text: p.text}, res.At)
		}
	}
}

// RecordLaborLapse writes each party's labor_lapsed ring entry and durable row, the shape of
// RecordLaborUnpaid: no HuddleID, since the sweep acts outside any conversation, and the
// other party by id. Both are residents: only an employer with a workplace takes a booking,
// and a worker is never a traveler. Best effort, like every action-log row.
func RecordLaborLapse(w *World, res *LaborResolved) {
	for _, p := range laborLapseParties(w, res) {
		if isVisitorParty(w, p.party.ID) {
			continue
		}
		otherName := ""
		if p.other != nil {
			otherName = p.other.DisplayName
		}
		if _, err := AppendActionLogEntry(ActionLogEntry{
			ActorID:          p.party.ID,
			OccurredAt:       res.At,
			ActionType:       ActionTypeLaborLapsed,
			Text:             p.text,
			CounterpartyName: otherName,
			Amount:           res.Reward,
		}).Fn(w); err != nil {
			log.Printf("sim/labor: append labor_lapsed for %s (labor %d): %v", p.party.DisplayName, res.LaborID, err)
		}
		payload := map[string]any{
			"labor_id":     uint64(res.LaborID),
			"role":         p.role,
			"counterparty": otherName,
			"amount":       res.Reward,
			"duration_min": res.DurationMin,
			"outcome":      string(res.Lapse.Outcome),
			"place":        res.Lapse.Place,
			"text":         p.text,
		}
		for key, v := range map[string]string{"by": res.Lapse.By, "why": res.Lapse.Why, "payment": res.Lapse.Payment} {
			if v != "" {
				payload[key] = v
			}
		}
		if p.other != nil && !isVisitorParty(w, p.other.ID) {
			payload["counterparty_actor_id"] = string(p.other.ID)
		}
		w.AppendActionLogDurable(DurableActionLogRow{
			ActorID:     p.party.ID,
			OccurredAt:  res.At,
			ActionType:  ActionTypeLaborLapsed,
			Payload:     payload,
			SpeakerName: p.party.DisplayName,
			Source:      "engine",
		})
	}
}

// BookingLapseFromPayload reads a labor_lapsed row back, for the court's line.
func BookingLapseFromPayload(text func(key string) string) BookingLapse {
	return BookingLapse{
		Outcome: BookingOutcome(strings.TrimSpace(text("outcome"))),
		By:      text("by"), Why: text("why"), Place: text("place"), Payment: text("payment"),
	}
}
