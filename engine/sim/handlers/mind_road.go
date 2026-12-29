package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// mind_road.go — LLM-1549: what goes over the road when a villager who is in another village
// thinks.
//
//	host (guest_mind.go)                 home (home_mind.go)
//	his scene, its tools  -- mind_call -->  + who he is and what he remembers
//	                                        his agent; recall and memorize run here
//	he does it here       <-- mind_answer --  the tools that he calls
//	what they said        -- mind_call -->  and so on
//	what the last said    -- mind_results -->  for his history
//
// So he is the same person with the same memory, his home pays, and the host is never sent his
// instructions, his memory or a key. What it gets is what he does. Not what he thinks: text
// that he wrote without a tool stays at home (MindAnswer.Thought).
//
// What he does can have something of his memory in it, and must: he speaks out of it. The host
// makes his scene, so it can make him talk, about whomever it likes. That is as when somebody
// asks a guest questions all day, and it is accepted (design, "Trust"). What limits it is how
// often he may think in a day (sim.TravelerThinks).
//
// Both sides treat the other as hostile. The walk table is on LLM-1549.

const (
	// MindBudget is how long the home may take for one call, with all that it does for it.
	MindBudget = 75 * time.Second
	// mindWait is how long the host waits for one answer. It is longer than MindBudget, so
	// the home is never still busy with a call that the host has given up.
	mindWait = 90 * time.Second
	// guestTurnLasts is how long one turn of a guest may take. Whoever is in the same talk
	// waits for it.
	guestTurnLasts = 3 * time.Minute
	// maxMemoryRounds is how often he may use only his memory in one call before he has to do
	// something. As DefaultMaxObservationRounds.
	maxMemoryRounds = 3
)

// The most that a home takes in one call, in bytes but for the last one. memory-api has its
// own limits (65536 units for ephemeral_context, 20 names of 100 units), and refuses the whole
// call over them. A scene of a crowded evening has about a quarter of these.
const (
	maxMindScene   = 60_000
	maxMindTools   = 150_000 // all of them together
	maxMindToolsN  = 80
	maxMindResults = 64 // and the most tools that he calls in one answer
	maxMindNear    = 8
	maxMindKnows   = 40_000 // as JSON. A village of forty people has about 6000
	maxKnowsN      = 200    // of each kind
	maxKnowsSays   = 400    // characters in one line
	maxNameUnits   = 100
)

// MindCall is the body of a mind_call and of a mind_results.
type MindCall struct {
	Trip string `json:"trip"`
	// Turn is a random id of one turn of his. All its calls have it.
	Turn string `json:"turn"`
	// Talk is the id of the conversation in the host, or "". It only groups his turns for the
	// operator of his home.
	Talk string `json:"talk,omitempty"`

	// What is new since the last call of this turn: what he reads, or what his tools said.
	// Exactly one of the two. The home has all that was before.
	Reads   string       `json:"reads,omitempty"`
	Results []MindResult `json:"results,omitempty"`

	Scene string     `json:"scene,omitempty"` // llm.Request.EphemeralContext
	Tools []MindTool `json:"tools,omitempty"`
	Near  []string   `json:"near,omitempty"` // llm.Request.NearbyPeople
	// Knows is what he has learned in the host's village. His recall answers from it, as it does
	// at home from what that village knows (LLM-1550). nil from an older host.
	Knows *MindKnows `json:"knows,omitempty"`
}

// MindKnows is perception.RecallFacts in the names that he knows.
type MindKnows struct {
	Dealings   []MindFact     `json:"dealings,omitempty"`
	People     []MindFact     `json:"people,omitempty"` // Person is his name
	Places     []MindFact     `json:"places,omitempty"`
	Bought     []MindPurchase `json:"bought,omitempty"`
	PlaceNames []string       `json:"place_names,omitempty"`
}

// MindFact is a line that recall can say, and what calls it up.
type MindFact struct {
	Says   string   `json:"says,omitempty"`
	Person string   `json:"person,omitempty"`
	Known  bool     `json:"known,omitempty"` // of People: they know each other
	Places []string `json:"places,omitempty"`
}

// MindPurchase is a perception.RecallPurchase.
type MindPurchase struct {
	Good    string   `json:"good"`
	Pronoun string   `json:"pronoun"`
	Of      string   `json:"of"`
	Names   []string `json:"names"`
}

// MindResult is what one of his tools said.
type MindResult struct {
	ID   string `json:"id"`
	Says string `json:"says"`
}

// MindTool is a tool that the host offers him.
type MindTool struct {
	Name   string          `json:"name"`
	About  string          `json:"about"`
	Schema json.RawMessage `json:"schema"`
}

// MindAnswer is the body of a mind_answer.
type MindAnswer struct {
	Trip string `json:"trip"`
	Turn string `json:"turn"`
	// Does is what he does: the tools that he calls, in this order. Not recall and memorize,
	// which his home has done already.
	Does []MindAct `json:"does,omitempty"`
	// Thought: he wrote something without a tool, so nobody has heard it. What it was stays at
	// home.
	Thought bool `json:"thought,omitempty"`
	// Problem is why there is no answer, one of the words below or a sim.MindRefusal.
	Problem string `json:"problem,omitempty"`
}

// MindAct is a call of a tool.
type MindAct struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Why a home has no answer, next to the words of sim.MindRefusal. They say nothing of the
// error itself, which can have a part of a note or an address in it.
const (
	mindTooBig   = "too_big"
	mindBad      = "bad_call"
	mindBusy     = "busy"
	mindTooSlow  = "too_slow"
	mindNoBudget = "no_budget"
	mindFailed   = "failed"
)

var (
	mindIDShape   = regexp.MustCompile(`^[A-Za-z0-9_.:|-]{1,200}$`)
	mindNameShape = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	errMindTooBig = errors.New(mindTooBig)
	errMindBad    = errors.New(mindBad)
)

// parseMindCall reads what a host sent. results: it is a mind_results.
func parseMindCall(body []byte, results bool) (MindCall, error) {
	var c MindCall
	if json.Unmarshal(body, &c) != nil {
		return MindCall{}, errMindBad
	}
	trip, err := villagename.ParseID(c.Trip) // it has the rule for the shape of a UUID
	if err != nil {
		return MindCall{}, errMindBad
	}
	c.Trip = trip
	switch {
	case !mindIDShape.MatchString(c.Turn), c.Talk != "" && !mindIDShape.MatchString(c.Talk),
		(strings.TrimSpace(c.Reads) == "") == (len(c.Results) == 0), results && len(c.Results) == 0:
		return c, errMindBad
	case len(c.Results) > maxMindResults, len(c.Tools) > maxMindToolsN, len(c.Near) > maxMindNear,
		len(c.Reads) > maxMindScene, len(c.Scene) > maxMindScene:
		return c, errMindTooBig
	}
	size, seen := 0, map[string]bool{}
	for _, r := range c.Results {
		if !mindIDShape.MatchString(r.ID) || seen[r.ID] {
			return c, errMindBad
		}
		seen[r.ID] = true
		size += len(r.Says)
	}
	if size > maxMindScene {
		return c, errMindTooBig
	}
	size = 0
	for _, t := range c.Tools {
		// It was read from JSON, so it is some JSON. Only an object is a schema.
		if !mindNameShape.MatchString(t.Name) || !bytes.HasPrefix(t.Schema, []byte("{")) {
			return c, errMindBad
		}
		size += len(t.About) + len(t.Schema)
	}
	if size > maxMindTools {
		return c, errMindTooBig
	}
	if c.Knows != nil {
		// What he knows there is a help and no more: too much of it is left out.
		if b, err := json.Marshal(c.Knows); err != nil || len(b) > maxMindKnows {
			c.Knows = nil
		}
	}
	for _, name := range c.Near {
		if strings.TrimSpace(name) == "" || len(utf16.Encode([]rune(name))) > maxNameUnits {
			return c, errMindBad
		}
	}
	return c, nil
}

// check reports whether an answer of a home can be used. The arguments are checked later, like
// those of the host's own people. The names of the tools are needed in telemetry as they are,
// so a strange one is refused here.
func (a MindAnswer) check() bool {
	seen := map[string]bool{}
	for _, act := range a.Does {
		if !mindIDShape.MatchString(act.ID) || !mindNameShape.MatchString(act.Name) || !json.Valid(act.Arguments) || seen[act.ID] {
			return false
		}
		seen[act.ID] = true
	}
	return len(a.Does) <= maxMindResults
}
