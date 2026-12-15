package sim

import (
	"errors"
	"math/rand/v2"
	"slices"
	"time"
)

// tavern_party.go — LLM-1214. An operator calls the villagers to the Tavern: the
// fiddler and some others walk there (a sleeper is woken by the walk), and while
// the party lasts nothing sends them home.
//
// This is the one evening the engine starts the walk: the ordinary evening cue
// (perception buildEveningLeisure) leaves it to each villager, and they come one
// or two at a time. What they do once they are there stays their own choice, and
// a guest who walks out is a guest no longer.
//
// Held in memory only. After an engine restart the guests are ordinary villagers
// out late, and the usual steers take them home.

const (
	// TavernPartyGuests and TavernPartyLength are what a call with no numbers gets.
	TavernPartyGuests = 9
	TavernPartyLength = 2 * time.Hour

	// partyPlayerGrace ends a party no player has been at for this long. It also
	// gives the players that long to arrive.
	partyPlayerGrace = 15 * time.Minute

	// partyMomentGap is how often somebody is moved to do something. It must
	// stay under HuddleConversationWindDownDefault: each moment starts the room's
	// conversation afresh, which is what keeps the wind-down from sending people home.
	partyMomentGap = 3 * time.Minute
	// partyFirstMoment leaves the guests time to walk there.
	partyFirstMoment = 4 * time.Minute

	// One guest sets off after another, this far apart and up to as long again
	// (nine guests take about five minutes).
	partyArrivalGap = 25 * time.Second
)

// partyMoments are what a guest is moved to do, in turn. Each asks for one act,
// speech or an order: speech alone must not be a wager or a round of drinks,
// which no tool would keep. An order is an ordinary sale the keeper is paid for.
// They follow "You feel a strong, insistent pull: " in the prompt.
var partyMoments = []string{
	"tell the whole room a tall tale, the stranger the better, and swear every word of it is true.",
	partyDrink,
	"raise your cup to somebody here by name, with a reason that will make the others laugh.",
	partySupper,
	"strike up a verse of a song the whole room can stamp to.",
	partyDrink,
	"pose the company a riddle and let nobody off until they have guessed at it.",
	partySupper,
	"draw out whoever has said the least tonight, and ask them for a story of their own.",
	partyDrink,
	"tease a neighbor here, kindly, and loud enough for everyone to enjoy it.",
	partyDrink,
	"lower your voice and tell them of the strangest thing ever seen in the woods by night.",
}

const (
	partyDrink  = "order a drink from the keeper and drink it here with the company."
	partySupper = "order something hot to eat from the keeper and eat it here with the company."
)

const partyOverPull = "the evening has run its course, and home is calling."

var (
	ErrTavernPartyOn      = errors.New("the villagers are already called to the Tavern")
	ErrTavernPartyOff     = errors.New("nobody is called to the Tavern")
	ErrTavernNotAttended  = errors.New("no keeper is up and about at the Tavern")
	ErrTavernPartyNoGuest = errors.New("no villager is free to come to the Tavern")
)

// tavernParty is the party under way (World.party); nil when there is none.
type tavernParty struct {
	At     StructureID
	Guests map[ActorID]struct{}
	// Waiting is who may still be asked to come, in order, and Places how many of
	// them there is room for. They are not guests until they set off.
	Waiting      []ActorID
	Places       int
	NextArrival  time.Time
	Until        time.Time
	LastPlayerAt time.Time
	NextMoment   time.Time
	Moments      int
}

// TavernPartyResult is what a call did. Guests are those asked; one who is busy
// when their turn comes gives way to the next villager who is free.
type TavernPartyResult struct {
	At     StructureID
	Until  time.Time
	Guests []string
}

// StartTavernParty calls up to guests villagers to the Tavern for length. A
// fiddler who is free sets off at once and whoever is there already joins in; the
// rest, a mix that differs from call to call, follow one by one.
func StartTavernParty(guests int, length time.Duration, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if w.party != nil {
				return nil, ErrTavernPartyOn
			}
			at, ok := attendedTavern(w, now)
			if !ok {
				return nil, ErrTavernNotAttended
			}
			party := &tavernParty{
				At:           at,
				Guests:       map[ActorID]struct{}{},
				Until:        now.Add(length),
				LastPlayerAt: now,
				NextMoment:   now.Add(partyFirstMoment),
				Places:       guests,
			}
			out := TavernPartyResult{At: at, Until: party.Until}
			for i, a := range partyInvitees(w, at, now) {
				party.Waiting = append(party.Waiting, a.ID)
				if i < guests {
					out.Guests = append(out.Guests, a.DisplayName)
				}
			}
			w.party = party
			if !nextPartyGuest(w, now) {
				w.party = nil
				return nil, ErrTavernPartyNoGuest
			}
			for party.Places > 0 && len(party.Waiting) > 0 && inTavernRoom(w, w.Actors[party.Waiting[0]], now) {
				nextPartyGuest(w, now)
			}
			return out, nil
		},
	}
}

// EndTavernParty ends the party now.
func EndTavernParty(now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if w.party == nil {
				return nil, ErrTavernPartyOff
			}
			endTavernParty(w, now)
			return nil, nil
		},
	}
}

// nextPartyGuest sets off the next of those waiting who can come, and says when
// the one after may follow. False when nobody could.
func nextPartyGuest(w *World, now time.Time) bool {
	p := w.party
	p.NextArrival = now.Add(partyArrivalGap + rand.N(partyArrivalGap))
	for len(p.Waiting) > 0 {
		a := w.Actors[p.Waiting[0]]
		p.Waiting = p.Waiting[1:]
		if !mayJoinParty(w, a, now) {
			continue
		}
		// The walk is what wakes a sleeper, one in a room upstairs too.
		if a.InsideStructureID != p.At || !inTavernRoom(w, a, now) {
			if _, err := MoveActor(a.ID, NewStructureEnterDestination(p.At), true, now).Fn(w); err != nil {
				continue // no way there
			}
		}
		p.Guests[a.ID] = struct{}{}
		p.Places--
		return true
	}
	return false
}

// attendedTavern is the tavern with a keeper up and about in it, by id when
// there are several.
func attendedTavern(w *World, now time.Time) (StructureID, bool) {
	var found []StructureID
	for id, o := range w.VillageObjects {
		at := StructureID(id)
		if o != nil && o.HasTag(VisitorTagTavern) && w.Structures[at] != nil && establishmentHasAwakeKeeperPresent(w, at, "", now) {
			found = append(found, at)
		}
	}
	if len(found) == 0 {
		return "", false
	}
	return slices.Min(found), true
}

// partyInvitees is everyone free to come, in the order they are asked.
func partyInvitees(w *World, at StructureID, now time.Time) []*Actor {
	var free []*Actor
	for _, a := range w.Actors {
		if mayJoinParty(w, a, now) {
			free = append(free, a)
		}
	}
	rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	rank := func(a *Actor) int {
		if _, ok := a.Attributes[AttrFiddler]; ok {
			return 0
		}
		if a.InsideStructureID == at {
			return 1
		}
		return 2
	}
	slices.SortStableFunc(free, func(a, b *Actor) int { return rank(a) - rank(b) })
	return free
}

// mayJoinParty reports whether a resident villager has nothing that should keep
// them: no work, no urgent need, nothing half done. Asleep is no obstacle.
func mayJoinParty(w *World, a *Actor, now time.Time) bool {
	if a == nil || !isAgentNPC(a) || a.VisitorState != nil {
		return false
	}
	if a.BreakUntil != nil && a.BreakUntil.After(now) {
		return false
	}
	return !actorOnShift(w, a, localMinuteOfDay(w, now)) && !workerHasLiveJob(w, a.ID) &&
		!RouteInFlight(w, a.ID) && a.SourceActivity == nil && !anyNeedRedOrWorse(w, a)
}

// partyPlace is the tavern the actor has been called to, or "".
func partyPlace(w *World, id ActorID) StructureID {
	if w.party == nil {
		return ""
	}
	if _, ok := w.party.Guests[id]; !ok {
		return ""
	}
	return w.party.At
}

// tendTavernParty lets go of guests who left, ends a party that is over, and
// every few minutes moves somebody to liven up the room. It runs on the
// familiar tick. MUST be called from inside a Command.Fn.
func tendTavernParty(w *World, now time.Time) {
	p := w.party
	if p == nil {
		return
	}
	for id := range p.Guests {
		if a := w.Actors[id]; a == nil || (a.InsideStructureID != p.At && !headingInto(a, p.At)) {
			delete(p.Guests, id)
		}
	}
	player := playerAtParty(w, now)
	if player {
		p.LastPlayerAt = now
	}
	coming := p.Places > 0 && len(p.Waiting) > 0
	if len(p.Guests) == 0 && !coming || !now.Before(p.Until) || now.Sub(p.LastPlayerAt) >= partyPlayerGrace {
		endTavernParty(w, now)
		return
	}
	if coming && !now.Before(p.NextArrival) {
		nextPartyGuest(w, now)
	}
	if now.Before(p.NextMoment) {
		return
	}
	p.NextMoment = now.Add(partyMomentGap)
	refreshTalkAt(w, p.At, now)
	if player {
		partyMoment(w, now)
	}
}

// endTavernParty lets everyone go home: it gives the guests still there a reason
// to, and turns back those still on their way.
func endTavernParty(w *World, now time.Time) {
	p := w.party
	w.party = nil
	for id := range p.Guests {
		a := w.Actors[id]
		if a == nil {
			continue
		}
		if a.InsideStructureID == p.At {
			pull(w, a, partyOverPull, now)
		} else if home, ok := windDownTarget(w, a, now); ok && headingInto(a, p.At) {
			// No way home is no harm: they arrive to an ordinary evening.
			_, _ = MoveActor(a.ID, NewStructureEnterDestination(home), true, now).Fn(w)
		}
	}
}

// headingInto reports whether a is walking into the structure.
func headingInto(a *Actor, at StructureID) bool {
	if a.MoveIntent == nil {
		return false
	}
	d := a.MoveIntent.Destination
	return d.Kind == MoveDestinationStructureEnter && d.StructureID != nil && *d.StructureID == at
}

// playerAtParty reports whether a player with a live client is up and about in
// the party's room.
func playerAtParty(w *World, now time.Time) bool {
	for id := range w.actorsByStructure[w.party.At] {
		a := w.Actors[id]
		if a != nil && a.Kind == KindPC && inTavernRoom(w, a, now) &&
			!PCPresenceStale(a.LastPCSeenAt, now, PCPresenceStaleAfter(w)) {
			return true
		}
	}
	return false
}

// refreshTalkAt starts the conversation at a structure afresh, so that its age and
// length do not count as a reason to end it.
func refreshTalkAt(w *World, at StructureID, now time.Time) {
	id, ok := findActiveHuddleAt(w, at)
	if !ok {
		return
	}
	touchHuddleProgress(w, id, now)
	h := w.Huddles[id]
	h.ConversationSince = now
	h.LoopingSince = nil
	h.LoopingReason = ""
}

// partyMoment moves one guest in the room to do the next of partyMoments. An
// order needs a guest in conversation: only they have the buying tool.
func partyMoment(w *World, now time.Time) {
	urge := partyMoments[w.party.Moments%len(partyMoments)]
	w.party.Moments++
	order := urge == partyDrink || urge == partySupper
	var here []*Actor
	for id := range w.party.Guests {
		if a := w.Actors[id]; a != nil && a.MoveIntent == nil && inTavernRoom(w, a, now) && !(order && a.CurrentHuddleID == "") {
			here = append(here, a)
		}
	}
	if len(here) > 0 {
		pull(w, here[rand.IntN(len(here))], urge, now)
	}
}

// pull gives a an urge on a turn of its own, as the umbilical's nudge does.
func pull(w *World, a *Actor, urge string, now time.Time) {
	tryStampWarrant(w, a, WarrantMeta{Force: true, Reason: AdminDirectiveWarrantReason{Message: urge}}, now)
}

// PartyListeners is who is asked to answer a line. In any ordinary conversation
// that is everybody who heard it. At the party it is the one spoken to, or, when
// nobody is named, one villager, or two for a player's line with the keeper first
// (it may be an order). The rest still heard it: the line is in the room's recent
// talk the next time they speak.
func PartyListeners(w *World, s *Spoke) []ActorID {
	if w.party == nil {
		return s.RecipientIDs
	}
	if h := w.Huddles[s.HuddleID]; h == nil || h.StructureID != w.party.At {
		return s.RecipientIDs
	}
	return fewListeners(w, s, w.party.At)
}

// fewListeners picks who is asked to answer a line in a full room at: the one spoken to,
// or one villager, or two for a player's line.
func fewListeners(w *World, s *Spoke, at StructureID) []ActorID {
	if s.AddressedID != "" {
		if !slices.Contains(s.RecipientIDs, s.AddressedID) {
			return nil
		}
		return []ActorID{s.AddressedID}
	}
	speaker := w.Actors[s.SpeakerID]
	player := speaker != nil && speaker.Kind == KindPC
	var able []*Actor
	for _, id := range s.RecipientIDs {
		a := w.Actors[id]
		if a == nil || !isAgentNPC(a) || a.MoveIntent != nil || actorIsResting(a, s.At) {
			continue
		}
		// A villager at their meal or a job has no turn for another villager's
		// words (actorCanReactNow), so asking them would leave a silence.
		if !player && (a.SourceActivity != nil || laborPinsWorker(w, a, s.At)) {
			continue
		}
		able = append(able, a)
	}
	rand.Shuffle(len(able), func(i, j int) { able[i], able[j] = able[j], able[i] })
	answers := 1
	if player {
		answers = 2
		if i := slices.IndexFunc(able, func(a *Actor) bool { return actorIsEstablishmentKeeper(a, at) }); i > 0 {
			able[0], able[i] = able[i], able[0]
		}
	}
	var out []ActorID
	for _, a := range able[:min(answers, len(able))] {
		out = append(out, a.ID)
	}
	return out
}
