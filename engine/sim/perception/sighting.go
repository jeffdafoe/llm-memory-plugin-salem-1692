package perception

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sighting.go — "## When you last saw them" (LLM-1110).
//
// When someone in the subject's current conversation names a person who is not
// here, the subject gets one true fact line about that person, read from the
// engine's last-sighting record (sim.SightingLedger):
//
//	You last saw Elizabeth Ellis at the Inn yesterday evening.
//	You have not seen Elizabeth Ellis this past week.
//
// The trigger case: the Constable asked Moses James when he last saw Elizabeth
// Ellis. Moses's page held nothing about her, and the model invented a day, a
// shut house and a cold chimney as "what my own eyes took". This is a fact,
// not a nudge: no instruction rides with it (LLM-475/627); the scene is the
// argument.
//
// TRIGGER (Jeff, 2026-12-02): a name in the current conversation only — the
// "## Recent conversation here" lines and the speech excerpts under "## Since
// your last turn". Names in the subject's own recall are not read.
//
// NAME MATCHING. A full display name always matches, in any case. A single
// first name or surname matches only when exactly one actor in the village
// carries that word as a first or last name, when it is capitalized as a proper
// noun, and when it does not open a sentence ("Will you…", "Mercy, no!"). An
// ambiguous name renders nothing: a wrong person's sighting would be a false
// fact, which is worse than none. At most maxSightingLines people per turn, in
// the order they were first named.
//
// TRAVELERS (LLM-1114). A visitor persona is one fixed man with one fixed
// actor id (sim.VisitorPersona.ID), so a traveler who has left still has his
// sighting records under that id. His name is matched against the persona table
// as well as the live actors: a persona not in the village now is a candidate
// under his fixed id and his persona name, with the same rules as everyone else
// (a lone first name or surname only when no resident or other persona shares
// it). A live traveler is matched and named by his persona name ("Caleb
// Wendell"), not his display name with the calling ("Caleb Wendell the
// provisioner"), so the calling's words are never read as a name.
//
// A TRAVELER THE SUBJECT NEVER MET (LLM-1116). A villager learns a traveler's
// name by sharing a conversation with him; until then the scene shows him only
// as "a provisioner lately come from Boston". A last-saw line would tie the
// spoken name to that stranger, so the subject gets this instead, whether or not
// he saw the man:
//
//	You know no one by the name of Caleb Wendell.
//
// PRESENT PEOPLE get no line (they are in the scene), and neither does the
// subject. A "have not seen" line needs a coverage start (Snapshot.
// SightingsSince); before the first sweep the engine knows nothing either way,
// so it renders nothing.

// maxSightingLines caps the section: a conversation that names a crowd still
// costs at most this many lines.
const maxSightingLines = 3

// DayPart is the part of a village day a sighting fell in.
type DayPart int

const (
	DayPartNight     DayPart = iota // midnight to 5:00
	DayPartMorning                  // 5:00 to noon
	DayPartAfternoon                // noon to 17:00
	DayPartEvening                  // 17:00 to midnight
)

// SightingWhen is an instant relative to the render time, in the coarse terms
// the line speaks in. The engine computes it; render picks the words.
type SightingWhen struct {
	// WithinHour is true when the instant is less than an hour back; the other
	// fields are then not used.
	WithinHour bool
	// DaysAgo counts village calendar days back: 0 today, 1 yesterday.
	DaysAgo int
	// Part is the part of that day.
	Part DayPart
}

// SightingView is one fact line.
type SightingView struct {
	// Name is the person's exact display name; on a NoSuchName line, the name as
	// the conversation spoke it.
	Name string
	// NoSuchName is true for a traveler the subject never met: the line says only
	// that he knows no one by that name. The fields below are then not used.
	NoSuchName bool
	// Seen is true when the subject saw them inside the window.
	Seen bool
	// Place is the rendered place phrase of the sighting ("at the Inn", "near
	// the Well", "on the road"); "" when the place is unknown. Seen lines only.
	Place string
	// When is the sighting time (Seen), or on a !Seen line the start of the
	// claimed span ("since yesterday evening") when the record covers between an
	// hour and two days.
	When SightingWhen
	// NotSeenDays is, on a !Seen line, the whole days the record covers when
	// that is two to six: "these three days". Rounded down.
	NotSeenDays int
	// FullWindow is true on a !Seen line when the record covers the whole
	// window: "this past week".
	FullWindow bool
}

// buildSightings returns the fact lines for this turn. Pure over the snapshot
// and the payload fields it reads (Surroundings, RecentConversation, Warrants),
// so Build must call it after those are set.
func buildSightings(snap *sim.Snapshot, subjectID sim.ActorID, subject *sim.ActorSnapshot, p *Payload) []SightingView {
	if snap == nil || subject == nil || p == nil {
		return nil
	}
	if subject.Kind != sim.KindNPCStateful && subject.Kind != sim.KindNPCShared {
		return nil
	}
	texts := conversationTexts(p)
	if len(texts) == 0 {
		return nil
	}
	named := namedActors(snap, texts)
	if len(named) == 0 {
		return nil
	}
	present := presentActorIDs(p.Surroundings)
	var out []SightingView
	for _, n := range named {
		if n.id == subjectID || present[n.id] {
			continue
		}
		var v SightingView
		if n.traveler && neverMetTraveler(subject, n.name) {
			v = SightingView{Name: n.said, NoSuchName: true}
		} else {
			var ok bool
			v, ok = sightingViewFor(snap, subjectID, n.id, n.name)
			if !ok {
				continue
			}
		}
		out = append(out, v)
		if len(out) == maxSightingLines {
			break
		}
	}
	return out
}

// neverMetTraveler reports whether a resident subject has never shared a
// conversation with the traveler of this persona name. Acquaintances are keyed by
// display name, and a traveler's carries the calling of that visit ("Caleb
// Wendell the provisioner", next time "the cheese-buyer"), so any calling counts.
// A bare "Caleb Wendell" does not: that is a resident or player of the same name.
//
// Always false for a subject who is himself a traveler: he starts every visit
// with no acquaintances, so an empty list does not mean he never met the man.
func neverMetTraveler(subject *sim.ActorSnapshot, personaName string) bool {
	if subject.VisitorState != nil {
		return false
	}
	for known := range subject.Acquaintances {
		if strings.HasPrefix(known, personaName+" the ") {
			return false
		}
	}
	return true
}

// sightingViewFor builds the line for one absent person. ok=false when the
// engine has nothing true to say (no sighting and no coverage start yet).
func sightingViewFor(snap *sim.Snapshot, subjectID, seenID sim.ActorID, name string) (SightingView, bool) {
	if name == "" {
		return SightingView{}, false
	}
	if rec, ok := snap.LastSighting(subjectID, seenID); ok {
		if rec.At.After(snap.PublishedAt) {
			// Ahead of the render clock: clock skew across a restart, which the
			// loader tolerates for a few minutes. Say nothing either way — not
			// "a short while ago", and not "have not seen" — until the clock
			// passes it.
			return SightingView{}, false
		}
		return SightingView{
			Name:  name,
			Seen:  true,
			Place: sightingPlacePhrase(snap, rec),
			When:  sightingWhen(snap, rec.At),
		}, true
	}
	since := snap.SightingsSince
	if since.IsZero() {
		return SightingView{}, false
	}
	// The "have not seen" span may UNDER-claim but never over-claim: every
	// phrase below starts at or after the coverage start.
	covered := snap.PublishedAt.Sub(since)
	v := SightingView{Name: name}
	switch {
	case covered >= sim.SightingWindow:
		v.FullWindow = true
	case covered >= 48*time.Hour:
		// Whole days only, rounded down: 65 hours is "these two days".
		v.NotSeenDays = int(covered / (24 * time.Hour))
	default:
		// Under two days: "since <part of day>", rounded FORWARD to the first
		// part-of-day boundary at or after the coverage start, so the phrase never
		// reaches back before it ("since yesterday morning" would read as from
		// 5:00 when the record began at 11:50). No boundary passed yet → no line.
		b, ok := nextDayPartBoundary(snap, since)
		if !ok || b.After(snap.PublishedAt) {
			return SightingView{}, false
		}
		v.When = calendarWhen(snap, b)
		if v.When.DaysAgo >= 2 {
			// Under 48 hours yet two calendar days back (the record began late
			// on the day before yesterday): claim only from yesterday's start.
			v.When = SightingWhen{DaysAgo: 1, Part: DayPartNight}
		}
	}
	return v, true
}

// dayPartStartHours are the local clock hours where the parts of a day begin
// (dayPartAt), with 24 standing for the next midnight.
var dayPartStartHours = []int{0, 5, 12, 17, 24}

// nextDayPartBoundary returns the first part-of-day start at or after t on the
// village calendar. Same time-zone rule as calendarWhen: the village location
// when the snapshot has one, else LocalDateStartsAt stepped back by 24 hours.
func nextDayPartBoundary(snap *sim.Snapshot, t time.Time) (time.Time, bool) {
	if loc := snap.VillageLocation; loc != nil {
		y, m, d := t.In(loc).Date()
		for _, h := range dayPartStartHours {
			// time.Date normalizes hour 24 to the next day's midnight and
			// resolves each wall-clock hour through the zone's DST rules.
			if b := time.Date(y, m, d, h, 0, 0, 0, loc); !b.Before(t) {
				return b, true
			}
		}
		return time.Time{}, false
	}
	dayStart := fallbackDayStart(snap)
	for t.Before(dayStart) {
		dayStart = dayStart.Add(-24 * time.Hour)
	}
	for _, h := range dayPartStartHours {
		if b := dayStart.Add(time.Duration(h) * time.Hour); !b.Before(t) {
			return b, true
		}
	}
	return time.Time{}, false
}

// fallbackDayStart is today's village midnight for a snapshot without a time
// zone: LocalDateStartsAt, else UTC midnight of the render time.
func fallbackDayStart(snap *sim.Snapshot) time.Time {
	if !snap.LocalDateStartsAt.IsZero() {
		return snap.LocalDateStartsAt
	}
	now := snap.PublishedAt
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// sightingPlacePhrase renders a record's place, or "" when it cannot be named
// (an unknown kind, or a building or object that no longer resolves).
func sightingPlacePhrase(snap *sim.Snapshot, rec sim.SightingRecord) string {
	switch rec.PlaceKind {
	case sim.SightingPlaceInside:
		st := snap.Structures[sim.StructureID(rec.PlaceID)]
		if st == nil {
			return ""
		}
		if name := sanitizeInline(st.DisplayName); name != "" {
			return "at " + sim.WithDefiniteArticle(name)
		}
	case sim.SightingPlaceNear:
		if name := sanitizeInline(resolveDwellPinLabel(snap, sim.VillageObjectID(rec.PlaceID))); name != "" {
			return "near " + sim.WithDefiniteArticle(name)
		}
	case sim.SightingPlaceRoad:
		return "on the road"
	}
	return ""
}

// sightingWhen places `at` on the village calendar relative to the render time:
// calendar days and the local clock hour in the village's time zone, so a DST
// change never moves a sighting to the wrong day. A hand-built snapshot with no
// time zone falls back to the village midnight it carries (LocalDateStartsAt),
// stepped back 24 hours a day, then to UTC midnight.
//
// An instant less than an hour back reads as "a short while ago" (callers never
// pass one from the future: sightingViewFor drops those).
func sightingWhen(snap *sim.Snapshot, at time.Time) SightingWhen {
	if snap.PublishedAt.Sub(at) < time.Hour {
		return SightingWhen{WithinHour: true}
	}
	return calendarWhen(snap, at)
}

// calendarWhen is sightingWhen without the "short while" bucket: the calendar
// day and part of day of `at`.
func calendarWhen(snap *sim.Snapshot, at time.Time) SightingWhen {
	now := snap.PublishedAt
	if loc := snap.VillageLocation; loc != nil {
		nowLocal, atLocal := now.In(loc), at.In(loc)
		// Count calendar days by comparing dates alone: both dates are rebuilt
		// at UTC midnight, where every day is exactly 24 hours long.
		ny, nm, nd := nowLocal.Date()
		ay, am, ad := atLocal.Date()
		days := int(time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC).Sub(time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)) / (24 * time.Hour))
		clock := time.Duration(atLocal.Hour())*time.Hour + time.Duration(atLocal.Minute())*time.Minute
		return SightingWhen{DaysAgo: days, Part: dayPartAt(clock)}
	}
	dayStart := fallbackDayStart(snap)
	days := 0
	for at.Before(dayStart) {
		dayStart = dayStart.Add(-24 * time.Hour)
		days++
	}
	return SightingWhen{DaysAgo: days, Part: dayPartAt(at.Sub(dayStart))}
}

// dayPartAt buckets time since the day's midnight.
func dayPartAt(sinceMidnight time.Duration) DayPart {
	switch {
	case sinceMidnight < 5*time.Hour:
		return DayPartNight
	case sinceMidnight < 12*time.Hour:
		return DayPartMorning
	case sinceMidnight < 17*time.Hour:
		return DayPartAfternoon
	default:
		return DayPartEvening
	}
}

// renderSightings writes "## When you last saw them". Empty list skips it.
func renderSightings(b *strings.Builder, lines []SightingView) {
	if len(lines) == 0 {
		return
	}
	b.WriteString("## When you last saw them\n")
	for _, v := range lines {
		fmt.Fprintf(b, "- %s\n", sightingLine(v))
	}
	b.WriteString("\n")
}

// sightingLine renders one fact line.
func sightingLine(v SightingView) string {
	if v.NoSuchName {
		return fmt.Sprintf("You know no one by the name of %s.", v.Name)
	}
	if v.Seen {
		parts := []string{"You last saw", v.Name}
		if v.Place != "" {
			parts = append(parts, v.Place)
		}
		parts = append(parts, sightingWhenPhrase(v.When))
		return strings.Join(parts, " ") + "."
	}
	if v.FullWindow {
		return fmt.Sprintf("You have not seen %s this past week.", v.Name)
	}
	if v.NotSeenDays >= 2 {
		return fmt.Sprintf("You have not seen %s these %s days.", v.Name, countWord(v.NotSeenDays))
	}
	return fmt.Sprintf("You have not seen %s since %s.", v.Name, sightingWhenPhrase(v.When))
}

// sightingWhenPhrase is the time of a sighting: "yesterday evening".
func sightingWhenPhrase(w SightingWhen) string {
	if w.WithinHour {
		return "a short while ago"
	}
	switch w.DaysAgo {
	case 0:
		switch w.Part {
		case DayPartNight:
			return "last night"
		case DayPartMorning:
			return "this morning"
		case DayPartAfternoon:
			return "this afternoon"
		default:
			return "this evening"
		}
	case 1:
		switch w.Part {
		case DayPartNight:
			return "the night before last"
		case DayPartMorning:
			return "yesterday morning"
		case DayPartAfternoon:
			return "yesterday afternoon"
		default:
			return "yesterday evening"
		}
	default:
		return countWord(w.DaysAgo) + " days ago"
	}
}

// conversationTexts collects the spoken lines this turn's prompt shows the
// subject: the recent-conversation lines (its own included — a question the
// subject asked names someone just as well) and the speech excerpts carried by
// this turn's warrants.
func conversationTexts(p *Payload) []string {
	var out []string
	for _, u := range p.RecentConversation {
		if u.Text != "" {
			out = append(out, u.Text)
		}
	}
	return append(out, speechSinceLastTurn(p)...)
}

// speechSinceLastTurn collects the speech excerpts carried by this turn's warrants: what
// others have said to the subject since its last turn.
func speechSinceLastTurn(p *Payload) []string {
	var out []string
	for _, w := range p.Warrants {
		switch r := w.Reason.(type) {
		case sim.PCSpeechWarrantReason:
			if r.Excerpt != "" {
				out = append(out, r.Excerpt)
			}
		case sim.NPCSpeechWarrantReason:
			if r.Excerpt != "" {
				out = append(out, r.Excerpt)
			}
		}
	}
	return out
}

// presentActorIDs is everyone the scene already shows: huddle members (those
// stepped away included) and co-present actors awake, asleep or resting.
func presentActorIDs(s SurroundingsView) map[sim.ActorID]bool {
	out := make(map[sim.ActorID]bool)
	for _, group := range [][]HuddleMember{s.HuddleMembers, s.HuddleAway, s.CoPresent, s.CoPresentAsleep, s.CoPresentResting} {
		for _, m := range group {
			out[m.ID] = true
		}
	}
	return out
}

// nameToken is one word of a spoken line.
type nameToken struct {
	lower         string // lowercased, for matching
	capitalized   bool   // first letter upper case as written
	sentenceStart bool   // first word of the line, or after . ! ?
}

// tokenizeSpeech splits a line into words. A word is a run of letters, so an
// apostrophe ends it: "Ellis's" gives "Ellis" and "s".
func tokenizeSpeech(text string) []nameToken {
	var out []nameToken
	var cur []rune
	sentenceStart := true
	// initial is true right after a one-letter word: a full stop there marks an
	// initial ("D. H. the carter"), not the end of a sentence.
	initial := false
	flush := func() {
		if len(cur) == 0 {
			return
		}
		out = append(out, nameToken{
			lower:         strings.ToLower(string(cur)),
			capitalized:   unicode.IsUpper(cur[0]),
			sentenceStart: sentenceStart,
		})
		initial = len(cur) == 1
		cur = cur[:0]
		sentenceStart = false
	}
	for _, r := range text {
		if unicode.IsLetter(r) {
			cur = append(cur, r)
			continue
		}
		// A full stop directly after a one-letter word is an initial.
		justAfterLetter := len(cur) > 0
		flush()
		switch {
		case r == '.' && justAfterLetter && initial:
		case r == '.' || r == '!' || r == '?':
			sentenceStart = true
		}
		initial = false
	}
	flush()
	return out
}

// nameWords splits a display name into its lowercase words.
func nameWords(name string) []string {
	var out []string
	for _, t := range tokenizeSpeech(name) {
		out = append(out, t.lower)
	}
	return out
}

// nameTitles are forms of address. A title is never a name on its own: "Goodman"
// said of one man must not match the one villager whose display name happens to
// start with it. Leading titles are stripped from a display name before its
// first and last words are indexed, and the name without them also matches in
// full ("Gideon Marsh" for "Constable Gideon Marsh").
var nameTitles = map[string]bool{
	"goody": true, "goodman": true, "goodwife": true, "mistress": true, "master": true,
	"widow": true, "constable": true, "reverend": true, "deacon": true, "captain": true,
	"doctor": true, "dr": true, "mr": true, "mrs": true, "miss": true, "sir": true,
	"magistrate": true, "elder": true, "the": true, "brother": true,
}

// coreNameWords drops leading titles from the words of a display name, keeping
// at least the last word.
func coreNameWords(words []string) []string {
	i := 0
	for i < len(words)-1 && nameTitles[words[i]] {
		i++
	}
	return words[i:]
}

// namedPerson is one person the conversation names: the actor id the sighting
// record is keyed by, and the name the line speaks.
type namedPerson struct {
	id   sim.ActorID
	name string
	// said is the part of the name the conversation spoke: all of it, or the lone
	// first name or surname ("Wendell").
	said string
	// traveler is true for a visitor persona, in the village now or not.
	traveler bool
}

// spokenNameWord returns the word of name that a lone spoken word matched, as
// name spells it.
func spokenNameWord(name, word string) string {
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if strings.EqualFold(w, word) {
			return w
		}
	}
	return name
}

// namedActors returns the people the texts name, in order of first mention
// (text order, then position in the text). Candidates are every NPC and player
// with a display name — the subject and present people included, so that a
// single name shared with one of them counts as ambiguous; buildSightings drops
// them afterwards — plus every visitor persona not in the village now, under his
// fixed id (LLM-1114).
func namedActors(snap *sim.Snapshot, texts []string) []namedPerson {
	type candidate struct {
		id    sim.ActorID
		name  string   // the name a line speaks
		words []string // the whole name
		core  []string // without leading titles
		// guest: from another village (LLM-1544). core is then his name without the village,
		// and said on its own it is his only when nobody who lives here has it.
		guest bool
	}
	var cands []candidate
	travelers := make(map[sim.ActorID]bool)
	add := func(id sim.ActorID, name string) {
		words := nameWords(name)
		if len(words) == 0 {
			return
		}
		c := candidate{id: id, name: name, words: words, core: coreNameWords(words)}
		if a := snap.Actors[id]; a != nil && a.Guest != nil {
			c.core, c.guest = nameWords(sanitizeInline(a.BareName())), true
		}
		cands = append(cands, c)
	}
	// liveTravelerNames: persona names walking the village now, whatever id they
	// carry. A traveler who arrived before LLM-1114 keeps the random id he
	// arrived with until he leaves; the absent-persona pass below must not add
	// his name a second time under the fixed id, or every mention of him would
	// read as ambiguous.
	liveTravelerNames := make(map[string]bool)
	for id, a := range snap.Actors {
		if a == nil {
			continue
		}
		if a.Kind != sim.KindNPCStateful && a.Kind != sim.KindNPCShared && a.Kind != sim.KindPC {
			continue
		}
		name := sanitizeInline(a.DisplayName)
		if a.VisitorState != nil {
			name = sanitizeInline(travelerPersonaName(a.DisplayName))
			liveTravelerNames[name] = true
			travelers[id] = true
		}
		add(id, name)
	}
	// Somebody on a journey is still one of the village (LLM-1542). Without him his first
	// name alone would mean the other man who has it.
	for _, gone := range snap.Away {
		if gone.Status == sim.AwayTraveling {
			add(gone.ID, sanitizeInline(gone.DisplayName))
		}
	}
	for _, persona := range sim.VisitorPersonas() {
		name := sanitizeInline(persona.Name)
		if liveTravelerNames[name] {
			continue
		}
		if _, live := snap.Actors[persona.ID]; live {
			continue
		}
		travelers[persona.ID] = true
		add(persona.ID, name)
	}
	// Map order is random; sort so ties resolve the same way every render.
	sort.Slice(cands, func(i, j int) bool { return cands[i].id < cands[j].id })

	// "John Ellis" is ours, and not the guest John Ellis of Salem.
	livesHere := make(map[string]bool)
	for _, c := range cands {
		if !c.guest {
			livesHere[strings.Join(c.words, " ")] = true
			livesHere[strings.Join(c.core, " ")] = true
		}
	}

	// Single-word index: the first and last core word of each name. A one-word
	// name ("Jefferey") is its own first word. A title or an initial is never
	// indexed.
	single := make(map[string][]sim.ActorID)
	for _, c := range cands {
		keys := []string{c.core[0]}
		if last := c.core[len(c.core)-1]; len(c.core) > 1 && last != c.core[0] {
			keys = append(keys, last)
		}
		for _, k := range keys {
			if nameTitles[k] || len([]rune(k)) < 2 {
				continue
			}
			single[k] = append(single[k], c.id)
		}
	}
	// runsAt reports whether a multi-word name runs in toks from position i
	// inside one sentence ("Ask Elizabeth. Ellis can wait." names nobody).
	runsAt := func(toks []nameToken, i int, words []string) bool {
		if len(words) < 2 || i+len(words) > len(toks) {
			return false
		}
		for k, w := range words {
			if toks[i+k].lower != w {
				return false
			}
			if k > 0 && toks[i+k].sentenceStart {
				return false
			}
		}
		return true
	}

	type hit struct {
		id  sim.ActorID
		pos int
	}
	nameOf := make(map[sim.ActorID]string, len(cands))
	for _, c := range cands {
		nameOf[c.id] = c.name
	}
	firstHit := make(map[sim.ActorID]int)
	saidOf := make(map[sim.ActorID]string)
	note := func(id sim.ActorID, at int, said string) {
		if _, seen := firstHit[id]; !seen {
			firstHit[id] = at
			saidOf[id] = said
		}
	}
	pos := 0
	for _, text := range texts {
		toks := tokenizeSpeech(text)
		for i := 0; i < len(toks); {
			// Multi-word names first, longest span wins. Every actor whose full
			// or title-less name runs that long from here is a match; more than
			// one distinct actor means the mention is ambiguous and names nobody.
			// Either way the span is consumed, so its words are never read again
			// as lone names ("John Smith" must not also match a "John").
			longest := 0
			var matched []sim.ActorID
			for _, c := range cands {
				n := 0
				if runsAt(toks, i, c.words) {
					n = len(c.words)
				}
				if runsAt(toks, i, c.core) && len(c.core) > n && !(c.guest && livesHere[strings.Join(c.core, " ")]) {
					n = len(c.core)
				}
				switch {
				case n == 0 || n < longest:
				case n > longest:
					longest = n
					matched = []sim.ActorID{c.id}
				default:
					matched = append(matched, c.id)
				}
			}
			if longest > 0 {
				if len(matched) == 1 {
					note(matched[0], pos+i, nameOf[matched[0]])
				}
				i += longest
				continue
			}
			// Then a lone first name or surname: proper-noun case, not opening a
			// sentence, and carried by exactly one actor.
			t := toks[i]
			if t.capitalized && !t.sentenceStart {
				if ids := single[t.lower]; len(ids) == 1 {
					note(ids[0], pos+i, spokenNameWord(nameOf[ids[0]], t.lower))
				}
			}
			i++
		}
		pos += len(toks)
	}
	hits := make([]hit, 0, len(firstHit))
	for id, p := range firstHit {
		hits = append(hits, hit{id: id, pos: p})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].pos != hits[j].pos {
			return hits[i].pos < hits[j].pos
		}
		return hits[i].id < hits[j].id
	})
	out := make([]namedPerson, len(hits))
	for i, h := range hits {
		out[i] = namedPerson{id: h.id, name: nameOf[h.id], said: saidOf[h.id], traveler: travelers[h.id]}
	}
	return out
}
