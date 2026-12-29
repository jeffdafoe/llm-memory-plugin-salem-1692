package handlers

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// home_mind.go — LLM-1549: the home's side of mind_road.go. It asks the agent of one of our
// villagers who is in another village, in the way in which the harness asks it here.
//
// What the other village sends is his scene, which he reads as what he sees and hears. It
// never gets into his system prompt, and what we add to it is made here: who he is and what
// he remembers. The system prompt of an agent is in memory-api, and this engine does not have
// it either.

// TravelerFinder says who asks, with sim.TravelerThinks on the world's goroutine.
type TravelerFinder func(ctx context.Context, village, trip, turn string, look bool) (sim.TravelerMind, error)

// HomeMind answers for our villagers who are away.
type HomeMind struct {
	client    llm.Client
	find      TravelerFinder
	memory    *Registry // recall and memorize
	validator *Validator

	mu   sync.Mutex
	open map[sim.ActorID]openTurn
}

// openTurn is the tools that one of our villagers has called in his last answer. Only what
// these said is taken, and once. Without that the other village could write into his history
// what it likes, and that is not counted.
type openTurn struct {
	trip, turn string
	calls      map[string]bool // by id
}

// take reports whether these are the results of the tools of his last answer, and closes them.
func (h *HomeMind) take(id sim.ActorID, call MindCall) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	is := h.open[id]
	if len(call.Results) == 0 {
		return true
	}
	if is.trip != call.Trip || is.turn != call.Turn {
		return false
	}
	for _, r := range call.Results {
		if !is.calls[r.ID] {
			return false
		}
	}
	delete(h.open, id)
	return true
}

// NewHomeMind builds it over the same client as the harness.
func NewHomeMind(client llm.Client, searcher llm.MemorySearcher, writer llm.MemoryWriter, find TravelerFinder) (*HomeMind, error) {
	if client == nil || find == nil {
		return nil, errors.New("handlers: NewHomeMind needs a client and a finder")
	}
	memory := NewRegistry()
	if err := errors.Join(RegisterRecall(memory, searcher), RegisterMemorize(memory, writer)); err != nil {
		return nil, err
	}
	return &HomeMind{client: client, find: find, memory: memory, validator: NewValidator(memory), open: map[sim.ActorID]openTurn{}}, nil
}

// Busy is the answer when too many calls wait already.
func (h *HomeMind) Busy(body []byte) MindAnswer {
	call, _ := parseMindCall(body, false)
	return MindAnswer{Trip: call.Trip, Turn: call.Turn, Problem: mindBusy}
}

// TooBig is what goes out in the place of an answer that does not fit on the road.
func (h *HomeMind) TooBig(answer MindAnswer) MindAnswer {
	return MindAnswer{Trip: answer.Trip, Turn: answer.Turn, Problem: mindTooBig}
}

// Hear takes the results of the last tools of a turn (mind_results) into his history.
func (h *HomeMind) Hear(ctx context.Context, village string, body []byte) {
	call, err := parseMindCall(body, true)
	if err != nil {
		return
	}
	keeps, ok := h.client.(llm.ToolResultPersister)
	if !ok {
		return
	}
	who, err := h.find(ctx, village, call.Trip, call.Turn, true)
	if err != nil || !h.take(who.ID, call) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, persistTimeout)
	defer cancel()
	h.keep(ctx, keeps, who, call, toolResults(call.Results))
}

// Answer works on a mind_call. It always returns an answer, and never one with an error text
// in it. ctx should end after MindBudget.
func (h *HomeMind) Answer(ctx context.Context, village string, body []byte) MindAnswer {
	call, err := parseMindCall(body, false)
	answer := MindAnswer{Trip: call.Trip, Turn: call.Turn}
	if err != nil {
		answer.Problem = err.Error() // one of the two words of parseMindCall
		return answer
	}
	who, err := h.find(ctx, village, call.Trip, call.Turn, false)
	if err != nil {
		answer.Problem = refusalWord(err)
		return answer
	}
	if !h.take(who.ID, call) {
		answer.Problem = mindBad
		return answer
	}
	// there looks if he is still there, which costs nothing. He may have come home meanwhile,
	// or been called home.
	there := func() error {
		_, err := h.find(ctx, village, call.Trip, call.Turn, true)
		return err
	}
	resp, err := h.think(ctx, who, call, there)
	var refusal sim.MindRefusal
	if errors.As(err, &refusal) {
		answer.Problem = string(refusal)
		return answer
	}
	if err != nil {
		answer.Problem = mindProblem(ctx, err)
		log.Printf("handlers: the mind of %s in %s: %v", who.Self.DisplayName, who.Village, err)
		return answer
	}
	if err := there(); err != nil {
		answer.Problem = refusalWord(err)
		return answer
	}
	calls := map[string]bool{}
	for _, c := range resp.ToolCalls[:min(len(resp.ToolCalls), maxMindResults)] {
		answer.Does = append(answer.Does, MindAct{ID: c.ID, Name: c.Name, Arguments: c.Arguments})
		calls[c.ID] = true
	}
	h.mu.Lock()
	h.open[who.ID] = openTurn{trip: call.Trip, turn: call.Turn, calls: calls}
	h.mu.Unlock()
	answer.Thought = strings.TrimSpace(resp.Content) != ""
	return answer
}

// refusalWord is the word for an error of the finder.
func refusalWord(err error) string {
	var refusal sim.MindRefusal
	if errors.As(err, &refusal) {
		return string(refusal)
	}
	return mindFailed // the world does not answer
}

// think asks his agent until he does something, and does recall and memorize on the way. The
// calls in the answer are those for the other village.
func (h *HomeMind) think(ctx context.Context, who sim.TravelerMind, call MindCall, stillThere func() error) (llm.Response, error) {
	self := who.Self
	scene := call.Scene
	if remembers := perception.TravelerRemembers(who.Snap, self, call.Near); remembers != "" {
		scene = strings.TrimSpace(remembers + "\n\n" + scene)
	}
	req := llm.Request{
		Model:            self.LLMAgent,
		SceneID:          sceneOf(call),
		ConversationID:   talkOf(call),
		EphemeralContext: scene,
		StableContext:    perception.TravelerSelf(self),
		SimActorID:       string(who.ID),
		// His name at home. With the name that he has there, "Josiah Thorne of Salem", the
		// nightly writers would take him for another person.
		SimActorName: self.DisplayName,
	}
	// The files about people are in the folder of an agent of his own. See buildNearbyPeople.
	if self.Kind == sim.KindNPCStateful {
		req.NearbyPeople = call.Near
	}
	if len(call.Results) > 0 {
		for _, r := range call.Results {
			req.Messages = append(req.Messages, toolResultMsg(r.ID, r.Says))
		}
	} else {
		req.Messages = []llm.Message{{Role: llm.RoleUser, Content: call.Reads}}
	}
	var there []llm.ToolSpec // the tools of the other village
	for _, t := range call.Tools {
		if !isMemoryTool(t.Name) {
			there = append(there, llm.ToolSpec{Name: t.Name, Description: t.About, Schema: t.Schema})
		}
	}
	prefix, hasMemory := self.MemoryPartition()

	for round := 0; ; round++ {
		req.Tools = there
		if hasMemory && round < maxMemoryRounds {
			// Behind the others: they are the same from call to call, and so the beginning of
			// the prompt stays in the cache of the provider.
			req.Tools = append(there[:len(there):len(there)], h.memory.AdvertisedSpecs()...)
		}
		resp, err := h.client.Complete(ctx, req)
		if err != nil {
			return llm.Response{}, err
		}
		var here, does []llm.RawToolCall
		for _, c := range resp.ToolCalls {
			if isMemoryTool(c.Name) {
				here = append(here, c)
			} else {
				does = append(does, c)
			}
		}
		if len(here) == 0 {
			return resp, nil
		}
		if err := stillThere(); err != nil {
			return llm.Response{}, err
		}
		results := make([]llm.ToolResult, len(here))
		for i, c := range here {
			results[i] = llm.ToolResult{ID: c.ID, Content: "[error: excess_calls_truncated] too many at once"}
			if hasMemory && i < DefaultMaxToolCallsPerResponse && round < maxMemoryRounds {
				results[i].Content = h.useMemory(ctx, who, prefix, c)
			}
		}
		if len(does) > 0 || round >= maxMemoryRounds {
			// He goes on in the other village, and its next call brings only what its own tools
			// said. So these results go into his history now.
			if keeps, ok := h.client.(llm.ToolResultPersister); ok {
				h.keep(ctx, keeps, who, call, results)
			}
			resp.ToolCalls = does
			return resp, nil
		}
		req.Messages = append(req.Messages, llm.Message{Role: llm.RoleAssistant, Content: resp.Content, ToolCalls: resp.ToolCalls})
		for _, r := range results {
			req.Messages = append(req.Messages, toolResultMsg(r.ID, r.Content))
		}
	}
}

// useMemory runs recall or memorize. He searches all that he has. What he writes down while he
// is away goes to the notes of that village, so that at home it does not pass for something
// about a neighbor of the same name (LLM-1548).
func (h *HomeMind) useMemory(ctx context.Context, who sim.TravelerMind, prefix string, c llm.RawToolCall) string {
	vc, verr := h.validator.Validate(c)
	if verr != nil {
		return formatValidationError(verr)
	}
	in := HandlerInput{
		ActorID:            who.ID,
		LLMMemoryAgent:     who.Self.LLMAgent,
		MemorySlugPrefix:   prefix,
		MemoryHasPartition: true,
		MemoryDateStamp:    memoryDateStamp(who.Snap.LocalDateUTC),
		Args:               vc.DecodedArgs,
	}
	if vc.Name == memorizeToolName {
		in.MemorySlugPrefix = VisitFolder(prefix, who.Village)
	} else {
		in.RecallFacts = perception.BuildRecallFacts(who.Snap, who.ID)
	}
	said, err := vc.Entry.Observation()(ctx, in)
	if err != nil {
		log.Printf("handlers: %s of %s in %s: %v", vc.Name, who.Self.DisplayName, who.Village, err)
		return "[error: handler_failed] tool handler returned an error"
	}
	return said
}

// VisitFolder is where all is kept that a villager has from another village: below his own
// folder, whose prefix is that of sim.MemoryPartition.
func VisitFolder(prefix, village string) string {
	return prefix + "villages/" + villagename.Slug(village) + "/"
}

// keep writes what his tools said into his history.
func (h *HomeMind) keep(ctx context.Context, keeps llm.ToolResultPersister, who sim.TravelerMind, call MindCall, results []llm.ToolResult) {
	err := keeps.PersistToolResults(ctx, llm.PersistRequest{
		Model: who.Self.LLMAgent, SceneID: sceneOf(call), ConversationID: talkOf(call), Results: results,
	})
	if err != nil {
		log.Printf("handlers: what the tools said to %s in %s is not in his history: %v", who.Self.DisplayName, who.Village, err)
	}
}

func toolResults(from []MindResult) []llm.ToolResult {
	out := make([]llm.ToolResult, len(from))
	for i, r := range from {
		out[i] = llm.ToolResult{ID: r.ID, Content: r.Says}
	}
	return out
}

// sceneOf is the scene of a turn for memory-api, which gives an agent that several people
// share only the history of the scene. It is computed, so that the other village cannot name
// the scene of somebody else.
func sceneOf(call MindCall) string {
	id := digest("turn", call.Trip, call.Turn)
	id[6] = id[6]&0x0f | 0x50 // a UUID of version 5, as in sim.GuestActorID
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func talkOf(call MindCall) string {
	if call.Talk == "" {
		return ""
	}
	return "away-" + hex.EncodeToString(digest("talk", call.Trip, call.Talk))
}

func digest(parts ...string) []byte {
	sum := sha1.Sum([]byte(strings.Join(parts, "\x00")))
	return sum[:16]
}

// mindProblem is the word for an error. The error itself stays here.
func mindProblem(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		return mindTooSlow
	}
	switch llm.Classify(err) {
	case llm.ErrorRateLimited:
		return string(sim.MindLater)
	case llm.ErrorBudgetExceeded:
		return mindNoBudget
	case llm.ErrorTooLarge:
		return mindTooBig
	}
	return mindFailed
}
