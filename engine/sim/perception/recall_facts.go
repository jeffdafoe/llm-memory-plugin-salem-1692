package perception

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// recall_facts.go — LLM-1409: what a villager has learned, for the recall tool.
//
// recall used to search only the villager's llm-memory notes. A worker who asked
// "what job did Prudence Ward set me to?" got old, unrelated notes, because the job
// is engine state (the labor ledger), not a note. These facts let recall answer from
// the engine first, in a "You know:" block before the notes.
//
// Only what he has learned:
//   - his own live labor jobs (booked, en route, working), as worker or employer;
//   - each acquaintance's trade and workplace, and their home only if that home is
//     among his known places;
//   - his known structure places: whose they are and what he has used them for;
//   - the goods he carries that he bought: of whom, and when.
//
// Never current whereabouts, stock or opening hours. A villager he has not met is
// listed by name only, so recall can say "someone may tell you" instead of nothing.
//
// The harness builds the facts once per turn from the published snapshot (off the
// world goroutine), like sim.CollectRememberedPlaces, and threads them to the recall
// handler, which matches the query against the Names and renders the Text. The text
// is built here because the labor wording it reuses (workplaceLabel, the payment
// and length phrases) lives in this package.

// RecallFacts is the per-turn set of facts recall can answer from. The zero value
// means "knows nothing", and recall then behaves as it did before LLM-1409.
type RecallFacts struct {
	// Names are how the actor says the names of people, when he is a guest from another
	// village (LLM-1544), and nil for everybody else. The facts have the names of the world.
	Names *sim.ReaderNames
	// Here is the name of this village when it knows of another one, and "" otherwise. With it,
	// recall keeps "John Ellis" and "John Ellis of Salem" apart.
	Here string
	// Village is the name of the village he lives in, and Villages are the others that a
	// question of his can be about (LLM-1550).
	Village  string
	Villages []string
	// Dealings are the actor's own live labor jobs, in LaborID order.
	Dealings []RecallFact
	// People are the other villagers, sorted by name. Known is false for one he has
	// not met.
	People []RecallPerson
	// Places are his known structure places, sorted by label.
	Places []RecallFact
	// Purchases are the goods he carries that he bought, by display label. recall and
	// memorize both answer from them (LLM-1462, bought_of.go).
	Purchases []RecallPurchase
	// PlaceNames are the display names of every structure in the village, sorted.
	// Never rendered: recall uses them only to take place names out of the query
	// before it matches a person by first name, so the "Hannah" in "Hannah's Inn"
	// is not read as a person.
	PlaceNames []string
}

// RecallFact is one line of what the actor knows, plus what calls it up. Person is
// the other party of a dealing ("" for a place); Places are structure display names.
// recall lets a person match by first name, but a place only by its full name.
type RecallFact struct {
	Text   string
	Person string
	Places []string
}

// RecallPerson is one villager by display name. For a stranger, Text is the "someone
// may tell you" line; for an acquaintance with no trade, workplace or known home to
// tell of, it is "". Known also decides whether a first name alone may match (recall).
type RecallPerson struct {
	Name  string
	Known bool
	Text  string
	// WithHim: he speaks with him now, or would if he said something.
	WithHim bool
}

// BuildRecallFacts collects what subjectID has learned from snap. Pure over the
// snapshot and deterministic (every map walk is sorted), so a golden can pin it.
func BuildRecallFacts(snap *sim.Snapshot, subjectID sim.ActorID) RecallFacts {
	if snap == nil {
		return RecallFacts{}
	}
	subject := snap.Actors[subjectID]
	if subject == nil {
		return RecallFacts{}
	}
	nouns := buildItemNouns(snap)
	return RecallFacts{
		Names:      sim.NamesSeenBy(snap, subjectID),
		Here:       hereWithGuests(snap),
		Village:    sim.VillageNameOr(snap.VillageName),
		Villages:   otherVillages(snap),
		Dealings:   recallDealings(snap, subjectID, subject, nouns),
		People:     recallPeople(snap, subjectID, subject),
		Places:     recallPlaces(snap, subjectID, subject, nouns),
		Purchases:  BuildRecallPurchases(snap, subjectID),
		PlaceNames: villagePlaceNames(snap),
	}
}

// AsSeen returns the facts of a guest in the names that he knows, for his home, where recall
// runs (LLM-1550). For everybody else they are as they were.
func (f RecallFacts) AsSeen() RecallFacts {
	names := f.Names
	if names == nil {
		return f
	}
	facts := func(from []RecallFact) []RecallFact {
		out := make([]RecallFact, len(from))
		for i, x := range from {
			out[i] = RecallFact{Text: names.SeenText(x.Text), Person: names.Seen(x.Person), Places: x.Places}
		}
		return out
	}
	f.Names, f.Here = nil, ""
	f.Dealings, f.Places = facts(f.Dealings), facts(f.Places)
	people := make([]RecallPerson, len(f.People))
	for i, p := range f.People {
		people[i] = RecallPerson{Name: names.Seen(p.Name), Known: p.Known, Text: names.SeenText(p.Text), WithHim: p.WithHim}
	}
	f.People = people
	bought := make([]RecallPurchase, len(f.Purchases))
	for i, p := range f.Purchases {
		p.Of = names.SeenText(p.Of)
		bought[i] = p
	}
	f.Purchases = bought
	return f
}

// Elsewhere reports whether the words from i on say that the person who was named before
// them is of another village: "of salem". It is false for "of the inn" and for this
// village, and always in a village that never had a guest. words are in small letters.
func (f RecallFacts) Elsewhere(words []string, i int) bool {
	if f.Here == "" || len(words) < i+2 || words[i] != "of" || words[i+1] == "the" {
		return false
	}
	here := strings.Fields(strings.ToLower(f.Here))
	after := words[i+1:]
	return len(after) < len(here) || !slices.Equal(after[:len(here)], here)
}

// otherVillages is every other village of which this one knows, by name: a question can be
// about each of them.
func otherVillages(snap *sim.Snapshot) []string {
	var out []string
	for _, v := range snap.KnownVillages {
		out = append(out, v.Name)
	}
	for _, a := range snap.Actors {
		if a != nil && a.Guest != nil {
			out = append(out, a.Guest.VillageName)
		}
	}
	for _, p := range snap.Away {
		if p.Guest != nil {
			out = append(out, p.Guest.VillageName)
		}
		if p.Trip != nil {
			out = append(out, p.Trip.VillageName)
		}
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(name string) bool { return name == "" })
}

// hereWithGuests is RecallFacts.Here.
func hereWithGuests(snap *sim.Snapshot) string {
	if len(otherVillages(snap)) > 0 {
		return sim.VillageNameOr(snap.VillageName)
	}
	return ""
}

// villagePlaceNames lists every structure's display name once, sorted.
func villagePlaceNames(snap *sim.Snapshot) []string {
	seen := map[string]bool{}
	var out []string
	for _, st := range snap.Structures {
		if st == nil || st.DisplayName == "" || seen[st.DisplayName] {
			continue
		}
		seen[st.DisplayName] = true
		out = append(out, st.DisplayName)
	}
	sort.Strings(out)
	return out
}

// knows reports whether the subject has met the named person. Acquaintances is
// keyed by display name (see sim.Acquaintance).
func knows(subject *sim.ActorSnapshot, name string) bool {
	if subject == nil || name == "" {
		return false
	}
	_, ok := subject.Acquaintances[name]
	return ok
}

// recallPlaceLabel is a structure's label for a sentence ("the Apothecary",
// "Hannah's Inn"), the same form workplaceLabel gives. ok is false when the id
// resolves to nothing.
func recallPlaceLabel(snap *sim.Snapshot, sid sim.StructureID) (string, bool) {
	label, ok := sim.ResolveStructureLabel(snap, sid)
	if !ok || label == "" {
		return "", false
	}
	return sim.WithDefiniteArticle(sanitizeInline(label)), true
}

// recallPlaceName is the raw display name the query is matched against.
func recallPlaceName(snap *sim.Snapshot, sid sim.StructureID) string {
	label, _ := sim.ResolveStructureLabel(snap, sid)
	return label
}

// upperFirst capitalizes a sentence-initial label ("the Apothecary" -> "The Apothecary").
func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// recallDealings renders each live labor job the subject is party to. The wording
// follows the booked-work lines (renderBookedWork / renderBookedHands) so a worker
// reads the same terms in recall as in his prompt.
func recallDealings(snap *sim.Snapshot, subjectID sim.ActorID, subject *sim.ActorSnapshot, nouns itemNouns) []RecallFact {
	var ids []sim.LaborID
	for id, o := range snap.LaborLedger {
		if o == nil || (o.WorkerID != subjectID && o.EmployerID != subjectID) {
			continue
		}
		switch o.State {
		case sim.LaborStateBooked, sim.LaborStateEnRoute, sim.LaborStateWorking:
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	var out []RecallFact
	for _, id := range ids {
		o := snap.LaborLedger[id]
		employer := snap.Actors[o.EmployerID]
		otherID := o.EmployerID
		if o.EmployerID == subjectID {
			otherID = o.WorkerID
		}
		other := snap.Actors[otherID]
		if other == nil {
			continue
		}
		otherName := descriptorLabel(sanitizeInline(other.DisplayName), other.Role, knows(subject, other.DisplayName))
		place := workplaceLabel(snap, employer)
		length := humanizeWorkMinutes(o.DurationMin)
		pay := formatOfferPayment(o.Reward, o.RewardItems, nouns)

		var text string
		if o.WorkerID == subjectID {
			text = workerDealing(snap, o, otherName, place, length, pay)
		} else {
			text = employerDealing(snap, o, otherName, place, length, pay)
		}
		fact := RecallFact{Text: text, Person: other.DisplayName}
		if employer != nil {
			if n := recallPlaceName(snap, employer.WorkStructureID); n != "" {
				fact.Places = []string{n}
			}
		}
		out = append(out, fact)
	}
	return out
}

// remainingWork is the time left on a job being worked, for "About ... of it remain".
// "" when the window is unknown or already past.
func remainingWork(snap *sim.Snapshot, o *sim.LaborOffer) string {
	if o.WorkingUntil == nil || !o.WorkingUntil.After(snap.PublishedAt) {
		return ""
	}
	// Round up so a job with seconds left never reads "0 minutes".
	min := int((o.WorkingUntil.Sub(snap.PublishedAt) + time.Minute - 1) / time.Minute)
	return humanizeWorkMinutes(min)
}

func workerDealing(snap *sim.Snapshot, o *sim.LaborOffer, employer, place, length, pay string) string {
	terms := fmt.Sprintf("about %s of work for %s", length, pay)
	switch o.State {
	case sim.LaborStateWorking:
		s := fmt.Sprintf("You are working for %s at %s: %s.", employer, place, terms)
		if left := remainingWork(snap, o); left != "" {
			s += fmt.Sprintf(" About %s of it remain.", left)
		}
		return s
	case sim.LaborStateEnRoute:
		return fmt.Sprintf("You have agreed to work for %s at %s: %s. You are expected there now, and the work begins once you are both there.", employer, place, terms)
	default:
		when := sim.LaborStartProse(o.StartsAt, snap.PublishedAt, snap.VillageLocation)
		s := fmt.Sprintf("You have promised to work for %s at %s: %s.", employer, place, terms)
		if when == "" {
			return s
		}
		if snap.PublishedAt.Before(o.StartsAt) {
			return s + fmt.Sprintf(" It begins %s.", when)
		}
		return s + fmt.Sprintf(" It was to begin %s, and they expect you there.", when)
	}
}

func employerDealing(snap *sim.Snapshot, o *sim.LaborOffer, worker, place, length, pay string) string {
	terms := fmt.Sprintf("about %s, for %s when it's done", length, pay)
	switch o.State {
	case sim.LaborStateWorking:
		s := fmt.Sprintf("%s is working for you at %s: %s.", upperFirst(worker), place, terms)
		if left := remainingWork(snap, o); left != "" {
			s += fmt.Sprintf(" About %s of it remain.", left)
		}
		return s
	case sim.LaborStateEnRoute:
		return fmt.Sprintf("%s has agreed to work for you at %s: %s. They are to come there now, and the work begins once you are both there.", upperFirst(worker), place, terms)
	default:
		when := sim.LaborStartProse(o.StartsAt, snap.PublishedAt, snap.VillageLocation)
		s := fmt.Sprintf("%s has promised to work for you at %s: %s.", upperFirst(worker), place, terms)
		if when == "" {
			return s
		}
		if snap.PublishedAt.Before(o.StartsAt) {
			return s + fmt.Sprintf(" They come %s.", when)
		}
		return s + fmt.Sprintf(" It was to begin %s.", when)
	}
}

// isVillager reports whether an actor is a person recall can be asked about: an NPC
// or a player. Decorative actors (sprites, animals) are not.
func isVillager(a *sim.ActorSnapshot) bool {
	if a == nil || a.DisplayName == "" {
		return false
	}
	switch a.Kind {
	case sim.KindNPCStateful, sim.KindNPCShared, sim.KindPC:
		return true
	}
	return false
}

// recallPeople lists every other villager by name. For an acquaintance it says what
// an acquaintance knows: trade and workplace, and home only when the home is among
// the subject's known places. A stranger carries the name alone.
func recallPeople(snap *sim.Snapshot, subjectID sim.ActorID, subject *sim.ActorSnapshot) []RecallPerson {
	near := buildSurroundings(snap, subjectID, subject)
	with := map[sim.ActorID]bool{}
	for _, m := range withHim(near) {
		with[m.ID] = true
	}
	var out []RecallPerson
	for id, a := range snap.Actors {
		if id == subjectID || !isVillager(a) {
			continue
		}
		p := RecallPerson{Name: a.DisplayName, Known: knows(subject, a.DisplayName), WithHim: with[id]}
		if p.Known {
			p.Text = acquaintanceText(snap, subject, a)
		} else {
			// No village directory (Jeff): he can ask someone, which is itself a scene.
			p.Text = fmt.Sprintf("You don't know where %s works; someone may tell you.", sanitizeInline(a.DisplayName))
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func acquaintanceText(snap *sim.Snapshot, subject *sim.ActorSnapshot, a *sim.ActorSnapshot) string {
	name := sanitizeInline(a.DisplayName)
	role := sanitizeInline(a.Role)
	work, hasWork := "", false
	if a.WorkStructureID != "" {
		work, hasWork = recallPlaceLabel(snap, a.WorkStructureID)
	}
	var s string
	switch {
	case role != "" && hasWork:
		s = fmt.Sprintf("%s is %s and works at %s.", name, sim.WithIndefiniteArticle(role), work)
	case role != "":
		s = fmt.Sprintf("%s is %s.", name, sim.WithIndefiniteArticle(role))
	case hasWork:
		s = fmt.Sprintf("%s works at %s.", name, work)
	}
	if a.HomeStructureID != "" && subject.KnownPlaces[sim.PlaceRef(a.HomeStructureID)] != nil {
		if home, ok := recallPlaceLabel(snap, a.HomeStructureID); ok {
			switch {
			case s == "":
				// No trade or workplace to tell of: the home opens the line, by name.
				s = fmt.Sprintf("%s lives at %s.", name, home)
			case hasWork && a.HomeStructureID == a.WorkStructureID:
				s += " They live there too."
			default:
				s += fmt.Sprintf(" They live at %s.", home)
			}
		}
	}
	return strings.TrimSpace(s)
}

// recallPlaces renders each known STRUCTURE place. Known objects (bushes, wells) are
// left out: their names repeat across the village ("Raspberry Bush"), so a name in
// the query cannot pick one out.
func recallPlaces(snap *sim.Snapshot, subjectID sim.ActorID, subject *sim.ActorSnapshot, nouns itemNouns) []RecallFact {
	type placed struct {
		label string
		sid   sim.StructureID
		fact  RecallFact
	}
	var list []placed
	for ref, kp := range subject.KnownPlaces {
		if kp == nil || kp.Kind != sim.PlaceKindStructure {
			continue
		}
		sid := sim.StructureID(ref)
		if snap.Structures[sid] == nil {
			continue
		}
		label, ok := recallPlaceLabel(snap, sid)
		if !ok {
			continue
		}
		text := placeText(snap, subjectID, subject, sid, label, kp, nouns)
		list = append(list, placed{label: label, sid: sid, fact: RecallFact{Text: text, Places: []string{recallPlaceName(snap, sid)}}})
	}
	// By label, then by id: two places may share a label ("Mill"), and map order
	// must not decide which reads first.
	sort.Slice(list, func(i, j int) bool {
		if list[i].label != list[j].label {
			return list[i].label < list[j].label
		}
		return list[i].sid < list[j].sid
	})
	out := make([]RecallFact, 0, len(list))
	for _, p := range list {
		out = append(out, p.fact)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// placeText says whose a known place is and what the subject has used it for, as a
// scene: "The Apothecary is where Prudence Ward works. You have bought tinctures there."
// Only acquaintances are named as keeper or resident.
func placeText(snap *sim.Snapshot, subjectID sim.ActorID, subject *sim.ActorSnapshot, sid sim.StructureID, label string, kp *sim.KnownPlace, nouns itemNouns) string {
	var whose []string
	if kp.HasAffordance("own_anchor:home") {
		whose = append(whose, "your home")
	}
	if kp.HasAffordance("own_anchor:work") {
		whose = append(whose, "where you work")
	}
	var ids []sim.ActorID
	for id := range snap.Actors {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		a := snap.Actors[id]
		if id == subjectID || !isVillager(a) || !knows(subject, a.DisplayName) {
			continue
		}
		name := sanitizeInline(a.DisplayName)
		if a.WorkStructureID == sid {
			whose = append(whose, fmt.Sprintf("where %s works", name))
		} else if a.HomeStructureID == sid {
			whose = append(whose, fmt.Sprintf("where %s lives", name))
		}
	}

	var bought []string
	ate, drank := false, false
	for _, aff := range kp.Affordances {
		switch {
		case strings.HasPrefix(aff, "vendor:"):
			// A bare "vendor:" names no good, so there is nothing to list. Bundles
			// bought before LLM-1316 left them; the Postgres load drops them too.
			kind := sim.ItemKind(strings.TrimSpace(strings.TrimPrefix(aff, "vendor:")))
			if kind != "" {
				bought = append(bought, nouns.count(kind, 2))
			}
		case aff == "free_source:hunger":
			ate = true
		case aff == "free_source:thirst":
			drank = true
		}
	}

	var b strings.Builder
	if len(whose) > 0 {
		fmt.Fprintf(&b, "%s is %s.", upperFirst(label), joinAnd(whose))
	} else {
		fmt.Fprintf(&b, "You have been to %s.", label)
	}
	if len(bought) > 0 {
		fmt.Fprintf(&b, " You have bought %s there.", joinAnd(bought))
	}
	switch {
	case ate && drank:
		b.WriteString(" You have eaten and drunk there.")
	case ate:
		b.WriteString(" You have eaten there.")
	case drank:
		b.WriteString(" You have drunk there.")
	}
	return b.String()
}

// joinAnd joins phrases as prose: "a", "a and b", "a, b and c".
func joinAnd(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	default:
		return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	}
}
