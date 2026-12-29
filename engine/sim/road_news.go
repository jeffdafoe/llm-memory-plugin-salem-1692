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
// He knows how a road was at its sign, and when: he saw it himself, or somebody told him. It
// follows the road by five minutes (KnownVillage.Open in village_neighbors.go). That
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
	// Block is what lies on it there, "" when nothing does (road_blockage.go).
	Block RoadBlockKind
	// ChangedAt is when the sign began to say so (KnownVillage.ChangedAt). It is the time of
	// the change and not of his learning it: after a restart nobody knows anything, and an old
	// closure would be news again.
	ChangedAt time.Time
}

// RoadTickInterval is how often the signs are brought up to date and read by who is near.
// Somebody who walks by is within RoadSignReach for longer than that.
const RoadTickInterval = 10 * time.Second

// learnRoad takes in what the sign for a village said. Older news never replaces
// newer.
func (a *Actor) learnRoad(villageID string, news RoadNews) {
	if old, had := a.RoadNews[villageID]; had && !news.AsOf.After(old.AsOf) {
		return
	}
	if a.RoadNews == nil {
		a.RoadNews = map[string]RoadNews{}
	}
	a.RoadNews[villageID] = news
}

// forgetRoad takes the news of a road that is no more from everybody. If there is a road again
// some day, the old news would be told of it.
func (w *World) forgetRoad(villageID string) {
	for _, a := range w.everybody() {
		delete(a.RoadNews, villageID)
	}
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
				known := w.KnownVillages[id]
				if known.NoRoad {
					continue // there is nothing to tell of a road that is not there
				}
				a.learnRoad(id, RoadNews{Open: known.Open, AsOf: now, ChangedAt: known.ChangedAt, Block: w.BlockedRoads[sign.ID]})
			}
		}
	}
}

// tellRoadNews gives the others in a conversation what the speaker knows of a road, when he
// speaks of its state. As with the rumors, what moves is what he knows and not his words:
// the engine cannot read them. But he must have said something about it.
func tellRoadNews(w *World, h *Huddle, speaker *Actor, text string) {
	for id, news := range speaker.RoadNews {
		village := w.KnownVillages[id]
		if village.NoRoad || !saysHowTheRoadIs(text, village.Name) {
			continue
		}
		news.Told = true
		for member := range h.Members {
			if a := w.Actors[member]; a != nil && a != speaker && a.State != StateSleeping && !IsMagistrateActorID(member) {
				a.learnRoad(id, news)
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
	// what can lie on it (road_blockage.go)
	"washed away", "washout", "torn away", "snowed in", "snowed under", "snowdrift", "drift", "drifts", "mire", "mud",
	"grown over", "overgrown", "brambles",
}

// saysHowTheRoadIs reports whether one sentence of a text names a village and says something
// about whether a road can be used. The name itself does not count: a village can be called
// Clear Lake.
func saysHowTheRoadIs(text, name string) bool {
	if name == "" {
		return false
	}
	name = strings.ToLower(name)
	for _, sentence := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return strings.ContainsRune(".;!?\n", r) }) {
		if !hasWords(sentence, name) {
			continue
		}
		rest := sentence
		for at := wordsAt(rest, name); at >= 0; at = wordsAt(rest, name) {
			rest = rest[:at] + "|" + rest[at+len(name):]
		}
		if slices.ContainsFunc(passingWords, func(word string) bool { return hasWords(rest, word) }) {
			return true
		}
	}
	return false
}

// hasWords reports whether text has the words with no letter directly before or after.
func hasWords(text, words string) bool { return wordsAt(text, words) >= 0 }

// wordsAt is where hasWords finds them first, or -1.
func wordsAt(text, words string) int {
	for from := 0; ; {
		i := strings.Index(text[from:], words)
		if i < 0 {
			return -1
		}
		start, end := from+i, from+i+len(words)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !unicode.IsLetter(before) && !unicode.IsLetter(after) {
			return start
		}
		from = end
	}
}

// SettleRoads is one tick: the signs follow the coordinator's word, what lies on the roads
// follows the signs, and people see both.
func SettleRoads(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		w.settleRoads(now)
		w.settleRoadBlockages(now)
		w.readRoadSigns(now)
		w.beginPlannedJourneys(now)
		w.wakeWithTravel(now)
		// Also in a village that has lost its link for good: here somebody is missed.
		w.journeysNow(now)
		w.tendTravelers(now)
		w.tendHeldGuests(now)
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
