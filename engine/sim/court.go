package sim

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// court.go — the magistrates (LLM-695).
//
// The engine does not parse conversation, so a claim made in talk is never
// checked against the record and an invented dispute has no ending: the
// constable pursued the "theft" of a ledger that never existed as an item for
// eleven days, and the dream pipeline wrote it into identity every night. The
// magistrates close that gap and nothing else. The constable brings a matter
// before them (bring_before_magistrates); the court sits once a day at
// CourtSittingTime, off the map in Salem Town or, with the setting court_live, in
// the Meeting House (court_day.go); an Opus magistrate reads the engine's records
// with read-only tools (engine/sim/court) and rules. What he
// SAYS is free text, delivered as written. What HAPPENS is a closed set the
// engine applies here: no case, found for a party, a party pays another, or the
// court hears no such charge (witchcraft).
//
// The docket and the rulings are durable (court_case, checkpointed like
// recurring_visitor): Salem deploys several times a day, and a case filed in the
// morning must still be heard at noon. A case is heard once it was filed before
// the most recent sitting and is still pending, so a restart after noon hears it
// and a ruled case is never heard twice — no session stamp is needed.

// CourtCaseID is a court_case row id, case-<8hex>.
type CourtCaseID string

// Case status. A pending case waits for the next sitting; a ruled case is the
// court's record and is never reopened.
const (
	CourtCaseStatusPending = "pending"
	CourtCaseStatusRuled   = "ruled"
)

// CourtResult is the closed set of outcomes the engine applies.
type CourtResult string

const (
	// CourtResultNoCase — no case for want of proof. Also the answer to a matter
	// brought again after the court has ruled on it.
	CourtResultNoCase CourtResult = "no_case"
	// CourtResultFoundFor — the court finds for one party; nothing moves.
	CourtResultFoundFor CourtResult = "found_for"
	// CourtResultPay — one party is ordered to hand another a sum of coin.
	CourtResultPay CourtResult = "pay"
	// CourtResultNoSuchCharge — the court hears no charge of witchcraft.
	CourtResultNoSuchCharge CourtResult = "no_such_charge"
)

// Valid reports whether r is one of the four results.
func (r CourtResult) Valid() bool {
	switch r {
	case CourtResultNoCase, CourtResultFoundFor, CourtResultPay, CourtResultNoSuchCharge:
		return true
	}
	return false
}

const (
	// DefaultCourtSittingTime is when the court sits each day, HH:MM in the
	// world's timezone. Noon, so a ruling reaches the parties while they are
	// awake and the night's dream run records it the same day.
	DefaultCourtSittingTime = "12:00"
	// DefaultCourtDailyCaseLimit is how many new matters one constable may bring
	// in a game-day. Each case costs one Opus session.
	DefaultCourtDailyCaseLimit = 2

	// CourtMagistrateModel is the memory-api virtual agent the court session
	// runs on (an Opus model, set on the agent; scene-scoped history, court framing).
	CourtMagistrateModel = "salem-magistrate"

	// MaxCourtParties bounds the villagers one case can name.
	MaxCourtParties = 4
	// MaxCourtComplaintRunes bounds the complaint as brought.
	MaxCourtComplaintRunes = 600
	// MaxCourtWordsRunes bounds the magistrate's words in a ruling.
	MaxCourtWordsRunes = 1500
	// MaxCourtPayOrder bounds a single pay order.
	MaxCourtPayOrder = 1000
)

// CourtParty is one villager named in a case. The name is kept as it was at
// filing so the record reads right after a rename.
type CourtParty struct {
	ActorID ActorID
	Name    string
}

// CourtCase is one matter on the docket, and after the sitting the court's
// record of it.
type CourtCase struct {
	ID          CourtCaseID
	FiledAt     time.Time
	FiledByID   ActorID
	FiledByName string
	Parties     []CourtParty
	Complaint   string
	Status      string
	// Seeded marks a case the operator filed (umbilical /court/file). It does
	// not count toward the filer's daily limit.
	Seeded bool
	// FromFloor marks a case that the Magistrate opened for somebody on the open floor
	// (OpenCourtCase, LLM-1329). The complaint is in his words. It does not count toward
	// the constable's daily limit either, also when it was he who brought it.
	FromFloor bool

	// The ruling. Zero until Status is ruled.
	RuledAt       time.Time
	Result        CourtResult
	FoundForID    ActorID
	PayerID       ActorID
	PayeeID       ActorID
	AmountOrdered int
	AmountPaid    int
	Words         string
	// EndedOrders are the open orders a pay ruling ended (LLM-1266): ones the
	// payer still owed the payee, each named by the magistrate. Persisted with
	// the case so the parties' standing line can name them after a restart.
	EndedOrders []CourtEndedOrder
	// SettledWages are the unpaid wages that a pay ruling settled (LLM-1536). Persisted with
	// the case: they decide what its texts say of a sum that the payer could not cover.
	SettledWages []CourtSettledWage
	// InPerson: the Magistrate gave the ruling in the Meeting House (LLM-1321). The
	// texts about it then say so even with the live court switched off, as after an
	// operator's test.
	InPerson bool
}

// CourtEndedOrder is one order a pay ruling ended, as the ruling text names it.
type CourtEndedOrder struct {
	OrderID OrderID
	Goods   string // "4 shovels"
	Paid    int    // the coins the buyer had paid on it
}

// Clone deep-copies the case (Parties, EndedOrders and SettledWages are the reference fields).
func (c *CourtCase) Clone() *CourtCase {
	if c == nil {
		return nil
	}
	cp := *c
	cp.Parties = append([]CourtParty(nil), c.Parties...)
	cp.EndedOrders = append([]CourtEndedOrder(nil), c.EndedOrders...)
	cp.SettledWages = append([]CourtSettledWage(nil), c.SettledWages...)
	return &cp
}

// Involves reports whether the actor is a party to the case or brought it.
func (c *CourtCase) Involves(id ActorID) bool {
	if c == nil || id == "" {
		return false
	}
	if c.FiledByID == id {
		return true
	}
	for _, p := range c.Parties {
		if p.ActorID == id {
			return true
		}
	}
	return false
}

// PartyName returns the name a party had at filing, or "" when the actor is not
// a party.
func (c *CourtCase) PartyName(id ActorID) string {
	for _, p := range c.Parties {
		if p.ActorID == id {
			return p.Name
		}
	}
	return ""
}

// Concerning names whom the matter concerns, for a text that has just named who brought
// it: somebody who brings a matter of their own is a party to it, and is not named twice.
func (c *CourtCase) Concerning() []string {
	out := make([]string, 0, len(c.Parties))
	for _, p := range c.Parties {
		if p.ActorID != c.FiledByID {
			out = append(out, p.Name)
		}
	}
	if len(out) == 0 {
		return courtPartyNames(c.Parties)
	}
	return out
}

// countsToday reports whether the case counts toward the daily limit of who brought it, on
// the game-day that began at start.
func (c *CourtCase) countsToday(start time.Time) bool {
	return c != nil && c.FiledByID != "" && !c.Seeded && !c.FromFloor && !c.FiledAt.Before(start)
}

func newCourtCaseID() CourtCaseID {
	return CourtCaseID("case-" + randomHex(4))
}

// courtSittingHM parses the sitting time, falling back to the default on a
// malformed setting (the dawn/dusk posture: string setting, parsed at use).
func courtSittingHM(spec string) (int, int) {
	if spec == "" {
		spec = DefaultCourtSittingTime
	}
	h, m, err := ParseHM(spec)
	if err != nil {
		h, m, _ = ParseHM(DefaultCourtSittingTime)
	}
	return h, m
}

func worldLocation(w *World) *time.Location {
	if w.Settings.Location != nil {
		return w.Settings.Location
	}
	return time.Local
}

// MostRecentCourtSitting is the latest sitting at or before now.
func MostRecentCourtSitting(spec string, loc *time.Location, now time.Time) time.Time {
	if loc == nil {
		loc = time.Local
	}
	h, m := courtSittingHM(spec)
	return MostRecentRotationBoundary(now.In(loc), h, m)
}

// NextCourtSittingAfter is the first sitting strictly after t — when a case
// filed at t is heard.
func NextCourtSittingAfter(spec string, loc *time.Location, t time.Time) time.Time {
	if loc == nil {
		loc = time.Local
	}
	h, m := courtSittingHM(spec)
	last := MostRecentRotationBoundary(t.In(loc), h, m)
	local := last.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day()+1, h, m, 0, 0, loc)
}

func courtDailyCaseLimit(w *World) int {
	if w.Settings.CourtDailyCaseLimit > 0 {
		return w.Settings.CourtDailyCaseLimit
	}
	return DefaultCourtDailyCaseLimit
}

// courtCasesFiledToday counts the cases one actor brought this game-day, as the daily limit
// counts them.
func courtCasesFiledToday(w *World, filerID ActorID, now time.Time) int {
	start := gameDayStart(w, now)
	n := 0
	for _, c := range w.CourtCases {
		if c.countsToday(start) && c.FiledByID == filerID {
			n++
		}
	}
	return n
}

// courtResidentByName resolves a villager the court can hear: a resident NPC or
// a player, never a traveler or scenery. An exact name wins; otherwise the
// unique villager whose name ends with the given words ("Gideon Marsh" for
// "Constable Gideon Marsh").
func courtResidentByName(w *World, name string) (*Actor, error) {
	a, err := findCourtResident(w, name)
	if err == nil && a == nil {
		return nil, ModelFacingError{Msg: fmt.Sprintf("no villager named %q is known to the court; name each one as the village knows them.", strings.TrimSpace(name))}
	}
	return a, err
}

// findCourtResident is courtResidentByName for a caller that has more to try when no
// villager has the name: then it returns nil and no error.
func findCourtResident(w *World, name string) (*Actor, error) {
	needle := strings.ToLower(strings.TrimSpace(name))
	if needle == "" {
		return nil, ModelFacingError{Msg: "a party was named with no name."}
	}
	var exact, suffix []*Actor
	for _, a := range w.Actors {
		if a == nil || !courtCanHear(a) {
			continue
		}
		full := strings.ToLower(strings.TrimSpace(a.DisplayName))
		switch {
		case full == needle:
			exact = append(exact, a)
		case strings.HasSuffix(full, " "+needle):
			suffix = append(suffix, a)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = suffix
	}
	switch len(pick) {
	case 1:
		return pick[0], nil
	case 0:
		return nil, nil
	default:
		return nil, ModelFacingError{Msg: fmt.Sprintf("more than one villager answers to %q; give the full name.", strings.TrimSpace(name))}
	}
}

// courtCanHear: residents and players. A traveler is gone before the court sits, and so
// may a guest from another village be, whom a call to court would also hold here,
// and scenery (pen animals, the lamplighter) has no part in a dispute.
func courtCanHear(a *Actor) bool {
	if a.FromElsewhere() || IsVisitorActorID(a.ID) {
		return false
	}
	switch a.Kind {
	case KindNPCStateful, KindNPCShared, KindPC:
		return true
	}
	return false
}

// CourtFileResult is what FileCourtCase returns: the case as filed and when it
// will be heard.
type CourtFileResult struct {
	Case    *CourtCase
	HeardAt time.Time
	// Message is the filer's tool result.
	Message string
}

// FileCourtCase puts a matter on the docket. The constable's tool calls it with
// operator=false: the filer must carry the constable attribute and is held to
// the daily limit. The umbilical seeding route calls it with operator=true: the
// filer may be any villager and the limit does not apply.
func FileCourtCase(filerID ActorID, partyNames []string, complaint string, now time.Time, operator bool) Command {
	return Command{Fn: func(w *World) (any, error) {
		filer := w.Actors[filerID]
		if filer == nil {
			return nil, fmt.Errorf("court: unknown filer %q", filerID)
		}
		if !operator && !ActorIsConstable(filer) {
			return nil, ModelFacingError{Msg: "only the constable brings matters before the magistrates."}
		}
		if operator && !courtCanHear(filer) {
			return nil, fmt.Errorf("court: %s cannot bring a matter before the court", filer.DisplayName)
		}
		words, err := courtComplaint(complaint)
		if err != nil {
			return nil, err
		}
		parties, err := courtPartiesByName(w, partyNames)
		if err != nil {
			return nil, err
		}
		if !operator {
			limit := courtDailyCaseLimit(w)
			if courtCasesFiledToday(w, filerID, now) >= limit {
				return nil, ModelFacingError{Msg: "the court's docket for this sitting is full; bring it at the next."}
			}
		}
		c := newCourtCase(w, filer, parties, words, now)
		c.Seeded = operator
		recordCourtCase(w, c, filer, now)
		heard := courtHeardAt(w, now)
		log.Printf("sim/court: %s brought %s before the magistrates (%s): %q — heard %s",
			filer.DisplayName, c.ID, joinCourtNames(courtPartyNames(parties)), words, heard.Format(time.RFC3339))
		hearing := courtHearingFor(heard, now, worldLocation(w))
		return CourtFileResult{
			Case:    c.Clone(),
			HeardAt: heard,
			Message: courtFiledMessage(hearing, CourtSittingPhrase(w.Settings.CourtSittingTime), courtLive(w)),
		}, nil
	}}
}

// courtComplaint checks the words of a complaint, and returns them on one line: they are
// shown between quote marks in what the court and the villagers read (LLM-1450).
func courtComplaint(text string) (string, error) {
	text, _ = SanitizeText(text, 0)
	if text == "" {
		return "", ModelFacingError{Msg: "say what the matter is — the complaint cannot be empty."}
	}
	if utf8.RuneCountInString(text) > MaxCourtComplaintRunes {
		return "", ModelFacingError{Msg: fmt.Sprintf("the complaint is too long; put it in under %d characters.", MaxCourtComplaintRunes)}
	}
	return text, nil
}

// courtPartiesByName resolves the people whom a matter concerns, each of them once.
func courtPartiesByName(w *World, names []string) ([]CourtParty, error) {
	if len(names) == 0 {
		return nil, ModelFacingError{Msg: "name the villagers the matter concerns."}
	}
	if len(names) > MaxCourtParties {
		return nil, ModelFacingError{Msg: fmt.Sprintf("a matter may name at most %d villagers.", MaxCourtParties)}
	}
	var parties []CourtParty
	seen := map[ActorID]bool{}
	for _, n := range names {
		a, err := courtResidentByName(w, n)
		if err != nil {
			return nil, err
		}
		if seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		parties = append(parties, CourtParty{ActorID: a.ID, Name: a.DisplayName})
	}
	return parties, nil
}

// newCourtCase puts a new case on the docket. The caller sets what kind it is, and then
// tells the village of it (recordCourtCase).
func newCourtCase(w *World, filer *Actor, parties []CourtParty, complaint string, now time.Time) *CourtCase {
	if w.CourtCases == nil {
		w.CourtCases = make(map[CourtCaseID]*CourtCase)
	}
	id := newCourtCaseID()
	for _, exists := w.CourtCases[id]; exists; _, exists = w.CourtCases[id] {
		id = newCourtCaseID()
	}
	c := &CourtCase{
		ID:          id,
		FiledAt:     now,
		FiledByID:   filer.ID,
		FiledByName: filer.DisplayName,
		Parties:     parties,
		Complaint:   complaint,
		Status:      CourtCaseStatusPending,
	}
	w.CourtCases[id] = c
	return c
}

// recordCourtCase puts the notice of a new case on the boards, and writes it into the
// memory of who brought it: the ring entry and the durable row.
func recordCourtCase(w *World, c *CourtCase, filer *Actor, now time.Time) {
	syncPublicWorksNews(w, now) // the hearing notice goes up (LLM-706)
	names := courtPartyNames(c.Parties)
	if _, err := AppendActionLogEntry(ActionLogEntry{
		ActorID:          filer.ID,
		OccurredAt:       now,
		ActionType:       ActionTypeBroughtCase,
		Text:             c.Complaint,
		HuddleID:         filer.CurrentHuddleID,
		CounterpartyName: joinCourtNames(names),
		PanelLine:        courtBroughtPanelLine(c, courtLive(w)),
	}).Fn(w); err != nil {
		log.Printf("sim/court: append brought_case for %s: %v", filer.DisplayName, err)
	}
	w.AppendActionLogDurable(DurableActionLogRow{
		ActorID:    filer.ID,
		OccurredAt: now,
		ActionType: ActionTypeBroughtCase,
		Payload: map[string]any{
			"case_id":   string(c.ID),
			"parties":   names,
			"complaint": c.Complaint,
		},
		SpeakerName: filer.DisplayName,
		HuddleID:    filer.CurrentHuddleID,
		Source:      "engine",
	})
}

// courtBroughtPanelLine is the line that the admin's Village tab shows for a new case.
func courtBroughtPanelLine(c *CourtCase, live bool) string {
	court := "the magistrates in Salem Town"
	if live || c.FromFloor {
		court = "the Magistrate"
	}
	return fmt.Sprintf("%s brings a matter before %s, concerning %s: %s", c.FiledByName, court, joinCourtNames(c.Concerning()), QuoteWords(c.Complaint))
}

func courtPartyNames(parties []CourtParty) []string {
	out := make([]string, 0, len(parties))
	for _, p := range parties {
		out = append(out, p.Name)
	}
	return out
}

// joinCourtNames joins names as prose: "A", "A and B", "A, B and C".
func joinCourtNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// CourtCasesToHear returns, oldest first, the pending cases the court should
// hear now without an audience: those filed before the docket of the most recent
// sitting closed (courtDocketLead). force returns every pending case regardless of
// the sitting (the umbilical's sit-now route).
func CourtCasesToHear(now time.Time, force bool) Command {
	return Command{Fn: func(w *World) (any, error) {
		closed := MostRecentCourtSitting(w.Settings.CourtSittingTime, worldLocation(w), now).Add(-courtDocketLead(w))
		return pendingCourtCases(w, func(c *CourtCase) bool { return force || c.FiledAt.Before(closed) }), nil
	}}
}

// CourtRequestMailTo replies with the agent who gets the Magistrate's requests to see more
// (LLM-1319), or "" when they are not mailed.
func CourtRequestMailTo() Command {
	return Command{Fn: func(w *World) (any, error) { return strings.TrimSpace(w.Settings.CourtRequestMailTo), nil }}
}

// CourtCaseList returns every case, newest first — the umbilical read.
func CourtCaseList() Command {
	return Command{Fn: func(w *World) (any, error) {
		out := make([]*CourtCase, 0, len(w.CourtCases))
		for _, c := range w.CourtCases {
			if c != nil {
				out = append(out, c.Clone())
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].FiledAt.After(out[j].FiledAt) })
		return out, nil
	}}
}

// CourtRuling is the magistrate's ruling as he gave it, names unresolved.
type CourtRuling struct {
	Result    CourtResult
	FoundFor  string
	Payer     string
	Payee     string
	Amount    int
	Words     string
	DecidedAt time.Time
	// EndsOrders are the orders a pay ruling ends (LLM-1266), as the magistrate
	// named them; each must be one the payer still owes the payee.
	EndsOrders []OrderID
	// SettlesWages are the unpaid wages that a pay ruling settles (LLM-1536), by job. nil
	// when the magistrate did not say; empty when he said that it settles none.
	SettlesWages []LaborID

	// InPerson: the ruling is given in the Meeting House (RuleInCourt). HeardBy is who
	// was there and hears the words as speech: no wake for them.
	InPerson bool
	HeardBy  map[ActorID]bool

	// Recovered marks a ruling read back from the durable record rather than
	// given in a session: the engine crashed after some of the ruling's rows
	// were written and before a checkpoint saved the case and the purses, so
	// the case reloaded pending. Applying it finishes the SAME ruling: the case
	// takes the recorded result, words and time; a pay order moves exactly
	// RecoveredPaid again (the purses rolled back with the case) and fails
	// rather than change the outcome if the payer can no longer cover it; and
	// only the durable rows the record is MISSING are written —
	// RecordedRulingFor and PaymentRecorded say which exist. A payment already
	// on record is not credited to the coin record again (the boot seed read it).
	Recovered         bool
	RecoveredPaid     int
	RecordedRulingFor map[ActorID]bool
	PaymentRecorded   bool
	// RecordedPayment is the payment row on record, when there is one; recovery
	// refuses unless its payer, payee and amount are the ruling's.
	RecordedPayment CourtPaymentRow
	// RecoveredEndedOrders are the orders the recorded ruling ended. A record
	// without them (written before LLM-1266, or a ruling that ended none) ends
	// none: recovery replays what the ruling decided, never a fresh scan.
	RecoveredEndedOrders []CourtEndedOrder
	// RecoveredSettledWages are the unpaid wages the recorded ruling settled (LLM-1536).
	RecoveredSettledWages []CourtSettledWage
}

// CourtRecord is what the durable record holds for one case: every `ruled`
// row (the first is the canonical outcome — a ruling writes every `ruled` row
// before its `paid` row; the rest must agree with it), who has a `ruled` row,
// and every court `paid` row (there must be at most one).
type CourtRecord struct {
	Ruling   map[string]any
	Rulings  []map[string]any
	RuledAt  time.Time
	RuledFor map[ActorID]bool
	Payments []CourtPaymentRow
}

// CourtPaymentRow is a court `paid` row as recorded.
type CourtPaymentRow struct {
	PayerID ActorID
	PayeeID ActorID
	Amount  int
}

// CourtRulingFromRecord rebuilds the recorded ruling for recovery, validating
// it: a recognised result and words, the parties a result needs, whole-number
// amounts with 0 <= paid <= ordered <= MaxCourtPayOrder, every `ruled` row
// agreeing with the first, and at most one payment row, present only when the
// ruling paid something. Recovery refuses on any of these rather than finish a
// ruling the record does not agree on; the case then waits for the operator.
func CourtRulingFromRecord(rec CourtRecord) (CourtRuling, error) {
	r, err := courtRulingFromPayload(rec.Ruling)
	if err != nil {
		return CourtRuling{}, err
	}
	for _, other := range rec.Rulings {
		o, err := courtRulingFromPayload(other)
		if err != nil {
			return CourtRuling{}, err
		}
		if o.Result != r.Result || o.Words != r.Words || o.FoundFor != r.FoundFor || o.Payer != r.Payer ||
			o.Payee != r.Payee || o.Amount != r.Amount || o.RecoveredPaid != r.RecoveredPaid ||
			!slices.Equal(o.RecoveredEndedOrders, r.RecoveredEndedOrders) ||
			!slices.Equal(o.RecoveredSettledWages, r.RecoveredSettledWages) {
			return CourtRuling{}, errors.New("court: the recorded rulings for one case disagree")
		}
	}
	if len(rec.Payments) > 1 {
		return CourtRuling{}, fmt.Errorf("court: the record holds %d payments for one ruling", len(rec.Payments))
	}
	r.DecidedAt = rec.RuledAt
	r.RecordedRulingFor = rec.RuledFor
	r.PaymentRecorded = len(rec.Payments) == 1
	if r.PaymentRecorded {
		r.RecordedPayment = rec.Payments[0]
		if r.Result != CourtResultPay || r.RecoveredPaid != r.RecordedPayment.Amount {
			return CourtRuling{}, fmt.Errorf("court: the recorded payment (%d coins) does not match the ruling (%s, %d paid)", r.RecordedPayment.Amount, r.Result, r.RecoveredPaid)
		}
	}
	return r, nil
}

// courtRulingFromPayload validates one recorded `ruled` payload and returns it
// as a typed ruling (Recovered set; the record-level fields left for the caller).
func courtRulingFromPayload(p map[string]any) (CourtRuling, error) {
	str := func(k string) string {
		s, _ := p[k].(string)
		return strings.TrimSpace(s)
	}
	r := CourtRuling{
		Result:    CourtResult(str("result")),
		FoundFor:  str("found_for"),
		Payer:     str("payer"),
		Payee:     str("payee"),
		Words:     str("words"),
		Recovered: true,
	}
	r.InPerson, _ = p["in_person"].(bool)
	if !r.Result.Valid() {
		return CourtRuling{}, fmt.Errorf("court: recorded result %q is not one of the four", r.Result)
	}
	if r.Words == "" {
		return CourtRuling{}, errors.New("court: recorded ruling has no words")
	}
	switch r.Result {
	case CourtResultFoundFor:
		if r.FoundFor == "" {
			return CourtRuling{}, errors.New("court: recorded found_for ruling names no party")
		}
	case CourtResultPay:
		if r.Payer == "" || r.Payee == "" {
			return CourtRuling{}, errors.New("court: recorded pay ruling lacks a payer or payee")
		}
		ordered, err := CourtRecordedAmount(p["amount_ordered"])
		if err != nil {
			return CourtRuling{}, fmt.Errorf("court: recorded amount_ordered: %w", err)
		}
		paid, err := CourtRecordedAmount(p["amount_paid"])
		if err != nil {
			return CourtRuling{}, fmt.Errorf("court: recorded amount_paid: %w", err)
		}
		if ordered < 1 || paid > ordered {
			return CourtRuling{}, fmt.Errorf("court: recorded pay order is inconsistent (ordered %d, paid %d)", ordered, paid)
		}
		r.Amount, r.RecoveredPaid = ordered, paid
		ended, err := courtRecordedEndedOrders(p)
		if err != nil {
			return CourtRuling{}, fmt.Errorf("court: recorded ended_orders: %w", err)
		}
		r.RecoveredEndedOrders = ended
		if r.RecoveredSettledWages, err = courtRecordedSettledWages(p); err != nil {
			return CourtRuling{}, fmt.Errorf("court: recorded settled_wages: %w", err)
		}
	}
	if _, ok := p["ended_orders"]; ok && r.Result != CourtResultPay {
		return CourtRuling{}, fmt.Errorf("court: a recorded %s ruling ends orders", r.Result)
	}
	if _, ok := p["settled_wages"]; ok && r.Result != CourtResultPay {
		return CourtRuling{}, fmt.Errorf("court: a recorded %s ruling settles wages", r.Result)
	}
	return r, nil
}

// courtRecordedEndedOrders parses a `ruled` row's ended_orders strictly. An
// absent key means none: a ruling that ended none writes no key, and neither
// did any ruling recorded before LLM-1266. Present, it must be a non-empty
// array of at most MaxCourtEndedOrders objects {order_id, goods, paid}: a whole
// order id in 1..maxCourtRecordedOrderID, named once; goods a non-empty string;
// paid a whole number >= 0. Anything else — null included — is an error, never
// a silent "none".
func courtRecordedEndedOrders(p map[string]any) ([]CourtEndedOrder, error) {
	v, present := p["ended_orders"]
	if !present {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("not a non-empty array: %v", v)
	}
	if len(list) > MaxCourtEndedOrders {
		return nil, fmt.Errorf("%d orders, more than a ruling may end (%d)", len(list), MaxCourtEndedOrders)
	}
	whole := func(x any, min, max float64) (float64, bool) {
		f, ok := x.(float64)
		return f, ok && !math.IsNaN(f) && !math.IsInf(f, 0) && f == math.Trunc(f) && f >= min && f <= max
	}
	out := make([]CourtEndedOrder, 0, len(list))
	seen := map[OrderID]bool{}
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("not an object: %v", e)
		}
		id, ok := whole(m["order_id"], 1, maxCourtRecordedOrderID)
		if !ok {
			return nil, fmt.Errorf("bad order_id: %v", m["order_id"])
		}
		paid, ok := whole(m["paid"], 0, math.MaxInt32)
		if !ok {
			return nil, fmt.Errorf("bad paid: %v", m["paid"])
		}
		goods, ok := m["goods"].(string)
		if !ok || strings.TrimSpace(goods) == "" {
			return nil, fmt.Errorf("bad goods: %v", m["goods"])
		}
		eo := CourtEndedOrder{OrderID: OrderID(id), Goods: goods, Paid: int(paid)}
		if seen[eo.OrderID] {
			return nil, fmt.Errorf("order %d named twice", eo.OrderID)
		}
		seen[eo.OrderID] = true
		out = append(out, eo)
	}
	return out, nil
}

// courtEndedOrdersPayload is the `ruled` row's ended_orders value.
func courtEndedOrdersPayload(ended []CourtEndedOrder) []map[string]any {
	out := make([]map[string]any, 0, len(ended))
	for _, e := range ended {
		out = append(out, map[string]any{"order_id": uint64(e.OrderID), "goods": e.Goods, "paid": e.Paid})
	}
	return out
}

// CourtRecordedAmount parses a recorded coin amount strictly: a JSON number
// that is a finite whole number in 0..MaxCourtPayOrder. Anything else — a
// string, a fraction, a missing value — is an error, never a silent zero.
func CourtRecordedAmount(v any) (int, error) {
	f, ok := v.(float64)
	if !ok {
		return 0, fmt.Errorf("not a number: %v", v)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 || f > MaxCourtPayOrder {
		return 0, fmt.Errorf("not a whole number in 0..%d: %v", MaxCourtPayOrder, f)
	}
	return int(f), nil
}

// CourtRulingApplied is what ApplyCourtRuling returns.
type CourtRulingApplied struct {
	Case *CourtCase
	// Aloud: the words were said in the room (RuleInCourt).
	Aloud bool
}

// casePartyByName resolves a name against the case's parties (exact, then the
// unique name ending with the given words).
func casePartyByName(c *CourtCase, name string) (CourtParty, error) {
	needle := strings.ToLower(strings.TrimSpace(name))
	if needle == "" {
		return CourtParty{}, ModelFacingError{Msg: "name the party."}
	}
	var exact, suffix []CourtParty
	for _, p := range c.Parties {
		full := strings.ToLower(p.Name)
		switch {
		case full == needle:
			exact = append(exact, p)
		case strings.HasSuffix(full, " "+needle):
			suffix = append(suffix, p)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = suffix
	}
	if len(pick) == 1 {
		return pick[0], nil
	}
	return CourtParty{}, ModelFacingError{Msg: fmt.Sprintf("%q is not a party to this matter; the parties are %s.", strings.TrimSpace(name), joinCourtNames(courtPartyNames(c.Parties)))}
}

// ApplyCourtRuling records the ruling and carries it out: a pay order moves
// min(ordered, payer's coins) and no debt is carried, except on an unpaid wage (court_wages.go); each party and the filer
// get the ruling as a beat (their next prompt), a ring entry (the talk panel and
// a shared NPC's consolidation) and a durable `ruled` row (the night's dream).
// A ruling the engine cannot apply comes back as a ModelFacingError so the
// magistrate can correct it in the same session.
func ApplyCourtRuling(caseID CourtCaseID, r CourtRuling, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		c := w.CourtCases[caseID]
		if c == nil {
			return nil, fmt.Errorf("court: unknown case %q", caseID)
		}
		if c.Status != CourtCaseStatusPending {
			return nil, fmt.Errorf("court: case %s is already ruled", caseID)
		}
		if !r.Result.Valid() {
			return nil, ModelFacingError{Msg: "the result must be one of no_case, found_for, pay or no_such_charge."}
		}
		// One line: the words reach prompts as a beat and as a standing line, and a
		// newline in them could open a section of its own.
		words := strings.Join(strings.Fields(r.Words), " ")
		if QuoteWords(words) == "" { // as the prompts show them: control characters are no words
			return nil, ModelFacingError{Msg: "give the ruling's words — what the parties will hear."}
		}
		if utf8.RuneCountInString(words) > MaxCourtWordsRunes {
			return nil, ModelFacingError{Msg: fmt.Sprintf("the ruling is too long; keep it under %d characters.", MaxCourtWordsRunes)}
		}
		var foundFor, payer, payee CourtParty
		switch r.Result {
		case CourtResultFoundFor:
			p, err := casePartyByName(c, r.FoundFor)
			if err != nil {
				return nil, err
			}
			foundFor = p
		case CourtResultPay:
			var err error
			if payer, err = casePartyByName(c, r.Payer); err != nil {
				return nil, err
			}
			if payee, err = casePartyByName(c, r.Payee); err != nil {
				return nil, err
			}
			if payer.ActorID == payee.ActorID {
				return nil, ModelFacingError{Msg: "the payer and the payee must be different parties."}
			}
			if r.Amount <= 0 || r.Amount > MaxCourtPayOrder {
				return nil, ModelFacingError{Msg: fmt.Sprintf("a pay order must be between 1 and %d coins.", MaxCourtPayOrder)}
			}
		}
		if len(r.EndsOrders) > 0 && r.Result != CourtResultPay {
			return nil, ModelFacingError{Msg: "only a pay order ends orders; leave ends_orders out of this ruling."}
		}
		if len(r.SettlesWages) > 0 && r.Result != CourtResultPay {
			return nil, ModelFacingError{Msg: "only a pay order settles a wage; leave settles_wages out of this ruling."}
		}

		// LLM-1266: the orders the ruling ends, settled before anything is
		// written so the `ruled` rows can record them. A fresh ruling checks each
		// order the magistrate named; a recovered one replays what was recorded.
		var ended []CourtEndedOrder
		if r.Recovered {
			// Each recorded order must still be one this ruling can end. Between
			// the crash and this replay it can have settled another way —
			// LoadWorld lapses a past-due order and refunds the buyer before the
			// court runner recovers anything — and paying the ruling then would
			// pay the buyer twice, the very thing the closure prevents. Refuse
			// before anything moves, and leave the case for the operator, like
			// every other recovery the record and the world disagree on.
			for _, e := range r.RecoveredEndedOrders {
				if r.Result != CourtResultPay || !courtCanEndOrder(w, w.Orders[e.OrderID], payer.ActorID, payee.ActorID) {
					return nil, fmt.Errorf("court: recovering %s: the recorded ruling ended order %d, which is no longer open from %s to %s; left for the operator",
						caseID, e.OrderID, payer.Name, payee.Name)
				}
			}
			ended = append(ended, r.RecoveredEndedOrders...)
		} else if r.Result == CourtResultPay {
			var err error
			if ended, err = courtOrdersToEnd(w, r.EndsOrders, payer, payee); err != nil {
				return nil, err
			}
		}

		var wages []CourtSettledWage
		if r.Result == CourtResultPay {
			var err error
			if wages, err = courtWagesToSettle(w, r, payer, payee); err != nil {
				return nil, err
			}
		}

		// The sum a pay order moves is settled before anything is written, so
		// every `ruled` row can name it and be written BEFORE the payment: the
		// record then never holds a payment without the ruling behind it, and the
		// first `ruled` row is the canonical outcome recovery reads.
		paid := 0
		if r.Result == CourtResultPay {
			payerActor := w.Actors[payer.ActorID]
			if r.Recovered {
				paid = r.RecoveredPaid
				if paid > 0 && (payerActor == nil || w.Actors[payee.ActorID] == nil || payerActor.Coins < paid) {
					return nil, fmt.Errorf("court: recovering %s: the payer can no longer cover the recorded %d coins", caseID, paid)
				}
				if r.PaymentRecorded && (r.RecordedPayment.PayerID != payer.ActorID || r.RecordedPayment.PayeeID != payee.ActorID) {
					return nil, fmt.Errorf("court: recovering %s: the recorded payment is between other villagers than the ruling names", caseID)
				}
			} else if payerActor != nil && w.Actors[payee.ActorID] != nil {
				paid = min(r.Amount, max(payerActor.Coins, 0))
			}
		}

		// LLM-1312: an order the ruling ends gives nothing back on its own any
		// more, so the court's payment is the buyer's only refund on it. A fresh
		// ruling may end orders only when the coins that really move cover what
		// the buyer paid on them. Without this a 5-coin ruling could close an
		// order with 40 coins paid on it, and a ruling against an empty purse
		// moved nothing and still closed the orders. Left out of ends_orders, an
		// order runs its course and gives its coins back when it runs out, as far
		// as the seller's purse holds them. A recovered ruling is not checked: it
		// replays what was already decided and recorded.
		if !r.Recovered && len(ended) > 0 {
			owed := 0
			for _, e := range ended {
				owed += e.Paid
			}
			if paid < owed {
				// Both refusals name the way out in full: an order left open gives
				// its own coins back when it runs out, so the sum must then leave
				// those coins out, or the buyer is paid back twice.
				if r.Amount < owed {
					return nil, ModelFacingError{Msg: fmt.Sprintf(
						"the orders you end had %s paid on them, and ending them gives nothing back on them; order at least %s, or leave them out of ends_orders and leave what was paid on them out of the sum you order.",
						coinCount(owed), coinCount(owed))}
				}
				// The amount is enough, but less of it can move now: the payer's
				// purse is short, or a party is gone from the village.
				return nil, ModelFacingError{Msg: fmt.Sprintf(
					"only %s of the %s you order can be paid now, less than the %s paid on the orders you end; leave them out of ends_orders and leave what was paid on them out of the sum you order.",
					coinCount(paid), coinCount(r.Amount), coinCount(owed))}
			}
		}

		c.Status = CourtCaseStatusRuled
		c.RuledAt = now
		if r.Recovered && !r.DecidedAt.IsZero() {
			c.RuledAt = r.DecidedAt
		}
		c.Result = r.Result
		c.InPerson = r.InPerson
		c.Words = words
		c.FoundForID = foundFor.ActorID
		if r.Result == CourtResultPay {
			c.PayerID = payer.ActorID
			c.PayeeID = payee.ActorID
			c.AmountOrdered = r.Amount
			c.AmountPaid = paid
			c.EndedOrders = ended
			c.SettledWages = wages
		}

		panelLine := courtRulingPanelLine(c, courtLive(w))
		for _, id := range courtRecipients(c) {
			if courtDeliverRuling(w, c, id, now, !r.RecordedRulingFor[id], r.HeardBy[id], panelLine) {
				panelLine = "" // the village needs it once
			}
		}
		if r.Result == CourtResultPay && paid > 0 {
			courtCarryOutPayOrder(w, c, now, !r.PaymentRecorded)
		}
		if r.Result == CourtResultPay {
			courtEndOrders(w, c, now)
			courtSettleWages(w, c)
		}
		syncPublicWorksNews(w, now) // the ruling replaces the hearing notice (LLM-706)
		verb := "ruled"
		if r.Recovered {
			verb = "recovered the ruling on"
		}
		log.Printf("sim/court: %s %s (%s) result=%s paid=%d/%d: %q",
			verb, c.ID, joinCourtNames(courtPartyNames(c.Parties)), c.Result, c.AmountPaid, c.AmountOrdered, words)
		return CourtRulingApplied{Case: c.Clone()}, nil
	}}
}

// courtCarryOutPayOrder moves c.AmountPaid (settled by ApplyCourtRuling) and
// records it like any other payment: the payer's ring entry, and — unless the
// record already holds it (recovery) — the coin record and the durable `paid`
// row. court_case_id marks the row as the court's; the coin record has no court
// kind, so it reads Unstated, the safe zero.
func courtCarryOutPayOrder(w *World, c *CourtCase, now time.Time, durable bool) {
	payer := w.Actors[c.PayerID]
	payee := w.Actors[c.PayeeID]
	amount := c.AmountPaid
	if payer == nil || payee == nil || amount <= 0 {
		return
	}
	payer.Coins -= amount
	payee.Coins += amount
	order := courtOrderedBy(c, courtLive(w))
	if _, err := AppendActionLogEntry(ActionLogEntry{
		ActorID:          payer.ID,
		OccurredAt:       now,
		ActionType:       ActionTypePaid,
		Text:             order,
		HuddleID:         payer.CurrentHuddleID,
		CounterpartyName: payee.DisplayName,
		Amount:           amount,
		ByCourtOrder:     true,
		PanelLine:        fmt.Sprintf("%s pays %s %s, %s.", payer.DisplayName, payee.DisplayName, coinCount(amount), order),
	}).Fn(w); err != nil {
		log.Printf("sim/court: append paid for %s: %v", payer.DisplayName, err)
	}
	if !durable {
		return
	}
	w.RecordCoinPaid(payer.ID, payee.ID, amount, now, CoinPaymentUnstated)
	w.AppendActionLogDurable(DurableActionLogRow{
		ActorID:    payer.ID,
		OccurredAt: now,
		ActionType: ActionTypePaid,
		Payload: map[string]any{
			"recipient":          payee.DisplayName,
			"recipient_actor_id": string(payee.ID),
			"amount":             amount,
			"for":                "by order of the magistrates", // one text for every ruling; court_case_id tells which
			"court_case_id":      string(c.ID),
		},
		SpeakerName: payer.DisplayName,
		HuddleID:    payer.CurrentHuddleID,
		Source:      "engine",
	})
}

// MaxCourtEndedOrders caps how many orders one ruling may end.
const MaxCourtEndedOrders = 20

// maxCourtRecordedOrderID is the largest order id a ruling may name: the `ruled`
// row is read back through JSON into float64, which holds every whole number
// up to 2^53 exactly. The live check and the recovery parse use the same bound,
// so a ruling that is accepted can always be recovered.
const maxCourtRecordedOrderID = 1 << 53

// courtOrdersToEnd checks the orders the magistrate named for a pay ruling to
// end (LLM-1266) and describes them for the ruling's text. Each must be one
// courtCanEndOrder allows for this payer and payee; a refusal names the order
// so the magistrate can correct it in the same session. The court's sum is
// meant to settle what those orders owe: left open, an order lapses later and
// its refund pays the buyer a second time. An order the payment does not cover
// is left out, and it runs its course.
func courtOrdersToEnd(w *World, ids []OrderID, payer, payee CourtParty) ([]CourtEndedOrder, error) {
	if len(ids) > MaxCourtEndedOrders {
		return nil, ModelFacingError{Msg: fmt.Sprintf("a ruling can end at most %d orders.", MaxCourtEndedOrders)}
	}
	var out []CourtEndedOrder
	seen := map[OrderID]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		o := w.Orders[id]
		if uint64(id) > maxCourtRecordedOrderID || !courtCanEndOrder(w, o, payer.ActorID, payee.ActorID) {
			return nil, ModelFacingError{Msg: fmt.Sprintf(
				"order %d is not an open order that %s still owes %s and a ruling can end; read_record for the two of them lists the ones that are.",
				id, payer.Name, payee.Name)}
		}
		out = append(out, CourtEndedOrder{
			OrderID: o.ID,
			Goods:   inputCountPhrase(w, o.Item, o.Qty*max(len(o.ConsumerIDs), 1)),
			Paid:    orderAmountPaidAtAccept(o),
		})
	}
	return out, nil
}

// courtCanEndOrder reports whether a pay ruling from payer to payee may end
// this order. Shared with the court's read of the open orders, so the orders
// the magistrate is told a ruling can end are exactly the ones it accepts.
//
// Only a Ready order from the payer as seller to the payee as buyer: an order
// the other way (the buyer owes a balance) is no debt of the payer's. Not a room
// booking: ending one would take back a room, which no money ruling means. Not
// an order a wright is working on right now: the job would land on nothing.
func courtCanEndOrder(w *World, o *Order, payer, payee ActorID) bool {
	return o != nil && o.State == OrderStateReady &&
		o.SellerID == payer && o.BuyerID == payee &&
		!itemHasCapability(w, o.Item, "lodging") &&
		!wrightJobInFlightOn(w, o.ID)
}

// courtEndOrders closes the orders the ruling ended, with no refund and no
// forfeit: the court's payment settles them. A recovered ruling replays the
// recorded list, since a crash before the checkpoint reloads them Ready.
// ApplyCourtRuling has already checked every one is still open between the two
// (live: courtOrdersToEnd; recovery: the refusal above), all inside one world
// command, so the guard here is defensive only.
func courtEndOrders(w *World, c *CourtCase, now time.Time) {
	for _, e := range c.EndedOrders {
		o := w.Orders[e.OrderID]
		if o == nil || o.State != OrderStateReady || o.SellerID != c.PayerID || o.BuyerID != c.PayeeID {
			log.Printf("sim/court: %s: order %d is no longer open between %q and %q (checked before the ruling moved anything); left as it is", c.ID, e.OrderID, c.PayerID, c.PayeeID)
			continue
		}
		finalizeOrderTerminal(w, o, OrderStateClosedByCourt, now)
		log.Printf("sim/court: %s ended order %d (%s, %d coins paid) from %q to %q", c.ID, o.ID, e.Goods, e.Paid, o.SellerID, o.BuyerID)
	}
}

// courtRecipients is everyone the ruling reaches: the parties, then the filer
// when he is not one of them.
func courtRecipients(c *CourtCase) []ActorID {
	out := make([]ActorID, 0, len(c.Parties)+1)
	seen := map[ActorID]bool{}
	for _, p := range c.Parties {
		if !seen[p.ActorID] {
			seen[p.ActorID] = true
			out = append(out, p.ActorID)
		}
	}
	if c.FiledByID != "" && !seen[c.FiledByID] {
		out = append(out, c.FiledByID)
	}
	return out
}

// courtDeliverRuling gives one recipient the beat and the ring entry, and —
// unless the ruling is being recovered, whose rows the record already holds —
// the durable `ruled` row. Who heard it in the room gets no beat: the speech is in the
// conversation, and a turn for each of them at once would have them all answer it.
// panelLine goes on the ring entry (ActionLogEntry.PanelLine). Reports whether there is
// such an entry: a recipient who is gone from the world gets none.
func courtDeliverRuling(w *World, c *CourtCase, id ActorID, now time.Time, durable, heard bool, panelLine string) bool {
	a := w.Actors[id]
	if a == nil {
		return false
	}
	narration := CourtRulingNarration(c, id, courtLive(w))
	if heard {
		narration = courtRulingText(c, id, "At the Meeting House you heard the Magistrate rule on the matter ", true)
		if c.Result == CourtResultPay && (id == c.PayerID || id == c.PayeeID) {
			// He may have ordered more than there was, and a player sees their purse change.
			tellPlayerOfCourt(w, id, courtPayClause(c, id, "By his order"), now)
		}
	} else {
		wakeWithRuling(w, c, id, now)
	}
	_, err := AppendActionLogEntry(ActionLogEntry{
		ActorID:          a.ID,
		OccurredAt:       now,
		ActionType:       ActionTypeRuled,
		Text:             narration,
		HuddleID:         a.CurrentHuddleID,
		CounterpartyName: c.FiledByName,
		PanelLine:        panelLine,
	}).Fn(w)
	if err != nil {
		log.Printf("sim/court: append ruled for %s: %v", a.DisplayName, err)
	}
	inLog := err == nil
	if !durable {
		return inLog
	}
	payload := map[string]any{
		"case_id":    string(c.ID),
		"result":     string(c.Result),
		"complaint":  c.Complaint,
		"brought_by": c.FiledByName,
		"parties":    courtPartyNames(c.Parties),
		"words":      c.Words,
		"text":       narration,
	}
	if c.Result == CourtResultPay {
		payload["amount_ordered"] = c.AmountOrdered
		payload["amount_paid"] = c.AmountPaid
		payload["payer"] = c.PartyName(c.PayerID)
		payload["payee"] = c.PartyName(c.PayeeID)
		// LLM-1266: written only when orders were ended, so a record without
		// the key (and every record from before) recovers ending none.
		if len(c.EndedOrders) > 0 {
			payload["ended_orders"] = courtEndedOrdersPayload(c.EndedOrders)
		}
		if len(c.SettledWages) > 0 {
			payload["settled_wages"] = courtSettledWagesPayload(c.SettledWages) // LLM-1536
		}
	}
	if c.Result == CourtResultFoundFor {
		payload["found_for"] = c.PartyName(c.FoundForID)
	}
	if c.InPerson {
		payload["in_person"] = true // LLM-1327: for the recovery, so that the texts stay right
	}
	w.AppendActionLogDurable(DurableActionLogRow{
		ActorID:     a.ID,
		OccurredAt:  now,
		ActionType:  ActionTypeRuled,
		Payload:     payload,
		SpeakerName: a.DisplayName,
		HuddleID:    a.CurrentHuddleID,
		Source:      "engine",
	})
	return inLog
}

// courtRulingPanelLine is the one line the admin's Village tab shows for a ruling, as
// the notice board puts it. The `ruled` entries themselves speak to one person each
// ("you heard the Magistrate rule"). A ruling that was not said in the room also gives
// his words: the action log has them nowhere else that the tab shows.
func courtRulingPanelLine(c *CourtCase, live bool) string {
	line := strings.Join(courtRulingNoticeLines(c, live), " ")
	if c.InPerson {
		return line
	}
	return line + " The ruling: " + QuoteWords(c.Words)
}

// courtOrderedBy says on whose order a payment was made, for the talk panel and for the
// payer's own prompt. It is the reason for the payment, not a thing that was bought, so
// it follows a comma and not "for". Who gave the order is named as in the ruling's other
// texts (CourtRulingNarration).
func courtOrderedBy(c *CourtCase, live bool) string {
	if live || c.InPerson {
		return "by order of the Magistrate"
	}
	return "by order of the magistrates in Salem Town"
}

// wakeWithRuling gives one recipient a turn with the news of a ruling.
func wakeWithRuling(w *World, c *CourtCase, id ActorID, now time.Time) {
	a := w.Actors[id]
	if a == nil || c == nil {
		return
	}
	if a.Kind == KindPC { // a player has no turns
		text := CourtRulingNarration(c, id, courtLive(w))
		tellPlayerOfCourt(w, id, text, now)
		// The line above is lost when they are not in the game (LLM-1642).
		title := "The magistrates have ruled in your case"
		if courtLive(w) || c.InPerson {
			title = "The Magistrate has ruled in your case"
		}
		w.SendLetter(id, Letter{Kind: LetterRuling, Title: title, Body: text}, now)
		return
	}
	tryStampWarrant(w, a, WarrantMeta{
		TriggerActorID: c.FiledByID,
		Reason:         CourtRuledWarrantReason{CaseID: c.ID, FiledBy: c.FiledByID, NarrationText: CourtRulingNarration(c, id, courtLive(w))},
		OccurredAt:     now,
	}, now)
}

// CourtRuledWarrantReason is a party's (or the filer's) beat for a ruling. The
// court sits off the map with no turn of the recipient's in flight, so this is
// how the ruling reaches the next prompt. Narration pre-rendered per recipient.
type CourtRuledWarrantReason struct {
	CaseID        CourtCaseID
	FiledBy       ActorID
	NarrationText string
}

func (CourtRuledWarrantReason) isWarrantReason()           {}
func (CourtRuledWarrantReason) Kind() WarrantKind          { return WarrantKindCourtRuled }
func (CourtRuledWarrantReason) DedupDiscriminator() uint64 { return 0 }

// CourtRulingNarration is one recipient's line: which matter, the magistrate's
// words as given, what the engine did about a pay order, and that the matter is
// closed. The last sentence is the point — it is what the dream records in place
// of an open matter. No pronouns: the village does not model gender.
//
// live: the Magistrate comes to the village (courtLive). The text then names him and
// no place, because it is also used for a ruling he gave without an audience.
func CourtRulingNarration(c *CourtCase, recipient ActorID, live bool) string {
	if live || c.InPerson {
		return courtRulingText(c, recipient, "Word has come from the Magistrate on the matter ", true)
	}
	return courtRulingText(c, recipient, "Word has come from the magistrates in Salem Town on the matter ", false)
}

// CourtRulingStandingLine is the same ruling as a standing fact, for the days
// after it ("On 3 October the magistrates in Salem Town ruled on the matter
// …"). The beat reaches only the next turn and a sleeping villager's beats are
// dropped once stale, so the closed matter also stands in the prompt of every
// party and the filer for CourtRulingNoticeDays (LLM-695).
func CourtRulingStandingLine(c *CourtCase, recipient ActorID, day string, live bool) string {
	if live || c.InPerson {
		return courtRulingText(c, recipient, "On "+day+" the Magistrate ruled on the matter ", true)
	}
	return courtRulingText(c, recipient, "On "+day+" the magistrates in Salem Town ruled on the matter ", false)
}

// courtRulingText: one, the court is one man, the Magistrate; if not, the magistrates.
func courtRulingText(c *CourtCase, recipient ActorID, lead string, one bool) string {
	them, order := "them", "By their order"
	if one {
		them, order = "him", "By his order"
	}
	var b strings.Builder
	b.WriteString(lead)
	if recipient != "" && recipient == c.FiledByID {
		b.WriteString("you brought before " + them)
	} else {
		b.WriteString(c.FiledByName + " brought before " + them)
	}
	b.WriteString(" (" + QuoteWords(elideCourtText(c.Complaint, 200)) + "): " + QuoteWords(c.Words))
	if c.Result == CourtResultPay {
		b.WriteString(" " + courtPayClause(c, recipient, order))
		if len(c.EndedOrders) > 0 {
			b.WriteString(" " + courtOrdersEndedClause(c, recipient))
		}
	}
	b.WriteString(" The matter is closed.")
	return b.String()
}

func courtPayClause(c *CourtCase, recipient ActorID, order string) string {
	payer := c.PartyName(c.PayerID)
	payee := c.PartyName(c.PayeeID)
	payerSubj, payeeObj, was := payer, payee, "was"
	switch recipient {
	case c.PayerID:
		payerSubj, was = "you", "were"
	case c.PayeeID:
		payeeObj = "you"
	}
	ordered := coinCount(c.AmountOrdered)
	switch {
	case c.AmountPaid >= c.AmountOrdered:
		return fmt.Sprintf("%s %s handed %s %s.", order, payerSubj, payeeObj, ordered)
	case c.AmountPaid <= 0:
		have := payer + " had"
		if recipient == c.PayerID {
			have = "you had"
		}
		return fmt.Sprintf("%s %s %s to hand %s %s, but %s no coin to hand over, and %s.",
			order, payerSubj, was, payeeObj, ordered, have, courtAsksNoMore(c))
	default:
		have := payer + " had"
		if recipient == c.PayerID {
			have = "you had"
		}
		return fmt.Sprintf("%s %s %s to hand %s %s; %s only %s, and those were handed over. %s.",
			order, payerSubj, was, payeeObj, ordered, have, coinCount(c.AmountPaid), upperFirst(courtAsksNoMore(c)))
	}
}

// courtOrdersEndedClause names the orders the ruling ended (LLM-1266), so the
// seller does not keep the order in mind and the buyer does not wait for the
// goods. Only called when the ruling ended some.
func courtOrdersEndedClause(c *CourtCase, recipient ActorID) string {
	payer := c.PartyName(c.PayerID)
	payee := c.PartyName(c.PayeeID)
	what := make([]string, 0, len(c.EndedOrders))
	for _, e := range c.EndedOrders {
		what = append(what, fmt.Sprintf("the %s (%s paid)", e.Goods, coinCount(e.Paid)))
	}
	owed := fmt.Sprintf("%s still owed %s", payer, payee)
	switch recipient {
	case c.PayerID:
		owed = "you still owed " + payee
	case c.PayeeID:
		owed = payer + " still owed you"
	}
	orders, them := "order", "it"
	if len(c.EndedOrders) > 1 {
		orders, them = "orders", "them"
	}
	return fmt.Sprintf("The same ruling ended the %s %s for %s: nothing more is owed on %s, and no coin goes back on %s.",
		orders, owed, joinWithAnd(what), them, them)
}

func coinCount(n int) string {
	if n == 1 {
		return "1 coin"
	}
	return fmt.Sprintf("%d coins", n)
}

func elideCourtText(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max])) + "…"
}

// CourtDocketEntry is one pending case as perception sees it.
type CourtDocketEntry struct {
	Case    *CourtCase
	HeardAt time.Time
	// Hearing is when, in the village's calendar, the case is heard — computed
	// here because the snapshot carries no time.Location.
	Hearing CourtHearing
}

// CourtHearing places a pending case's sitting relative to now.
type CourtHearing string

const (
	CourtHearingToday    CourtHearing = "today"
	CourtHearingTomorrow CourtHearing = "tomorrow"
	// CourtHearingAwaiting — the sitting has passed and no ruling is recorded
	// yet (the session is running, or failed and will retry).
	CourtHearingAwaiting CourtHearing = "awaiting"
)

func courtHearingFor(heardAt, now time.Time, loc *time.Location) CourtHearing {
	if !heardAt.After(now) {
		return CourtHearingAwaiting
	}
	hy, hm, hd := heardAt.In(loc).Date()
	ny, nm, nd := now.In(loc).Date()
	if hy == ny && hm == nm && hd == nd {
		return CourtHearingToday
	}
	return CourtHearingTomorrow
}

// courtDocketForSnapshot clones the pending cases with their hearing time, and
// counts each filer's cases this game-day, for the constable's section.
// CourtRulingNoticeDays is how long a ruling stands in the prompt of the
// villagers it concerns.
const CourtRulingNoticeDays = 3

// CourtRecentRuling is a ruling inside the notice window, with the village date
// it was given ("3 October") — computed here because the snapshot carries no
// time.Location.
type CourtRecentRuling struct {
	Case *CourtCase
	Day  string
}

func courtDocketForSnapshot(w *World, now time.Time) ([]CourtDocketEntry, map[ActorID]int, []CourtRecentRuling) {
	if len(w.CourtCases) == 0 {
		return nil, nil, nil
	}
	start := gameDayStart(w, now)
	loc := worldLocation(w)
	var docket []CourtDocketEntry
	var today map[ActorID]int
	var recent []CourtRecentRuling
	for _, c := range w.CourtCases {
		if c == nil {
			continue
		}
		if courtRulingStands(c, now) {
			recent = append(recent, CourtRecentRuling{Case: c.Clone(), Day: c.RuledAt.In(loc).Format("2 January")})
		}
		if c.countsToday(start) {
			if today == nil {
				today = make(map[ActorID]int)
			}
			today[c.FiledByID]++
		}
		if c.Status == CourtCaseStatusPending && !courtHearsNow(w, c) {
			heard := courtHeardAt(w, c.FiledAt)
			docket = append(docket, CourtDocketEntry{
				Case:    c.Clone(),
				HeardAt: heard,
				Hearing: courtHearingFor(heard, now, loc),
			})
		}
	}
	sort.Slice(docket, func(i, j int) bool { return docket[i].Case.FiledAt.Before(docket[j].Case.FiledAt) })
	sort.Slice(recent, func(i, j int) bool {
		if recent[i].Case.RuledAt.Equal(recent[j].Case.RuledAt) {
			return recent[i].Case.ID < recent[j].Case.ID
		}
		return recent[i].Case.RuledAt.Before(recent[j].Case.RuledAt)
	})
	return docket, today, recent
}

// rehydrateCourtCasesOnLoad loads the docket and the rulings at boot. A missing
// repo (a test Repository without the tier) leaves an empty docket.
func (w *World) rehydrateCourtCasesOnLoad(ctx context.Context) error {
	if w.repo.CourtCases == nil {
		if w.CourtCases == nil {
			w.CourtCases = make(map[CourtCaseID]*CourtCase)
		}
		return nil
	}
	cases, err := w.repo.CourtCases.LoadAll(ctx)
	if err != nil {
		return err
	}
	if cases == nil {
		cases = make(map[CourtCaseID]*CourtCase)
	}
	w.CourtCases = cases
	pending := 0
	for _, c := range cases {
		if c != nil && c.Status == CourtCaseStatusPending {
			pending++
		}
	}
	if len(cases) > 0 {
		log.Printf("sim: rehydrated %d court case(s), %d pending", len(cases), pending)
	}
	return nil
}

// CourtSittingPhrase says an HH:MM sitting time the way the village would
// ("noon", "3 o'clock in the afternoon").
func CourtSittingPhrase(spec string) string {
	h, m := courtSittingHM(spec)
	if h == 12 && m == 0 {
		return "noon"
	}
	hour12 := h % 12
	if hour12 == 0 {
		hour12 = 12
	}
	part := "in the morning"
	switch {
	case h >= 18:
		part = "in the evening"
	case h >= 12:
		part = "in the afternoon"
	}
	if m == 0 {
		return fmt.Sprintf("%d o'clock %s", hour12, part)
	}
	return fmt.Sprintf("%d:%02d %s", hour12, m, part)
}

// courtFiledMessage is the filer's tool result: where the matter went and when
// it is heard.
func courtFiledMessage(hearing CourtHearing, sitting string, live bool) string {
	when := "tomorrow at " + sitting
	if hearing == CourtHearingToday {
		when = "today at " + sitting
	}
	if live {
		return "The matter is put before the Magistrate. He hears it " + when + " at the Meeting House, and gives his ruling there."
	}
	return "The matter is sent to the magistrates in Salem Town; it is heard " + when + ", and their word will come to everyone it concerns."
}
