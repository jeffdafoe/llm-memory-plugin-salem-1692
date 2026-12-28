package sim

import (
	"context"
	"log"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// road_news.go — LLM-1545. What a person knows of the roads to other villages.
//
// He knows what a sign said, and when: he read it himself, or somebody told him. It is
// never about the road itself, which only the engine knows (village_neighbors.go). That
// there is a road to Beverly, and where it leaves the village, everybody knows without
// this, as everybody knows the buildings.
//
// It is in memory only, like the rumors (rumor.go) and "I found it shut" (observed_state.go).
// After a restart the constable knows it again at once, and the others hear it from him or
// see the sign.

// RoadNews is what somebody knows of the road to one village.
type RoadNews struct {
	Open bool
	AsOf time.Time // when the sign said so
	Told bool      // by somebody else; false when he read it himself
	// ChangedAt is when he learned that it is no longer as he knew it, or that the road is
	// impassable. Zero when nothing was ever new.
	ChangedAt time.Time
}

// RoadTickInterval is how often the signs are brought up to date and read by who is near.
// Somebody who walks by is within RoadSignReach for longer than that.
const RoadTickInterval = 10 * time.Second

// learnRoad takes in what the sign for a village said at asOf. Older news never replaces
// newer.
func (a *Actor) learnRoad(villageID string, open bool, asOf time.Time, told bool, now time.Time) {
	old, had := a.RoadNews[villageID]
	if had && !asOf.After(old.AsOf) {
		return
	}
	news := RoadNews{Open: open, AsOf: asOf, Told: told, ChangedAt: old.ChangedAt}
	if had && old.Open != open || !had && !open {
		news.ChangedAt = now
	}
	if a.RoadNews == nil {
		a.RoadNews = map[string]RoadNews{}
	}
	a.RoadNews[villageID] = news
}

// readRoadSigns lets everybody read the signs who is near one. The constable knows them
// all, as he knows what is broken in the village (perception/public_works.go).
func (w *World) readRoadSigns(now time.Time) {
	signs := w.roadSigns()
	if len(signs) == 0 {
		return
	}
	staleAfter := PCPresenceStaleAfter(w)
	for _, a := range w.Actors {
		if a.State == StateSleeping || !sightingSeen(a, now, staleAfter) {
			continue
		}
		knowsAll := ActorIsConstable(a)
		for _, sign := range signs {
			near := a.InsideStructureID == "" && a.Pos.Chebyshev(sign.Pos.Tile()) <= RoadSignReach
			if !near && !knowsAll {
				continue
			}
			for _, id := range sign.LeadsTo {
				a.learnRoad(id, w.KnownVillages[id].Open, now, false, now)
			}
		}
	}
}

// tellRoadNews gives the others in a conversation what the speaker knows of a road, when he
// speaks of its state. As with the rumors, what moves is what he knows and not his words:
// the engine cannot read them. But he must have said something about it.
func tellRoadNews(w *World, h *Huddle, speaker *Actor, text string, now time.Time) {
	if len(speaker.RoadNews) == 0 || !SpeaksOfPassing(text) {
		return
	}
	for id, news := range speaker.RoadNews {
		name := w.KnownVillages[id].Name
		if name == "" || !NamesVillage(text, name) {
			continue
		}
		for member := range h.Members {
			if a := w.Actors[member]; a != nil && a != speaker && !IsMagistrateActorID(member) {
				a.learnRoad(id, news.Open, news.AsOf, true, now)
			}
		}
	}
}

// NamesVillage reports whether a text has the name of a village in it as whole words, in
// capitals or not.
func NamesVillage(text, name string) bool {
	return name != "" && hasWords(strings.ToLower(text), strings.ToLower(name))
}

// passingWords are the words with which one speaks of a road that is open or not.
var passingWords = []string{
	"impassable", "passable", "open", "opened", "reopened", "closed", "shut", "blocked", "block", "barred", "clear",
	"cleared", "cut off", "through", "pass", "washed out", "flooded",
}

// SpeaksOfPassing reports whether a text says something about whether a road can be used.
func SpeaksOfPassing(text string) bool {
	text = strings.ToLower(text)
	return slices.ContainsFunc(passingWords, func(word string) bool { return hasWords(text, word) })
}

// hasWords reports whether text has the words with no letter directly before or after.
func hasWords(text, words string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], words)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(words)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !unicode.IsLetter(before) && !unicode.IsLetter(after) {
			return true
		}
		from = end
	}
}

// SettleRoads is one tick: the signs follow the coordinator's word, and people read them.
func SettleRoads(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		w.settleRoads(now)
		w.readRoadSigns(now)
		return nil, nil
	}}
}

// RunRoadTicker runs SettleRoads until ctx ends.
func RunRoadTicker(ctx context.Context, w *World) {
	ticker := time.NewTicker(RoadTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.beatTicker("roads")
			if _, err := w.SendContext(ctx, SettleRoads(time.Now())); err != nil && ctx.Err() == nil {
				log.Printf("sim/roads: tick failed: %v", err)
			}
		}
	}
}

func cloneRoadNews(in map[string]RoadNews) map[string]RoadNews { return maps.Clone(in) }
