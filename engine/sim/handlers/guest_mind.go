package handlers

import (
	"context"
	"errors"
	"slices"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// guest_mind.go — LLM-1549: the host's side of mind_road.go. For the harness the mind of a
// guest is one more llm.Client, and a turn of his runs like that of everybody else.

// MindRoad carries a call to the home of a guest.
type MindRoad interface {
	// Ask sends a call and waits for the answer. It returns early with an error when no answer
	// can come any more, because the road is shut.
	Ask(ctx context.Context, villageID string, call MindCall) (MindAnswer, error)
	// Tell sends a call that has no answer, if the road is open.
	Tell(villageID string, call MindCall)
}

// errGuestGone: he is not in this turn any more. He went home, or is held.
var errGuestGone = errors.New("the guest is not here any more")

// hisHome stands where the name of the agent does for the people who live here: in the log of
// the chat, for the operator.
const hisHome = "(his home)"

// guestMind is the mind of one guest for one turn.
type guestMind struct {
	road  MindRoad
	guest *sim.GuestMark
	// here reports whether he is still in this turn.
	here func() bool
	// knows is what he has learned here, for his recall at home. His pack can change during a
	// turn, so it is made for each call.
	knows func() *MindKnows
	// turn ends when the turn has taken too long.
	turn context.Context
}

// mindFor is the client for a turn of this actor, and the name under which it is logged. end
// must be called when the turn is over.
func (h *Harness) mindFor(ctx context.Context, w *sim.World, job tickJob, actor *sim.ActorSnapshot) (client llm.Client, model string, end func()) {
	if !actor.GuestIsVillager() {
		return h.client, actor.LLMAgent, func() {}
	}
	turn, end := context.WithTimeout(ctx, guestTurnLasts)
	return guestMind{road: h.mindRoad, guest: actor.Guest, turn: turn, here: func() bool {
		a := w.Published().Actors[job.actorID]
		return a != nil && a.TickAttemptID == job.attemptID
	}, knows: func() *MindKnows {
		return mindKnows(perception.BuildRecallFacts(w.Published(), job.actorID))
	}}, hisHome, end
}

// Complete implements llm.Client.
func (m guestMind) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	gone := &llm.Error{Class: llm.ErrorTransport, Message: errGuestGone.Error(), Cause: errGuestGone}
	if !m.here() {
		return llm.Response{}, gone
	}
	if m.road == nil {
		return llm.Response{}, &llm.Error{Class: llm.ErrorTransport, Message: "this village has no link to his home"}
	}
	call := MindCall{
		Trip: m.guest.Trip, Turn: req.SceneID, Talk: req.ConversationID,
		Scene: req.EphemeralContext, Near: req.NearbyPeople,
	}
	if m.knows != nil {
		call.Knows = m.knows()
	}
	// His home adds its own recall and memorize, and leaves these out if we send them.
	for _, t := range req.Tools {
		if !isMemoryTool(t.Name) {
			call.Tools = append(call.Tools, MindTool{Name: t.Name, About: t.Description, Schema: t.Schema})
		}
	}
	for _, r := range extractTrailingToolResults(req.Messages) {
		call.Results = append(call.Results, MindResult{ID: r.ID, Says: r.Content})
	}
	if len(call.Results) == 0 && len(req.Messages) > 0 {
		call.Reads = req.Messages[len(req.Messages)-1].Content
	}

	// The turn's context has the engine's as its parent, so it ends with that too.
	wait, cancel := context.WithTimeout(m.turn, mindWait)
	defer cancel()
	answer, err := m.road.Ask(wait, m.guest.VillageID, call)
	switch {
	case ctx.Err() != nil:
		return llm.Response{}, &llm.Error{Class: llm.ErrorContextCancelled, Message: "the engine stops", Cause: ctx.Err()}
	case !m.here():
		return llm.Response{}, gone
	case err != nil:
		return llm.Response{}, &llm.Error{Class: llm.ErrorTransport, Message: "his home did not answer: " + err.Error()}
	case answer.Problem != "":
		class := mindProblems[answer.Problem]
		if class == llm.ErrorUnknown {
			class = llm.ErrorTransport
		}
		return llm.Response{}, &llm.Error{Class: class, Message: "his home has no answer"}
	case answer.Trip != call.Trip || answer.Turn != call.Turn || !answer.check():
		return llm.Response{}, &llm.Error{Class: llm.ErrorMalformed, Message: "his home sent something that is no answer"}
	}
	var resp llm.Response
	if answer.Thought {
		resp.Content = "(his own thoughts, which stay at his home)"
	}
	for i, act := range answer.Does {
		resp.ToolCalls = append(resp.ToolCalls, llm.RawToolCall{ID: act.ID, Index: i, Name: act.Name, Arguments: act.Arguments})
	}
	return resp, nil
}

// mindProblems says for the words of a home what they are for the harness. All others are
// ErrorTransport, which may pass.
var mindProblems = map[string]llm.ErrorClass{
	string(sim.MindNoTurns): llm.ErrorBudgetExceeded,
	mindNoBudget:            llm.ErrorBudgetExceeded,
	string(sim.MindLater):   llm.ErrorRateLimited,
	mindBusy:                llm.ErrorRateLimited,
	mindTooBig:              llm.ErrorTooLarge,
	mindBad:                 llm.ErrorMalformed,
}

// PersistToolResults implements llm.ToolResultPersister. Nobody waits for it: if it is lost,
// memory-api writes that there is no result.
func (m guestMind) PersistToolResults(_ context.Context, req llm.PersistRequest) error {
	if m.road == nil {
		return nil
	}
	call := MindCall{Trip: m.guest.Trip, Turn: req.SceneID, Talk: req.ConversationID}
	for _, r := range req.Results {
		call.Results = append(call.Results, MindResult{ID: r.ID, Says: r.Content})
	}
	m.road.Tell(m.guest.VillageID, call)
	return nil
}

func isMemoryTool(name string) bool {
	return slices.Contains([]string{recallToolName, memorizeToolName}, name)
}
