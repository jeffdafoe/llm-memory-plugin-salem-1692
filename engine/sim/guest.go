package sim

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// guest.go — LLM-1544: a person from another village who is visiting this one.
//
// Every village starts with the same people, so both Salem and Beverly have a John Ellis.
// In a trial with a real model, bare names mixed the two villages in 38 of 60 answers, and
// full names in none. So a guest has his village in his name, always and not only when a
// namesake is about: "John Ellis of Beverly".
//
// A guest is an ordinary person here. He is in World.Actors with a row of his own in the
// database, he eats, trades and talks, and people keep a relationship with him. Two things
// tell him apart: Actor.Guest, and what the engine does not count him for, because he
// takes his purse home and has his duties there (FromElsewhere).
//
// DisplayName is the full name, everywhere: in the world, in the snapshot, in the database.
// The engine compares names as keys, and it must be able to do so without asking who
// reads. Only what a guest himself reads and says is translated, at the edge:
// guest_names.go.
//
// Who calls GuestArrives and GuestLeaves, and when, is journey_host.go.

// MaxGuestNameLen is the most characters that the name of a guest may have, without his
// village. With " of " and the longest village name it fits the column display_name.
const MaxGuestNameLen = 40

var (
	// ErrGuestHere: a guest who is in the village cannot come in a second time.
	ErrGuestHere = errors.New("this guest is in the village already")
	// ErrNotAGuest: the person of this id lives here, or nobody has it.
	ErrNotAGuest = errors.New("nobody of this id is a guest from another village")
	// ErrGuestNotEditable: his village decides who he is. It is an ErrActorNotFound for the
	// editor's routes, which find only the people of this village.
	ErrGuestNotEditable = fmt.Errorf("%w: a guest from another village cannot be changed here", ErrActorNotFound)
	// ErrLoginTaken: somebody who is here has this login. Two would stop every save.
	ErrLoginTaken = errors.New("somebody in the village has this login already")
	// ErrBadGuest: his village sent something that cannot be a person.
	ErrBadGuest = errors.New("not a guest that can come in")
)

// GuestMark says where a guest is from. It is on Actor and on ActorSnapshot, and nil for
// everybody who lives here. It is never changed, only replaced, so copies may share it.
type GuestMark struct {
	VillageID   string  // the id of his village (Settings.VillageID there)
	VillageName string  // and its name, as in his own DisplayName
	HomeActorID ActorID // his id at home. Here he has another one, see GuestActorID
	Trip        string  // the id that his village gave to this journey; after it the last one

	// Visit is this stay: since when, until when (guest_visit.go). GuestArrives sets it, and
	// does not read what is in the arrival.
	Visit GuestVisit
}

// GuestActorID is the id that a person of another village has here. It cannot be his id at
// home: every install has the same people with the same ids, so that one belongs to our own
// John Ellis. It is computed from the two ids (a UUID of version 5, RFC 9562) and is the
// same at each visit, which is why people here remember him.
func GuestActorID(villageID string, home ActorID) (ActorID, error) {
	village, err := ParseVillageID(villageID)
	if err != nil {
		return "", err
	}
	// ParseVillageID let only the digits of a UUID through, so this cannot fail.
	namespace, err := hex.DecodeString(strings.ReplaceAll(village, "-", ""))
	if err != nil {
		return "", err
	}
	sum := sha1.Sum(append(namespace, strings.ToLower(string(home))...))
	id := sum[:16]
	id[6] = id[6]&0x0f | 0x50 // the version, 5
	id[8] = id[8]&0x3f | 0x80 // the variant of the RFC
	return ActorID(fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])), nil
}

// guestName is the name of a person of another village, "John Ellis of Beverly".
func guestName(name, village string) string { return name + ofVillage + village }

const ofVillage = " of "

// hasWordOf reports whether a name has the word "of" in it, or something that looks like
// it: "OF", "0f", "óf". Then somebody who lives here could pass for a guest.
func hasWordOf(name string) bool {
	return slices.Contains(nameLookWords(name), "of")
}

// FromElsewhere reports whether this person does not live here: an invented traveler, or a
// guest from another village. It is the question for whatever counts, taxes or calls the
// people of the village. VisitorState alone is the question for what only an invented
// traveler has: an errand, a spending limit, a day of departure.
//
// Which question each place asks, and why, is in the table on LLM-1544.
func (a *Actor) FromElsewhere() bool { return a.VisitorState != nil || a.Guest != nil }

// FromElsewhere is Actor.FromElsewhere on the snapshot.
func (s *ActorSnapshot) FromElsewhere() bool { return s.VisitorState != nil || s.Guest != nil }

// GuestIsPlayer reports whether this is a guest whom a player leads (LLM-1552), and not a
// villager with his mind at home. Nobody wakes a player or thinks for him. False for
// everybody who lives here.
func (a *Actor) GuestIsPlayer() bool { return a != nil && a.Guest != nil && a.Kind == KindPC }

// GuestIsPlayer is Actor.GuestIsPlayer on the snapshot.
func (s *ActorSnapshot) GuestIsPlayer() bool { return s != nil && s.Guest != nil && s.Kind == KindPC }

// GuestIsVillager reports whether this is a guest with a mind of his own, which is at home.
func (a *Actor) GuestIsVillager() bool { return a != nil && a.Guest != nil && !a.GuestIsPlayer() }

// GuestIsVillager is Actor.GuestIsVillager on the snapshot.
func (s *ActorSnapshot) GuestIsVillager() bool {
	return s != nil && s.Guest != nil && !s.GuestIsPlayer()
}

// BareName is his name without the village: "John Ellis" for "John Ellis of Beverly". For
// everybody who lives here it is his name.
func (a *Actor) BareName() string { return a.Guest.bareName(a.DisplayName) }

// BareName is Actor.BareName on the snapshot.
func (s *ActorSnapshot) BareName() string { return s.Guest.bareName(s.DisplayName) }

// BareName is Actor.BareName for somebody who is not here.
func (p AwayPerson) BareName() string { return p.Guest.bareName(p.DisplayName) }

// bareName takes the village off a name. A nil mark is somebody who lives here (Go allows
// a method call on a nil pointer).
func (g *GuestMark) bareName(name string) string {
	if g == nil {
		return name
	}
	return strings.TrimSuffix(name, ofVillage+g.VillageName)
}

// knowsGuests reports whether a guest is in the village, or has been and is still known
// (his row is there). Until then nobody has a namesake, and every answer of the tools is
// the one from before LLM-1544.
func knowsGuests(w *World) bool {
	for _, a := range w.everybody() {
		if a != nil && a.Guest != nil {
			return true
		}
	}
	return false
}

// GuestArrival is a person of another village who comes in.
type GuestArrival struct {
	Mark   GuestMark
	Name   string // as at home, without the village
	Sprite SpriteID
	Coins  int
	Pack   []AwayGoods
	Nights int    // how many nights he means to stay, 1 to MaxGuestNights; 0 is one
	Shop   string // the name of his shop at home, or "". A strange one is left out
	Login  string // his login at home, for a player. "" is a villager
}

// loginShape is what a login of llm-memory looks like. It has no "@", so the login of a guest
// (guestLogin) cannot be that of somebody who lives here.
var loginShape = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,30}$`)

// guestLogin is the login of a player of another village in this one, "jeff@salem". The
// coordinator lets no two villages have names with the same letters.
func guestLogin(login, village string) string { return login + "@" + villagename.Key(village) }

// IsGuestLogin reports whether a login can only be that of a guest.
func IsGuestLogin(login string) bool { return strings.Contains(login, "@") }

// check returns the arrival in the usual spelling, or what is wrong with it. What another
// village sends is not trusted: its name and its people's names go into prompts.
func (in GuestArrival) check(w *World) (GuestArrival, error) {
	bad := func(format string, args ...any) (GuestArrival, error) {
		return in, fmt.Errorf("%w: "+format, append([]any{ErrBadGuest}, args...)...)
	}
	village, err := ParseVillageName(in.Mark.VillageName)
	if err != nil {
		return bad("%v", err)
	}
	in.Mark.VillageName = village
	if strings.EqualFold(village, VillageNameOr(w.Settings.VillageName)) {
		return bad("his village has the name of this one")
	}
	if in.Mark.VillageID, err = ParseVillageID(in.Mark.VillageID); err != nil {
		return bad("%v", err)
	}
	if in.Mark.VillageID == w.Settings.VillageID {
		return bad("he is from this village")
	}
	// The two ids are UUIDs of his village. ParseVillageID has the rule for their shape.
	home, err := ParseVillageID(string(in.Mark.HomeActorID))
	if err != nil {
		return bad("his id at home: %v", err)
	}
	in.Mark.HomeActorID = ActorID(home)
	if in.Mark.Trip, err = ParseVillageID(in.Mark.Trip); err == nil && in.Mark.Trip == neverHere {
		err = errors.New("no trip")
	}
	if err != nil {
		return bad("the id of the trip: %v", err)
	}
	in.Name = strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(in.Name) > MaxGuestNameLen || !playerNameSpelled(in.Name) || hasWordOf(in.Name) {
		return bad("his name %.60q", in.Name)
	}
	// The columns hold no more, as in BringBack.
	if in.Coins < 0 || in.Coins > math.MaxInt32 {
		return bad("%d coins", in.Coins)
	}
	if in.Nights == 0 {
		in.Nights = 1
	}
	if in.Nights < 1 || in.Nights > MaxGuestNights {
		return bad("%d nights", in.Nights)
	}
	in.Shop = guestShopName(in.Shop)
	if in.Login != "" && !loginShape.MatchString(in.Login) {
		return bad("his login %.60q", in.Login)
	}
	seen := map[ItemKind]bool{}
	for _, g := range in.Pack {
		if w.ItemKinds[g.Kind] == nil || g.Qty <= 0 || g.Qty > math.MaxInt16 || seen[g.Kind] {
			return bad("%d of %.60q in his pack", g.Qty, g.Kind)
		}
		seen[g.Kind] = true
	}
	return in, nil
}

// hasRoomForName reports what in this village stands against a guest who has passed check: a
// name or a login that somebody else has. The database would refuse every save with both.
func (in GuestArrival) hasRoomForName(w *World, id ActorID) error {
	name, login := guestName(in.Name, in.Mark.VillageName), ""
	if in.Login != "" {
		login = guestLogin(in.Login, in.Mark.VillageName)
	}
	for other, p := range w.everybody() {
		switch {
		case other == id || p == nil:
		case ActorIsDriven(p) && p.DisplayName == name:
			return ErrDisplayNameTaken
		case login != "" && p.LoginUsername == login && !loginIsFree(p, in):
			return ErrLoginTaken
		}
	}
	return nil
}

// loginIsFree reports whether a guest who has gone home gives his login to a new one: it is the
// character that this player had before at home. The column takes each login once.
func loginIsFree(was *Actor, in GuestArrival) bool {
	return was.isAway(AwayLeft) && was.Guest != nil && was.Guest.VillageID == in.Mark.VillageID
}

// GuestArrives puts a person of another village into this one, at the sign for his village
// or on a road at the edge of the map. Somebody who was here before is the same person again: his row was kept with
// Away.Status AwayLeft, and with it what people here remember of him.
//
// He has no agent (LLMAgent is ""), and that keeps him out of the memory of our own man of
// the same name: MemoryPartition gives a guest no memory, the nightly push reads only
// people with an agent, and editableNPC lets no operator give him one. His mind is at home
// (LLM-1549). For the engine he is driven all the same (ActorIsDriven).
func GuestArrives(in GuestArrival, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		in, err := in.check(w)
		if err != nil {
			return nil, err
		}
		id, err := GuestActorID(in.Mark.VillageID, in.Mark.HomeActorID)
		if err != nil {
			return nil, err
		}
		if w.Actors[id] != nil {
			return nil, ErrGuestHere
		}
		a := w.AwayActors[id]
		if a != nil && (a.Guest == nil || a.Away == nil || a.Away.Status != AwayLeft) {
			return nil, ErrNotAGuest
		}
		w.nameElsewhereIsFree(guestName(in.Name, in.Mark.VillageName), id) // hearsay gives way
		if err := in.hasRoomForName(w, id); err != nil {
			return nil, err
		}
		name := guestName(in.Name, in.Mark.VillageName)
		login, kind := "", KindNPCShared
		if in.Login != "" {
			login, kind = guestLogin(in.Login, in.Mark.VillageName), KindPC
			for other, p := range w.AwayActors {
				if other != id && p.LoginUsername == login {
					p.LoginUsername, p.Kind = "", KindNPCShared // loginIsFree
				}
			}
		}

		in.Mark.Visit = GuestVisit{Since: now.UTC().Truncate(time.Microsecond), Shop: in.Shop, Count: 1}
		if kind != KindPC { // a player goes home when he likes
			in.Mark.Visit.LeavesOn = guestLeavesOn(w, now, in.Nights)
		}
		if a != nil && !a.Guest.NeverHere() {
			in.Mark.Visit.Count = max(a.Guest.Visit.Count, 1) + 1
		}
		if a == nil {
			a = &Actor{ID: id, Facing: "south", Needs: seedVisitorNeeds()}
		}
		if a.DisplayName != "" && a.DisplayName != name {
			w.forgetName(id, a.DisplayName) // he was known by another one
		}
		delete(w.AwayActors, id)
		a.Away = nil
		a.Guest, a.DisplayName, a.SpriteID, a.LLMAgent = &in.Mark, name, in.Sprite, ""
		a.Kind, a.LoginUsername, a.GuestSession = kind, login, ""
		a.Wearing, a.LanternLitUntil, a.LanternCandleLeft = nil, time.Time{}, 0 // of his last visit
		if kind != KindPC {
			a.setVisit(VillageVisit{Trip: in.Mark.Trip, VillageID: in.Mark.VillageID, VillageName: in.Mark.VillageName, Began: in.Mark.Visit.Since})
		}
		clearStateOfBeingHere(a)
		fillMissingNeeds(a)
		a.Coins, a.Inventory = in.Coins, map[ItemKind]int{}
		a.ToolWear, a.GarmentWear, a.WornSpares, a.BoughtFrom = nil, nil, nil, nil
		for _, g := range in.Pack {
			a.putBack(g.Kind, g.Qty, g.Worn, g.Bought)
		}
		comeInByTheRoad(w, a, in.Mark.VillageID, now)
		log.Printf("sim/guest: %s (%s) comes in with %d coins and %d kinds of goods", name, id, in.Coins, len(in.Pack))
		return id, nil
	}}
}

// GuestLeaves takes a guest out of the village, also one who is held. His row stays
// (AwayLeft), so that people remember him. Purse and pack are in the away record: they are his, and he has them
// with him. His open orders and jobs are closed first, so what they give back goes home
// with him.
func GuestLeaves(id ActorID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.hereOrHeld(id)
		if a == nil || a.Guest == nil {
			return nil, ErrNotAGuest
		}
		ended := now
		if a.isAway(AwayHeld) {
			ended = a.Away.Since // since then he has heard nothing
			// Into the village for this one command, so that he leaves as everybody does and
			// whoever has an order or a job with him gets what is due.
			delete(w.AwayActors, id)
			a.Away = nil
			w.Actors[id] = a
			w.outdoorActors[id] = struct{}{}
		}
		closeGuestBusiness(w, a, now)
		takeOutOfTheVillage(w, a, now)
		a.Away = packUp(a, a.Coins, maps.Clone(a.Inventory), now)
		a.Away.Status = AwayLeft
		a.GuestSession = ""
		a.endVisit(a.Guest.Trip, ended)
		w.AwayActors[id] = a
		log.Printf("sim/guest: %s (%s) goes home", a.DisplayName, id)
		return w.awayPerson(a), nil
	}}
}

// logNamesLikeGuests writes to the log who has a name that only a guest should have. New
// players cannot take one (checkNewPlayerName). For somebody who has it from before, this
// only says so: nobody is renamed, and the start goes on.
func (w *World) logNamesLikeGuests() {
	for _, name := range namesLikeGuests(w) {
		log.Printf("sim/guest: %q lives here and has the word \"of\" in the name, like a guest from another village", name)
	}
}

func namesLikeGuests(w *World) []string {
	var names []string
	for _, a := range w.everybody() {
		if a != nil && !a.FromElsewhere() && ActorIsDriven(a) && hasWordOf(a.DisplayName) {
			names = append(names, a.DisplayName)
		}
	}
	slices.Sort(names)
	return names
}
