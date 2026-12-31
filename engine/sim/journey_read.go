package sim

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// journey_read.go — LLM-1638: a message of a journey as it comes from the road. Another village,
// or the coordinator, can put anything into it, up to half a megabyte. Some of it is kept: the
// terms of a village, and a guest who waits. So what no honest village sends is taken off here,
// before the world sees it, and in the goroutine of the link.

const (
	maxPackRead  = 1000 // kinds in a pack, with those that are not taken. A person has 60 at the most
	maxKindsRead = 2000 // kinds in the terms
	maxWordRead  = 200  // letters of an id, a kind or the name of a seller
)

// ReadJourney reads the body of a message of this kind. The error is for the log.
func ReadJourney(kind string, body []byte) (JourneyBody, error) {
	var b JourneyBody
	if err := json.Unmarshal(body, &b); err != nil {
		return JourneyBody{}, fmt.Errorf("a %s that cannot be read", kind)
	}
	switch kind {
	case journeyAskTerms:
		return JourneyBody{}, nil
	case journeyTerms:
		terms := JourneyBody{MaxCoins: b.MaxCoins, MaxGoods: b.MaxGoods, Players: b.Players, VillageGoods: b.VillageGoods}
		for _, k := range b.Kinds[:min(len(b.Kinds), maxKindsRead)] {
			if len(k) <= maxWordRead {
				terms.Kinds = append(terms.Kinds, k)
			}
		}
		for _, k := range b.OwnKinds[:min(len(b.OwnKinds), maxKindsRead)] {
			if len(k) <= maxWordRead {
				terms.OwnKinds = append(terms.OwnKinds, k)
			}
		}
		return terms, nil
	}
	b.Kinds, b.OwnKinds = nil, nil
	var needs map[NeedKey]int // another map, because one keeps the room of what is taken out of it
	for _, n := range Needs {
		if v, ok := b.Needs[n.Key]; ok {
			if needs == nil {
				needs = map[NeedKey]int{}
			}
			needs[n.Key] = v
		}
	}
	b.Needs = needs
	if len(b.Layers) > maxLayersBytes {
		b.Layers = nil // he gets the plain look
	}
	b.Pack = readPack(b.Pack)
	if err := readLists(kind, &b); err != nil {
		return JourneyBody{}, err
	}
	for _, word := range []string{b.Trip, string(b.Person), b.Name, string(b.Look), b.Shop, b.Login, b.Ask, b.Reason, b.Day, b.Door} {
		if len(word) > 10*maxWordRead {
			return JourneyBody{}, fmt.Errorf("a %s with a word of %d letters", kind, len(word))
		}
	}
	return b, nil
}

// readPack cuts a pack. It is a clone, or the rest of a long list would stay in memory behind the
// part of it.
func readPack(pack []JourneyGoods) []JourneyGoods {
	pack = slices.Clone(pack[:min(len(pack), maxPackRead)])
	for i := range pack {
		g := &pack[i]
		if len(g.Kind) > maxWordRead {
			g.Kind = g.Kind[:maxWordRead] // no village has it, before and after
		}
		if len(g.Seller) > maxWordRead {
			g.Seller = ""
		}
		g.Of = g.Of.asRead()
		g.Worn = slices.Clone(g.Worn[:min(len(g.Worn), max(g.Qty, 0), maxWornCarried)])
	}
	return pack
}

// HearJourney works on a message from another village. The error is for the log: the message
// was no message. The engine calls ReadJourney itself, outside of the world.
func HearJourney(from, kind string, body []byte, now time.Time) Command {
	b, err := ReadJourney(kind, body)
	if err != nil {
		return Command{Fn: func(*World) (any, error) { return JourneyStep{}, err }}
	}
	return HearJourneyBody(from, kind, b, now)
}
