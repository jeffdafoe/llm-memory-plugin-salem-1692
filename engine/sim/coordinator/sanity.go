package coordinator

import (
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// sanity.go — is a village in a state in which people may travel to it and from it? The
// definition will grow: a new check is one new entry in sanityChecks, with a test in
// TestSanityChecks. If it needs something new from the village, that is a new field of
// wire.Report.
//
// A check is for a state in which a journey could go wrong. A village that is only dull,
// because its model budget is used up, is sane.

// How many failures in a row are too many. The engine's alarms have the same numbers
// (httpapi/alarms.go): one can happen, and is no reason to shut the roads.
const (
	tooManyFailedSaves   = 3 // the engine saves each minute
	tooManyWorldTimeouts = 2
)

// A sanityCheck returns why the village is not sane, in words for its owner, or "". It
// runs under the hub's lock. A field that the village did not send is nil, and is no
// reason unless the check says so.
type sanityCheck struct {
	name string // for wire.Refusal
	why  func(h *hub, v *village, r wire.Report) string
	// asker: a village that asks to join is looked at too (requests.go). It has no row yet, so
	// v is nil then.
	asker bool
	// linked: only a connected village is looked at. At a login it would keep a village out for
	// something that is only looked at while it is connected.
	linked bool
}

// The first one that finds something is the reason that the owner reads.
var sanityChecks = []sanityCheck{
	{name: wire.NameTaken, why: func(h *hub, v *village, r wire.Report) string {
		// With all invited villages, not only those that are connected. Or two of one
		// name could take turns.
		for _, other := range h.villages {
			if other != v && villagename.Key(other.Name) == villagename.Key(r.Name) {
				return fmt.Sprintf("this village is called %s, and another village has that name. Its owner must choose another one", other.Name)
			}
		}
		return ""
	}},
	{name: wire.AnotherName, why: func(_ *hub, v *village, r wire.Report) string {
		if r.Name != v.Name {
			return "this village was invited as " + v.Name + ", and has another name"
		}
		return ""
	}},
	{name: wire.Restored, why: (*hub).wentBack}, // before the next one, which holds for a minute after each start
	{name: wire.CannotSave, asker: true, why: func(_ *hub, _ *village, r wire.Report) string {
		switch {
		case r.FailedSaves != nil && *r.FailedSaves >= tooManyFailedSaves:
			return "the village cannot save: its last saves failed"
		case r.Saved != nil && !*r.Saved:
			return "the village has not saved since it started"
		}
		return ""
	}},
	{name: wire.WorldStopped, asker: true, why: func(_ *hub, _ *village, r wire.Report) string {
		switch {
		case r.WorldTimeouts != nil && *r.WorldTimeouts >= tooManyWorldTimeouts:
			return "the world of the village does not answer"
		case r.StoppedTickers != nil && *r.StoppedTickers > 0:
			return "a part of the village's world stands still"
		}
		return ""
	}},
	{name: wire.Unreachable, linked: true, why: func(_ *hub, v *village, _ wire.Report) string { return v.reach.shut }},  // reach.go
	{name: wire.MakesCoins, linked: true, why: func(h *hub, v *village, _ wire.Report) string { return h.madeCoins(v) }}, // balance.go
}

// insaneAsker is insane for a village that asks to join.
func (h *hub) insaneAsker(r wire.Report) *wire.Refusal {
	for _, check := range sanityChecks {
		if !check.asker {
			continue
		}
		if why := check.why(h, nil, r); why != "" {
			return &wire.Refusal{Refused: check.name, Message: why}
		}
	}
	return nil
}

// insane is the first reason why a village is not sane, or nil.
func (h *hub) insane(v *village, r wire.Report) *wire.Refusal {
	for _, check := range sanityChecks {
		if check.linked && v.link == nil {
			continue
		}
		if why := check.why(h, v, r); why != "" {
			return &wire.Refusal{Refused: check.name, Message: why}
		}
	}
	return nil
}
