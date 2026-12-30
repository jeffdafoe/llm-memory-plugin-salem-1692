package sim

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"
)

// travel.go — LLM-1551: a villager goes to another village because he wants to.
//
// He chooses with the tool travel (ChooseTravel) and walks to the sign. Until he is there it is
// only a plan (TravelPlan). At the sign everything is checked once more, and the journey begins
// (StartJourney, journey_home.go), or he turns back and is told why.
//
// Whether he can choose is worked out in one place, travelOffers. The published snapshot has
// the result (ActorSnapshot.Travel), so his prompt, the tool and the command cannot disagree.
//
// An operator who sends somebody (StartJourney) asks none of this, on purpose: only what needs
// him here holds him back then too (keptFromLeaving).
//
// Without a road sign in the village nothing of this happens.

// The settings with the same names, when the owner has set none.
const (
	// DefaultTravelMaxAway is how many villagers are away at a time.
	DefaultTravelMaxAway = 1
	// DefaultTravelEveryDays is on how many days the thought of a journey comes to one
	// villager once. On real turns about one in five said yes to it, so each goes about once in
	// a month, and with some ten who can go, one of them every three days.
	DefaultTravelEveryDays = 5
)

const (
	// travelRest is how long after a visit he does not think of the next one. A visit is not
	// remembered for longer (visitKept).
	travelRest = visitKept
	// travelNightCoins is what a night in another village costs him: a bed for some 4 coins,
	// and his meals. travelSpareCoins is what he takes besides.
	travelNightCoins = 15
	travelSpareCoins = 10
	// travelNightMeals is how many things to eat he packs for each night.
	travelNightMeals = 2
	// travelLeavesBefore is how long before dusk nobody thinks of leaving any more. Who is on
	// his way by then still goes, until dusk.
	travelLeavesBefore = 2 * time.Hour
	// The thought comes to him when he has been left alone for travelThoughtQuiet, and stays for
	// travelThoughtLasts. If it stayed for the whole day, somebody who often sits alone would read
	// it twenty times, and go nearly each time.
	travelThoughtQuiet = 5 * time.Minute
	travelThoughtLasts = time.Hour
	// travelWaitsAtSign is how long he waits at the sign while the other village has not said yet
	// what a guest may bring. It is asked as soon as the road opens.
	travelWaitsAtSign = time.Minute
)

// TravelOffer is a village to which a villager can choose to go now.
type TravelOffer struct {
	VillageID string
	Village   string // "Beverly"
	// MaxNights is how long he can stay with the coins that he has.
	MaxNights int
}

// TravelPlan is a journey that he has chosen and not begun: he walks to the sign, or has just
// come there. It is never changed in place, and is in memory only: after a restart the walk goes
// on, and at the sign he can choose again.
type TravelPlan struct {
	VillageID string
	Village   string
	Sign      VillageObjectID
	Nights    int
	// Walk is his walk to the sign. With any other one the plan is over.
	Walk MovementAttemptID
	// AtSign is when he came to the sign. There he can still be turned back. Zero while he walks.
	AtSign time.Time
}

// travelPlan is his plan if it still stands, or nil. Whoever stops, or walks somewhere else, has
// given it up.
func (w *World) travelPlan(a *Actor) *TravelPlan {
	p := a.TravelPlan
	switch {
	case p == nil:
		return nil
	case p.AtSign.IsZero() && a.MoveIntent != nil && a.MoveIntent.AttemptID == p.Walk:
		return p
	case !p.AtSign.IsZero() && a.MoveIntent == nil && standsAtSign(a, w.VillageObjects[p.Sign]):
		return p
	}
	return nil
}

func standsAtSign(a *Actor, sign *VillageObject) bool {
	return sign.IsRoadSign() && a.InsideStructureID == "" && a.Pos.Chebyshev(sign.Pos.Tile()) <= guestSignReach
}

// travelOffers is where he can choose to go now, by name: as long as the thought is with him
// (wakeWithTravel). nil is nowhere. It runs for everybody at each publish.
func (w *World) travelOffers(a *Actor, now time.Time) []TravelOffer {
	if a.ThoughtOfTravel.IsZero() || now.Sub(a.ThoughtOfTravel) >= travelThoughtLasts {
		return nil
	}
	return w.couldTravelTo(a, now)
}

// couldTravelTo is where the thought of a journey could take him now. In a village without a road
// sign no other village is known, and most people have no such day, so that is asked first.
func (w *World) couldTravelTo(a *Actor, now time.Time) []TravelOffer {
	if len(w.KnownVillages) == 0 || !mayBeSentAway(a) || !w.thinksOfTravel(a, now) {
		return nil
	}
	signs := w.roadSigns()
	if len(signs) == 0 || w.travelPlan(a) != nil || !nameForAGuest(a.DisplayName) ||
		w.staysAtHisPost(a) || w.needsWork(a) || anyNeedRedOrWorse(w, a) ||
		w.travelHour(now, travelLeavesBefore) != "" || w.keptFromTravel(a, now) != "" {
		return nil
	}
	var out []TravelOffer
	for _, id := range villagesOfSigns(signs) {
		// What he has heard of the road can be old. If he thinks that nobody can pass he stays.
		// If the road has just closed he does not know it, and turns back at the sign.
		known := w.KnownVillages[id]
		if news, heard := a.RoadNews[id]; known.Name == "" || !known.Open || heard && !news.Open {
			continue
		}
		terms, has := w.journeysNow(now).terms[id]
		if nights := min(a.Coins, terms.MaxCoins, w.Settings.JourneyMaxCoins) / travelNightCoins; has && nights > 0 {
			out = append(out, TravelOffer{VillageID: id, Village: known.Name, MaxNights: min(nights, MaxGuestNights)})
		}
	}
	slices.SortFunc(out, func(x, y TravelOffer) int {
		return cmp.Or(cmp.Compare(x.Village, y.Village), cmp.Compare(x.VillageID, y.VillageID))
	})
	return out
}

func villagesOfSigns(signs []*VillageObject) []string {
	var out []string
	for _, sign := range signs {
		for _, id := range sign.LeadsTo {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// thinksOfTravel reports whether this is one of his days: about one in TravelEveryDays, and not
// soon after a visit, nor on a day on which he had to turn back. A villager to whom the tool is
// offered each day would be away most of the time.
//
// The day is drawn from his id and the date, so it is the same in every turn of the day, and
// after a restart.
func (w *World) thinksOfTravel(a *Actor, now time.Time) bool {
	date := w.villageDate(now)
	if w.Settings.TravelEveryDays <= 0 || a.TurnedBackOn == date {
		return false
	}
	for _, v := range a.Visits {
		if v.Ended.IsZero() || now.Sub(v.Ended) < travelRest {
			return false
		}
	}
	sum := sha256.Sum256([]byte(string(a.ID) + " " + date))
	return binary.BigEndian.Uint64(sum[:])%uint64(w.Settings.TravelEveryDays) == 0
}

func (w *World) villageDate(now time.Time) string {
	loc := w.Settings.Location
	if loc == nil {
		loc = time.UTC
	}
	return now.In(loc).Format(time.DateOnly)
}

// staysAtHisPost reports whether the village cannot do without him for a day: he feeds it or
// beds it, or its goods pass through his hands, and nobody else works at his place. Also the
// constable. It says nothing about somebody whom an operator sends.
func (w *World) staysAtHisPost(a *Actor) bool {
	if ActorIsConstable(a) {
		return true
	}
	place := w.VillageObjects[VillageObjectID(a.WorkStructureID)]
	if a.WorkStructureID == "" || place == nil || !slices.ContainsFunc([]string{VisitorTagTavern, "lodging", TagDistributor, TagWholesaler}, place.HasTag) {
		return false
	}
	for _, other := range w.Actors {
		if other != a && other.WorkStructureID == a.WorkStructureID {
			return false
		}
	}
	return true
}

// needsWork reports whether he has to look for work: a hand without a post, and without the
// coins with which one stops looking (workerIsComfortable).
func (w *World) needsWork(a *Actor) bool {
	return actorIsWorker(a) && !actorHasResolvableWorkplace(w, a) && !workerIsComfortable(w, a)
}

// travelHour is why nobody sets out at this hour, or "". before is how long before dusk the day
// ends for that.
func (w *World) travelHour(now time.Time, before time.Duration) string {
	dawn, dusk, ok := worldDawnDuskMinutes(w)
	if !ok {
		return ""
	}
	if minute := localMinuteOfDay(w, now); minute < dawn || minute >= dusk-int(before/time.Minute) {
		return "it was too late in the day to set out"
	}
	return ""
}

// keptFromTravel is what keeps him from a journey of his own choice, in words for him, or "". It
// is asked when he chooses, and again at the sign.
func (w *World) keptFromTravel(a *Actor, now time.Time) string {
	if keptFromLeaving(w, a, now) != "" {
		return "somebody here still needs you"
	}
	away := 0
	for _, other := range w.AwayActors {
		if other.isAway(AwayTraveling) && isAgentNPC(other) {
			away++
		}
	}
	for _, other := range w.Actors {
		if other != a && other.TravelPlan != nil && w.travelPlan(other) != nil {
			away++
		}
	}
	if away >= w.Settings.TravelMaxAway {
		return "others are away already, and the village cannot spare one more"
	}
	return ""
}

// travelPurse is the coins that he takes. The rest stays at home.
func travelPurse(a *Actor, nights int) int {
	return min(a.Coins, nights*travelNightCoins+travelSpareCoins)
}

// travelPack is the goods that he takes: his clothes, one of each, and something to eat. A
// keeper's stock is in the same inventory, and stays.
func travelPack(w *World, a *Actor, nights int) []ActorInventoryRow {
	var out []ActorInventoryRow
	var food []ItemKind
	eases := func(kind ItemKind) int {
		for _, s := range w.ItemKinds[kind].Satisfies {
			if s.Attribute == "hunger" {
				return s.Immediate + s.DwellAmount*s.DwellTotalTicks
			}
		}
		return 0
	}
	for _, kind := range slices.Sorted(maps.Keys(a.Inventory)) {
		def := w.ItemKinds[kind]
		switch {
		case def == nil || a.Inventory[kind] <= 0:
		case def.WearMinutes > 0 || def.HasCapability(CapabilityWarms):
			out = append(out, ActorInventoryRow{ItemKind: string(kind), Quantity: 1})
		case eases(kind) > 0 && !def.EatHereOnly() && !def.HasCapability("service"):
			food = append(food, kind)
		}
	}
	slices.SortStableFunc(food, func(x, y ItemKind) int { return cmp.Compare(eases(y), eases(x)) })
	for left := nights * travelNightMeals; left > 0 && len(food) > 0; food = food[1:] {
		qty := min(left, a.Inventory[food[0]])
		out = append(out, ActorInventoryRow{ItemKind: string(food[0]), Quantity: qty})
		left -= qty
	}
	return out
}

// TravelChosen is the answer to the tool travel.
type TravelChosen struct {
	Village string
	Nights  int
	Road    string // "Beverly road"
	AtSign  bool   // he stands there already
	// Announced: what he said was heard. SayRefused is why not.
	Announced  bool
	SayRefused string
}

// ChooseTravel is the tool travel: he sets out for the sign. say is what he says before he goes,
// or "".
func ChooseTravel(id ActorID, village string, nights int, say string, hasNewNews bool, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.Actors[id]
		if a == nil {
			return nil, ErrActorNotFound
		}
		if p := w.travelPlan(a); p != nil {
			return nil, TerminalNoOpError{Msg: fmt.Sprintf("you are already on your way to %s; nothing more to do here.", p.Village)}
		}
		offers := w.travelOffers(a, now)
		if len(offers) == 0 {
			why := cmp.Or(w.keptFromTravel(a, now), "this is not a day for a journey")
			return nil, ModelFacingError{Msg: fmt.Sprintf("you cannot set out for another village now: %s.", why)}
		}
		i := slices.IndexFunc(offers, func(o TravelOffer) bool { return NamesVillage(village, o.Village) })
		if i < 0 {
			names := make([]string, len(offers))
			for i, o := range offers {
				names[i] = o.Village
			}
			return nil, ModelFacingError{Msg: fmt.Sprintf("no road that you can take leads to %q. You can go to %s.", village, strings.Join(names, " or to "))}
		}
		to := offers[i]
		if nights < 1 || nights > to.MaxNights {
			return nil, ModelFacingError{Msg: fmt.Sprintf("you can stay in %s for 1 to %d nights with the coins that you have.", to.Village, to.MaxNights)}
		}
		sign := w.SignTo(to.VillageID, a.Pos)
		if sign == nil {
			return nil, ErrNoRoadSign
		}
		out := TravelChosen{Village: to.Village, Nights: nights, Road: sign.DisplayName}
		plan := TravelPlan{VillageID: to.VillageID, Village: to.Village, Sign: sign.ID, Nights: nights}
		if a.MoveIntent == nil && say != "" { // nobody speaks while he walks
			out.Announced, out.SayRefused = SpeakAlongside(w, id, say, "", hasNewNews, now, "chose to travel")
		}
		if a.MoveIntent == nil && standsAtSign(a, sign) {
			plan.AtSign, out.AtSign = now, true
		} else if err := w.walkToSign(a, sign, now); err != nil {
			return nil, err
		} else if a.MoveIntent == nil {
			plan.AtSign, out.AtSign = now, true
		} else {
			plan.Walk = a.MoveIntent.AttemptID
		}
		a.TravelPlan = &plan
		log.Printf("sim/travel: %s (%s) sets out for %s, %d nights", a.DisplayName, a.ID, to.Village, nights)
		return out, nil
	}}
}

// TravelThoughtWarrantReason wakes a villager with the thought that he could go to another
// village.
type TravelThoughtWarrantReason struct{}

func (TravelThoughtWarrantReason) isWarrantReason()           {}
func (TravelThoughtWarrantReason) Kind() WarrantKind          { return WarrantKindTravelThought }
func (TravelThoughtWarrantReason) DedupDiscriminator() uint64 { return 0 }

// wakeWithTravel gives each villager who could go today the thought of it, once, with a turn of
// its own. A hand without work can be without a turn all day while no player is in the village
// (eco_mode.go), and would never go. A restart of the engine can bring the thought a second time.
func (w *World) wakeWithTravel(now time.Time) {
	if len(w.KnownVillages) == 0 {
		return
	}
	date := w.villageDate(now)
	for _, a := range w.Actors {
		if !a.ThoughtOfTravel.IsZero() && w.villageDate(a.ThoughtOfTravel) == date || a.MoveIntent != nil || a.CurrentHuddleID != "" || a.WarrantedSince != nil || a.TickInFlight ||
			a.State == StateResting || !quietLongerThan(w, a, now, travelThoughtQuiet) || len(w.couldTravelTo(a, now)) == 0 {
			continue
		}
		if tryStampWarrant(w, a, WarrantMeta{TriggerActorID: a.ID, Reason: TravelThoughtWarrantReason{}, OccurredAt: now}, now) {
			a.ThoughtOfTravel = now
		}
	}
}

// walkToSign sends him to a sign. That he walks there already, or stands there, is no error.
func (w *World) walkToSign(a *Actor, sign *VillageObject, now time.Time) error {
	_, err := moveToObjectLabeled(a.ID, sign.ID, WithDefiniteArticle(sign.DisplayName), now).Fn(w)
	var there TerminalNoOpError
	if errors.As(err, &there) {
		return nil
	}
	return err
}

// RegisterTravel notes when somebody with a plan comes to the sign. Call it before the world
// runs. The journey itself begins at the next tick of the roads (beginPlannedJourneys), because
// whoever moves him still has him in hand.
func RegisterTravel(w *World) {
	w.Subscribe(SubscriberFunc(func(w *World, evt Event) {
		e, ok := evt.(*ActorArrived)
		if !ok {
			return
		}
		a := w.Actors[e.ActorID]
		if a == nil || a.TravelPlan == nil || !a.TravelPlan.AtSign.IsZero() || a.TravelPlan.Walk != e.MovementAttemptID {
			return
		}
		plan := *a.TravelPlan
		plan.AtSign = e.At
		a.TravelPlan = &plan
	}))
}

// beginPlannedJourneys begins the journey of each villager who has come to the sign for it, or
// turns him back. The ticker of the roads calls it, after everybody there has read the signs.
func (w *World) beginPlannedJourneys(now time.Time) {
	for _, id := range slices.Sorted(maps.Keys(w.Actors)) { // a journey takes him out of the map
		a := w.Actors[id]
		if a.TravelPlan == nil {
			continue
		}
		p := w.travelPlan(a)
		if p == nil {
			a.TravelPlan = nil // he has given it up
			continue
		}
		if p.AtSign.IsZero() {
			continue
		}
		// What must be true when he leaves. The day of the thought and the two hours before dusk
		// were for the choice.
		why := cmp.Or(w.travelHour(now, 0), w.keptFromTravel(a, now))
		switch {
		case why != "":
		case w.staysAtHisPost(a):
			why = "nobody else is there to do your work here"
		case a.Coins < p.Nights*travelNightCoins:
			why = "you have not enough coins left for it"
		}
		if why == "" {
			// A keeper's bread is on the shelf of his shop (LLM-1656), and he took some.
			pack, drawn := travelPack(w, withShelf(w, a), p.Nights), map[ItemKind]int{}
			for _, row := range pack {
				drawn[ItemKind(row.ItemKind)] = drawStored(w, a, ItemKind(row.ItemKind), row.Quantity)
			}
			_, err := StartJourney(a.ID, p.VillageID, p.Nights, travelPurse(a, p.Nights), pack, now).Fn(w)
			if err != nil { // he does not go after all
				for kind, n := range drawn {
					if n > 0 {
						shelve(a, storeOf(w, a), kind, n)
					}
				}
			}
			switch {
			case err == nil:
				a.TravelPlan = nil
				continue
			case errors.Is(err, ErrNoTerms) && now.Sub(p.AtSign) < travelWaitsAtSign:
				continue
			case errors.Is(err, ErrNoTerms), errors.Is(err, ErrRoadImpassable), errors.Is(err, ErrNoRoadSign), errors.Is(err, ErrNoRoadYet):
				why = "the road could not be passed"
			default:
				log.Printf("sim/travel: %s cannot begin the journey to %s: %v", a.DisplayName, p.Village, err)
				why = "it could not be today"
			}
		}
		w.turnBack(a, fmt.Sprintf("You meant to go to %s, but at the signpost you turned back: %s.", p.Village, why), now)
	}
}

// turnBack ends a journey that did not come about. He is told, and does not think of one again
// on this day: else he would walk to the sign all day. A restart of the engine forgets that, and
// then he can walk there once more.
func (w *World) turnBack(a *Actor, told string, now time.Time) {
	a.TravelPlan, a.TurnedBackOn = nil, w.villageDate(now)
	log.Printf("sim/travel: %s (%s) turns back. %s", a.DisplayName, a.ID, told)
	RecordChangeNotice(w, a, JourneyOffChange{Text: told}, now)
}

// JourneyOffChange is what a villager reads whose journey did not come about.
type JourneyOffChange struct {
	Text string `json:"text"`
}

func (JourneyOffChange) isNoticeData()    {}
func (JourneyOffChange) Kind() NoticeKind { return NoticeKindJourneyOff }
func (c JourneyOffChange) Line() string   { return c.Text }
