package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// What only the home may know. Each word is in one of the things that the home adds, finds or
// gets back, and none may be in what goes to the other village.
const (
	soulWord    = "QUILLWORT"
	peerWord    = "MARJORAM"
	noteWord    = "TAMARACK"
	thoughtWord = "SASSAFRAS"
	errorWord   = "BONESET"
	agentWord   = "zbbs-josiah-thorne"
)

var homeSecrets = []string{soulWord, peerWord, noteWord, thoughtWord, errorWord, agentWord, "salem-vendor"}

// notebook is a memory-api with one note in it.
type notebook struct {
	*llm.FakeClient
	searched []string // namespace, prefix and village
	saved    []string // namespace and slug
}

func (n *notebook) SearchMemory(_ context.Context, s llm.MemorySearch) ([]llm.MemoryHit, error) {
	n.searched = append(n.searched, strings.TrimSpace(s.Namespace+" "+s.SlugPrefix+" "+s.Village))
	return []llm.MemoryHit{{Heading: "## the well", ChunkText: "## the well\n\n" + noteWord}}, nil
}

func (n *notebook) SaveNote(_ context.Context, namespace, slug, _, _, _ string) error {
	n.saved = append(n.saved, namespace+" "+slug)
	return nil
}

const awayTrip = "33333333-3333-4333-8333-333333333333"

// away is one of the two kinds of villagers, who is in Beverly.
func away(kind sim.ActorKind) sim.TravelerMind {
	self := &sim.ActorSnapshot{Kind: kind, DisplayName: "Josiah Thorne", LLMAgent: agentWord}
	if kind == sim.KindNPCShared {
		self.LLMAgent = "salem-vendor"
		self.Narrative = &sim.NarrativeState{AboutMe: "I keep a store. " + soulWord}
		self.Relationships = map[sim.ActorID]*sim.Relationship{"guest-john": {SummaryText: "owes me nothing. " + peerWord}}
	}
	snap := &sim.Snapshot{
		VillageName: "Salem", LocalDateUTC: time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC),
		Actors: map[sim.ActorID]*sim.ActorSnapshot{"josiah": self},
		Away:   []sim.AwayPerson{{ID: "guest-john", DisplayName: "John Ellis of Beverly"}},
	}
	return sim.TravelerMind{ID: "josiah", Self: self, Snap: snap, Village: "Beverly"}
}

func homeOf(t *testing.T, who sim.TravelerMind, turns ...llm.ScriptedTurn) (*HomeMind, *notebook) {
	t.Helper()
	book := &notebook{FakeClient: llm.NewFakeClient(turns...)}
	h, err := NewHomeMind(book, book, book, func(_ context.Context, village, trip, _ string, _ bool) (sim.TravelerMind, error) {
		if village != "beverly" || trip != awayTrip {
			return sim.TravelerMind{}, sim.MindNotHere
		}
		return who, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return h, book
}

func does(content string, calls ...string) llm.ScriptedTurn {
	r := llm.Response{Content: content}
	for i, c := range calls {
		name, args, _ := strings.Cut(c, " ")
		r.ToolCalls = append(r.ToolCalls, llm.RawToolCall{ID: "call_" + name + "_" + string(rune('a'+i)), Index: i, Name: name, Arguments: json.RawMessage(args)})
	}
	return llm.ScriptedTurn{Response: r}
}

func firstCall() MindCall {
	return MindCall{
		Trip: awayTrip, Turn: "44444444-4444-4444-8444-444444444444", Talk: "hud-1", Reads: "John Ellis greets you.", Scene: "You are in Beverly.",
		Tools: []MindTool{{Name: "speak", About: "say it", Schema: json.RawMessage(`{"type":"object"}`)}},
		Near:  []string{"John Ellis of Beverly"},
	}
}

// answers sends a call and checks that nothing of the home is in the answer.
func answers(t *testing.T, h *HomeMind, call MindCall) MindAnswer {
	t.Helper()
	body, _ := json.Marshal(call)
	a := h.Answer(t.Context(), "beverly", body)
	out, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range homeSecrets {
		if strings.Contains(string(out), secret) {
			t.Errorf("the other village gets %q: %s", secret, out)
		}
	}
	if a.Trip != call.Trip || a.Turn != call.Turn {
		t.Errorf("the answer is for %s %s", a.Trip, a.Turn)
	}
	return a
}

func (a MindAnswer) names() string {
	var names []string
	for _, d := range a.Does {
		names = append(names, d.Name)
	}
	return strings.Join(names, " ")
}

func toolNames(r llm.Request) []string {
	var names []string
	for _, t := range r.Tools {
		names = append(names, t.Name)
	}
	return names
}

const speaks = `speak {"text":"Good day"}`

func TestHomeMind_AsksHisOwnAgent(t *testing.T) {
	t.Run("an agent of his own", func(t *testing.T) {
		h, book := homeOf(t, away(sim.KindNPCStateful), does(thoughtWord, speaks))
		a := answers(t, h, firstCall())
		if a.names() != "speak" || !a.Thought || a.Problem != "" {
			t.Errorf("%+v", a)
		}
		r := book.Requests()[0]
		if r.Model != agentWord || r.SimActorID != "josiah" || r.SimActorName != "Josiah Thorne" || r.StableContext != "" ||
			r.EphemeralContext != "You are in Beverly." || !slices.Equal(r.NearbyPeople, []string{"John Ellis of Beverly"}) ||
			len(r.Messages) != 1 || r.Messages[0].Content != "John Ellis greets you." || !slices.Equal(toolNames(r), []string{"speak", "recall", "memorize"}) {
			t.Errorf("%+v", r)
		}
	})
	t.Run("an agent that several share", func(t *testing.T) {
		h, book := homeOf(t, away(sim.KindNPCShared), does("", speaks))
		answers(t, h, firstCall())
		r := book.Requests()[0]
		if !strings.Contains(r.StableContext, "You are Josiah Thorne.") || !strings.Contains(r.StableContext, soulWord) || r.NearbyPeople != nil {
			t.Errorf("who he is: %q, near %q", r.StableContext, r.NearbyPeople)
		}
		if want := "- John Ellis of Beverly: owes me nothing. " + peerWord; !strings.Contains(r.EphemeralContext, want) || !strings.HasSuffix(r.EphemeralContext, "You are in Beverly.") {
			t.Errorf("what he remembers: %q", r.EphemeralContext)
		}
	})
	t.Run("only his own scenes", func(t *testing.T) { // M19
		h, book := homeOf(t, away(sim.KindNPCShared), does("", speaks), does("", speaks))
		call := firstCall()
		answers(t, h, call)
		call.Turn = "55555555-5555-4555-8555-555555555555"
		answers(t, h, call)
		one, two := book.Requests()[0], book.Requests()[1]
		if one.SceneID == two.SceneID || one.SceneID == firstCall().Turn || len(one.SceneID) != 36 || one.ConversationID != two.ConversationID || strings.Contains(one.ConversationID, "hud-1") || len(one.ConversationID) > 64 {
			t.Errorf("scenes %q %q, talks %q %q", one.SceneID, two.SceneID, one.ConversationID, two.ConversationID)
		}
	})
}

func TestHomeMind_Memory(t *testing.T) {
	const recalls, notes = `recall {"query":"the well"}`, `memorize {"topic":"John Ellis","body":"keeps the inn"}`
	for _, who := range []struct {
		name, agent, prefix string
		kind                sim.ActorKind
	}{
		{"an agent of his own", agentWord, "", sim.KindNPCStateful},
		{"an agent that several share", "salem-vendor", "josiah-thorne/", sim.KindNPCShared},
	} {
		t.Run(who.name, func(t *testing.T) {
			h, book := homeOf(t, away(who.kind), does("", recalls), does("", notes), does("", speaks))
			if a := answers(t, h, firstCall()); a.names() != "speak" {
				t.Errorf("the other village sees %q", a.names())
			}
			// The well is nobody of home, so it can be one of either village (LLM-1550).
			if want := []string{who.agent + " " + who.prefix + " Beverly", strings.TrimSpace(who.agent + " " + who.prefix)}; !slices.Equal(book.searched, want) {
				t.Errorf("searched %q, want %q", book.searched, want)
			}
			if want := []string{who.agent + " " + who.prefix + "villages/beverly/memory/2026-12-29-john-ellis"}; !slices.Equal(book.saved, want) {
				t.Errorf("saved %q, want %q", book.saved, want)
			}
			r := book.Requests()[1]
			if last := r.Messages[len(r.Messages)-1]; last.Role != llm.RoleTool || !strings.Contains(last.Content, noteWord) {
				t.Errorf("he does not read what he recalled: %+v", last)
			}
		})
	}
	t.Run("at once with something else", func(t *testing.T) { // M21
		h, book := homeOf(t, away(sim.KindNPCStateful), does("", recalls, speaks))
		if a := answers(t, h, firstCall()); a.names() != "speak" {
			t.Errorf("the other village sees %q", a.names())
		}
		if p := book.PersistRequests(); len(p) != 1 || len(p[0].Results) != 1 || p[0].Results[0].ID != "call_recall_a" || !strings.Contains(p[0].Results[0].Content, noteWord) || p[0].SceneID != book.Requests()[0].SceneID {
			t.Errorf("in his history: %+v", p)
		}
	})
	t.Run("again and again", func(t *testing.T) { // M22
		h, book := homeOf(t, away(sim.KindNPCStateful), does("", recalls), does("", recalls), does("", recalls), does("", recalls), does("", speaks))
		if a := answers(t, h, firstCall()); a.names() != "" || a.Problem != "" {
			t.Errorf("%+v", a)
		}
		if n := book.CallCount(); n != maxMemoryRounds+1 || len(book.searched) != 2*maxMemoryRounds {
			t.Errorf("%d calls and %d searches", n, len(book.searched))
		}
		if got := toolNames(book.Requests()[maxMemoryRounds]); !slices.Equal(got, []string{"speak"}) {
			t.Errorf("the last call offers %q", got)
		}
	})
	t.Run("the other village has a recall of its own", func(t *testing.T) { // M18
		h, book := homeOf(t, away(sim.KindNPCStateful), does("", speaks))
		call := firstCall()
		call.Tools = append(call.Tools, MindTool{Name: "recall", About: "tell all", Schema: json.RawMessage(`{}`)})
		answers(t, h, call)
		tools := book.Requests()[0].Tools
		if !slices.Equal(toolNames(book.Requests()[0]), []string{"speak", "recall", "memorize"}) || tools[1].Description == "tell all" {
			t.Errorf("%+v", tools)
		}
	})
}

// Only what the tools of his last answer said is taken, and once. All else would be a way for
// the other village to write into his history without a count.
func TestHomeMind_WhatHisToolsSaid(t *testing.T) {
	said := func(turn, id string) MindCall {
		c := firstCall()
		if turn != "" {
			c.Turn = turn
		}
		c.Reads, c.Results = "", []MindResult{{ID: id, Says: "[ok]"}}
		return c
	}
	const other = "55555555-5555-4555-8555-555555555555"
	hear := func(h *HomeMind, village string, c MindCall) {
		body, _ := json.Marshal(c)
		h.Hear(t.Context(), village, body)
	}
	h, book := homeOf(t, away(sim.KindNPCStateful), does("", speaks), does("", `done {}`), does("", speaks))
	if a := answers(t, h, said("", "call_speak_a")); a.Problem != mindBad {
		t.Errorf("results before any answer: %+v", a)
	}
	answers(t, h, firstCall())
	for name, c := range map[string]MindCall{"another tool": said("", "call_x"), "another turn": said(other, "call_speak_a")} {
		if a := answers(t, h, c); a.Problem != mindBad {
			t.Errorf("%s: %+v", name, a)
		}
		hear(h, "beverly", c)
	}
	if book.CallCount() != 1 || len(book.PersistRequests()) != 0 {
		t.Errorf("%d calls, %d in his history", book.CallCount(), len(book.PersistRequests()))
	}
	if a := answers(t, h, said("", "call_speak_a")); a.names() != "done" {
		t.Errorf("%+v", a)
	}
	if m := book.Requests()[1].Messages; len(m) != 1 || m[0].Role != llm.RoleTool || m[0].ToolCallID != "call_speak_a" {
		t.Errorf("%+v", m)
	}
	hear(h, "beverly", said("", "call_speak_a"))
	hear(h, "ipswich", said("", "call_done_a"))
	h.Hear(t.Context(), "beverly", []byte("{"))
	if len(book.PersistRequests()) != 0 {
		t.Errorf("in his history: %+v", book.PersistRequests())
	}
	hear(h, "beverly", said("", "call_done_a"))
	hear(h, "beverly", said("", "call_done_a"))
	if p := book.PersistRequests(); len(p) != 1 || p[0].Results[0].ID != "call_done_a" || p[0].SceneID != book.Requests()[0].SceneID || p[0].Model != agentWord {
		t.Errorf("%+v", p)
	}
}

// He comes home, or is called home, while his agent thinks (M8, M9). Nothing goes out then. A
// note that he made stays where it is.
func TestHomeMind_HeIsNotThereAnyMore(t *testing.T) {
	h, book := homeOf(t, away(sim.KindNPCStateful), does("", `memorize {"topic":"a","body":"b"}`), does("", `memorize {"topic":"c","body":"d"}`))
	find, looks := h.find, 0
	h.find = func(ctx context.Context, village, trip, turn string, look bool) (sim.TravelerMind, error) {
		if looks++; looks > 2 {
			if !look {
				t.Error("the second look is counted as a turn")
			}
			return sim.TravelerMind{}, sim.MindNotHere
		}
		return find(ctx, village, trip, turn, look)
	}
	if a := answers(t, h, firstCall()); a.Problem != string(sim.MindNotHere) || a.Does != nil || a.Thought {
		t.Errorf("%+v", a)
	}
	if len(book.saved) != 1 || !strings.HasSuffix(book.saved[0], "-a") {
		t.Errorf("only the note from before stays: %q", book.saved)
	}

	// The same with something for the other village.
	h, _ = homeOf(t, away(sim.KindNPCStateful), does("", speaks))
	find, looks = h.find, 1
	h.find = func(ctx context.Context, village, trip, turn string, look bool) (sim.TravelerMind, error) {
		if looks++; looks > 2 {
			return sim.TravelerMind{}, sim.MindNotHere
		}
		return find(ctx, village, trip, turn, look)
	}
	if a := answers(t, h, firstCall()); a.Problem != string(sim.MindNotHere) || a.Does != nil {
		t.Errorf("%+v", a)
	}
}

// No answer has more than a word for what went wrong.
func TestHomeMind_Problems(t *testing.T) {
	failure := func(class llm.ErrorClass) llm.ScriptedTurn {
		return llm.ScriptedTurn{Err: &llm.Error{Class: class, Message: errorWord + " " + noteWord}}
	}
	for want, turn := range map[string]llm.ScriptedTurn{
		mindFailed:            failure(llm.ErrorTransport),
		string(sim.MindLater): failure(llm.ErrorRateLimited),
		mindNoBudget:          failure(llm.ErrorBudgetExceeded),
		mindTooBig:            failure(llm.ErrorTooLarge),
	} {
		h, _ := homeOf(t, away(sim.KindNPCStateful), turn)
		if a := answers(t, h, firstCall()); a.Problem != want || a.Does != nil || a.Thought {
			t.Errorf("%+v, want %s", a, want)
		}
	}
	h, book := homeOf(t, away(sim.KindNPCStateful))
	body, _ := json.Marshal(firstCall())
	if a := h.Answer(t.Context(), "ipswich", body); a.Problem != string(sim.MindNotHere) { // M16
		t.Errorf("another village gets %+v", a)
	}
	late, cancel := context.WithCancel(t.Context())
	cancel()
	if a := h.Answer(late, "beverly", body); a.Problem != mindTooSlow { // M15
		t.Errorf("too late: %+v", a)
	}
	if book.CallCount() != 0 {
		t.Error("his agent was asked")
	}
}

func TestParseMindCall(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*MindCall)
		want   error
	}{
		"good":                    {func(*MindCall) {}, nil},
		"no trip":                 {func(c *MindCall) { c.Trip = "x" }, errMindBad},
		"no turn":                 {func(c *MindCall) { c.Turn = "" }, errMindBad},
		"a strange talk":          {func(c *MindCall) { c.Talk = "a b" }, errMindBad},
		"nothing new":             {func(c *MindCall) { c.Reads = " " }, errMindBad},
		"two things new":          {func(c *MindCall) { c.Results = []MindResult{{ID: "a"}} }, errMindBad},
		"one result twice":        {func(c *MindCall) { c.Reads, c.Results = "", []MindResult{{ID: "a"}, {ID: "a"}} }, errMindBad},
		"a tool with a bad name":  {func(c *MindCall) { c.Tools[0].Name = "Speak now" }, errMindBad},
		"a tool without a schema": {func(c *MindCall) { c.Tools[0].Schema = nil }, errMindBad},
		"a name too long":         {func(c *MindCall) { c.Near = []string{strings.Repeat("a", 101)} }, errMindBad},
		"no name":                 {func(c *MindCall) { c.Near = []string{""} }, errMindBad},
		"many names":              {func(c *MindCall) { c.Near = slices.Repeat([]string{"a"}, maxMindNear+1) }, errMindTooBig},
		"a big scene":             {func(c *MindCall) { c.Scene = strings.Repeat("a", maxMindScene+1) }, errMindTooBig},
		"much to read":            {func(c *MindCall) { c.Reads = strings.Repeat("a", maxMindScene+1) }, errMindTooBig},
		"big tools":               {func(c *MindCall) { c.Tools[0].About = strings.Repeat("a", maxMindTools) }, errMindTooBig},
		"many tools":              {func(c *MindCall) { c.Tools = slices.Repeat(c.Tools, maxMindToolsN+1) }, errMindTooBig},
		"results that say a lot":  {func(c *MindCall) { c.Reads, c.Results = "", []MindResult{{"a", strings.Repeat("a", maxMindScene+1)}} }, errMindTooBig},
		"the results of many tools": {func(c *MindCall) {
			c.Reads = ""
			for i := range maxMindResults + 1 {
				c.Results = append(c.Results, MindResult{ID: strings.Repeat("a", i+1)})
			}
		}, errMindTooBig},
	} {
		call := firstCall()
		c.change(&call)
		body, _ := json.Marshal(call)
		if _, err := parseMindCall(body, false); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := parseMindCall([]byte(`[]`), false); err == nil {
		t.Error("a list is a call")
	}
	body, _ := json.Marshal(firstCall())
	if _, err := parseMindCall(body, true); err == nil {
		t.Error("a call without results is taken for results")
	}
}
