package sim

import (
	"cmp"
	"fmt"
	"log"
	"maps"
	"time"
)

// guest_fog.go — LLM-1638: how a guest is called home. Decided by Jeff, 2026-12-29: "the fog, go
// with the quiet one".
//
// A strange fog comes in, and he hears his name in it, in a voice that he knows from home. It gets
// thicker for fogTime. When it closes he sees nothing, and when it lifts he stands at the road at
// home with all that he had. Until then he does what he likes, and can still go home by the sign.
//
// It is for everybody who is called: by his home, because a village leaves its coordinator, by an
// operator or by the player himself; and by the host, because his mind is silent (noteGuestMind),
// because he stays on (endLongStays), or because the host leaves its coordinator. Who goes by himself
// goes by the sign.
//
// It is quiet: only he sees and hears it, so for all others he leaves as always, and no talk of
// witchcraft comes of it. A villager reads it in his scene (perception/guest_scene.go) and has one
// line about it at home. A player gets GuestCalled when it begins and GuestWentHome at the end.
//
// The rules of a journey do not change: the host takes him out and saves, and only then his home has
// him. When there is no word from there, the fog simply lasts longer.

// fogTime is how long the fog takes to close.
const fogTime = 5 * time.Minute

// GuestFog is the fog that comes for a guest. In memory only. After a new start of the host whoever
// called him calls again: his home, or the host that leaves its coordinator or whose rule it was. Only
// an operator of the host has to do it himself.
type GuestFog struct{ Began, Closes time.Time }

// GuestGone is a player whose visit is over: where his page must go.
type GuestGone struct {
	Village string
	// Address is where that is played, as it was at the end of the visit, or "". Another coordinator
	// could say something else of it later.
	Address string
	At      time.Time
}

// goneRemembered is how long a page that has missed the end of a visit is told where he is.
const goneRemembered = time.Hour

// GuestCalled is for the page of this player alone: the fog begins.
type GuestCalled struct {
	EventBase
	ActorID          ActorID
	Login            string
	Fog              GuestFog
	Village, Address string // where he lives. Address is "" when it is not known
}

func (GuestCalled) isSimEvent() {}

// GuestWentHome is for the page of this player alone: he is on his way home now, and it must go
// there. Not for one who has gone home by the sign: his page has asked for that itself.
type GuestWentHome struct {
	EventBase
	ActorID          ActorID
	Login            string
	Village, Address string
}

func (GuestWentHome) isSimEvent() {}

// callHome lets the fog come for a guest who is here. Called a second time, it changes nothing.
func (w *World) callHome(a *Actor, now time.Time) {
	j, key := w.journeysNow(now), a.guestKey()
	if _, going := j.leaving[key]; going {
		return
	}
	fog := GuestFog{Began: now.UTC(), Closes: now.Add(fogTime).UTC()}
	j.leaving[key], j.fogs[a.ID] = now.Add(fogTime), fog
	log.Printf("sim/journey: %s is called home", a.DisplayName)
	if a.GuestIsPlayer() {
		w.emit(&GuestCalled{ActorID: a.ID, Login: a.LoginUsername, Fog: fog, Village: a.Guest.VillageName, Address: w.VillageAddress(a.Guest.VillageID)})
		return
	}
	// He gets a turn for it, or he would go without a word. Who sleeps is not woken.
	delete(a.StaleWake, WarrantKindGuestPace)
	tryStampWarrant(w, a, WarrantMeta{TriggerActorID: a.ID, Reason: GuestPaceWarrantReason{}, OccurredAt: now}, now)
}

// inTheFog reports whether a guest goes home by the fog in this moment. One who is held is in it too:
// there is nothing around him.
func (w *World) inTheFog(a *Actor, now time.Time) bool {
	fog, called := w.journeys.fogs[a.ID]
	return a.isAway(AwayHeld) || called && !now.Before(fog.Closes)
}

// forgetGone drops the pages that will not ask any more, and the fogs of which every home knows.
func (w *World) forgetGone(now time.Time) {
	maps.DeleteFunc(w.journeys.gone, func(_ string, g GuestGone) bool { return now.Sub(g.At) >= goneRemembered })
	maps.DeleteFunc(w.journeys.inFog, func(key tripKey, _ bool) bool {
		a := w.guestOn(key)
		return a == nil || a.isAway(AwayLeft) && a.Away.Settled
	})
}

// tellOfFog tells one of our villagers who is home again how he came here. there: he had come to the
// other village. Else he was still on the way.
func (w *World) tellOfFog(a *Actor, village string, there bool, now time.Time) {
	if isAgentNPC(a) {
		RecordChangeNotice(w, a, JourneyFogChange{Village: cmp.Or(village, "the other village"), There: there}, now)
	}
}

// JourneyFogChange is what a villager reads who was called home from another village.
type JourneyFogChange struct {
	Village string `json:"village"`
	There   bool   `json:"there"`
}

func (JourneyFogChange) isNoticeData()    {}
func (JourneyFogChange) Kind() NoticeKind { return NoticeKindJourneyFog }

func (c JourneyFogChange) Line() string {
	const voice = "and somebody called your name in it, in a voice that you knew from home"
	if !c.There {
		return fmt.Sprintf("You had set out for %s when a strange fog came down on the road, %s. When it lifted, you stood here again.", c.Village, voice)
	}
	return fmt.Sprintf("In %s a strange fog came in around you, %s. When it lifted, you stood at the road here, with your things about you. Nobody there had seen it but you, and in these times one keeps such a thing to oneself.", c.Village, voice)
}
