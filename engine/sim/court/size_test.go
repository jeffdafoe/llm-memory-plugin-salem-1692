package court

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// size_test.go — LLM-1502: a long record is read in parts, and nothing a session sends is
// over the limit of memory-api.

// apiLimit is chat.MaxMessageChars of memory-api.
const apiLimit = 65536

func apiUnits(s string) int { return len(utf16.Encode([]rune(s))) }

// longRecords is a record of so many lines of speech, for both kinds of read.
type longRecords struct {
	fakeRecords
	lines, width int
	limit        int // the row cap that LoadDealingsBetween was given
}

func (l *longRecords) events(start time.Time) []sim.SimDayEvent {
	var out []sim.SimDayEvent
	for i := range l.lines {
		out = append(out, sim.SimDayEvent{At: start.Add(time.Duration(i) * time.Second), Kind: sim.ActionTypeSpoke,
			Speaker: "Josiah Thorne", Payload: map[string]any{"text": fmt.Sprintf("line-%05d %s", i, strings.Repeat("é", l.width))}})
	}
	return out
}

func (l *longRecords) LoadPersonEvents(_ context.Context, _ sim.ActorID, _ string, start, _ time.Time) ([]sim.SimDayEvent, error) {
	return l.events(start), nil
}

func (l *longRecords) LoadDealingsBetween(_ context.Context, _, _ sim.ActorID, _, _ string, start, _ time.Time, limit int) ([]sim.SimDayEvent, error) {
	l.limit = limit
	events := l.events(start)
	return events[:min(limit, len(events))], nil
}

func longSession(t *testing.T, records RecordStore) (*session, context.Context) {
	t.Helper()
	w, ctx, caseID := courtTestWorld(t)
	r := &Runner{ctx: ctx, w: w, client: llm.NewFakeClient(), records: records, notes: &fakeNotes{notes: map[string]string{}},
		lastAttempt: map[sim.CourtCaseID]time.Time{}}
	s := r.newSession(ctx, caseID, nil)
	if s == nil {
		t.Fatal("no session")
	}
	return s, ctx
}

func TestReadRecord_EveryLineOfALongRecordIsReadOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		lines, width int
		with         string
		parts        int
	}{
		"short":                     {10, 20, "", 1},
		"at the line cap":           {maxRecordLines, 20, "", 1},
		"one over the line cap":     {maxRecordLines + 1, 20, "", 2},
		"the constable, 2026-12-23": {250, 300, "", 2}, // 250 lines, and over the limit in one answer
		"cut by size, many parts":   {600, 400, "", 6},
		"between two":               {600, 400, "Lewis Walker", 6},
	} {
		t.Run(name, func(t *testing.T) {
			records := &longRecords{lines: tc.lines, width: tc.width}
			s, ctx := longSession(t, records)
			seen := 0
			for part := 1; part <= tc.parts; part++ {
				got := s.readRecord(ctx, "Josiah Thorne", tc.with, "2026-12-22", "2026-12-22", everything, part)
				if n := apiUnits(got); n > apiLimit {
					t.Fatalf("part %d has %d units", part, n)
				}
				for strings.Contains(got, fmt.Sprintf("line-%05d ", seen)) {
					seen++
				}
				if c := strings.Count(got, "line-"); part == 1 && c != seen {
					t.Fatalf("part 1 has %d lines, %d of them in order", c, seen)
				}
				if label := fmt.Sprintf("part %d of %d", part, tc.parts); strings.Contains(got, label) != (tc.parts > 1) {
					t.Fatalf("part %d: %q is there = %v", part, label, tc.parts <= 1)
				}
				if next := fmt.Sprintf("Read on with part %d.", part+1); strings.Contains(got, next) != (part < tc.parts) {
					t.Fatalf("part %d of %d: %q is there = %v", part, tc.parts, next, part >= tc.parts)
				}
				if tc.with != "" && !strings.Contains(got, "No order is open between") {
					t.Fatalf("part %d lacks the open orders", part)
				}
			}
			if seen != tc.lines {
				t.Fatalf("read %d of %d lines", seen, tc.lines)
			}
			if got := s.readRecord(ctx, "Josiah Thorne", tc.with, "2026-12-22", "2026-12-22", everything, tc.parts+1); !strings.HasPrefix(got, "[refused]") {
				t.Fatalf("a part past the end answered %.80q", got)
			}
			first := s.readRecord(ctx, "Josiah Thorne", tc.with, "2026-12-22", "2026-12-22", everything, 1)
			if got := s.readRecord(ctx, "Josiah Thorne", tc.with, "2026-12-22", "2026-12-22", everything, 0); got != first {
				t.Fatal("no part given is not the first part")
			}
			if tc.with != "" && records.limit <= maxDealingRows {
				t.Fatalf("row cap %d; a small one would end the record early", records.limit)
			}
		})
	}
}

// A line that is over the size by itself is a part of its own, shortened.
func TestRecordParts_ALineLongerThanAPart(t *testing.T) {
	long := strings.Repeat("x", maxPartUnits+10)
	parts := recordParts([]string{"a", long, "b"})
	if len(parts) != 3 || !slices.Equal(slices.Concat(parts...), []string{"a", clip(long, maxPartUnits-1), "b"}) || units(parts[1][0]) >= maxPartUnits {
		t.Fatalf("%d parts", len(parts))
	}
	// The way to the next part and the open orders are still there after round's own limit.
	s, ctx := longSession(t, &longRecords{lines: 2, width: maxPartUnits + 20000})
	got := clip(s.readRecord(ctx, "Josiah Thorne", "Lewis Walker", "2026-12-22", "2026-12-22", everything, 1), maxMessageUnits)
	if !strings.Contains(got, "Read on with part 2.") || !strings.Contains(got, "No order is open between") {
		t.Fatalf("the end of the answer is %q", got[len(got)-200:])
	}
	if recordParts(nil) != nil {
		t.Fatal("a part of nothing")
	}
}

// The last part says that rows are missing only when they are.
func TestReadRecord_TheRowCap(t *testing.T) {
	for lines, cut := range map[int]bool{maxDealingRows: false, maxDealingRows + 1: true} {
		s, ctx := longSession(t, &longRecords{lines: lines, width: 1})
		last := (min(lines, maxDealingRows) + maxRecordLines - 1) / maxRecordLines
		got := s.readRecord(ctx, "Josiah Thorne", "Lewis Walker", "2026-12-22", "2026-12-22", everything, last)
		if strings.HasPrefix(got, "[refused]") || strings.Contains(got, "nothing after that was looked at") != cut {
			t.Fatalf("%d rows: the last part starts %.120q, and says that rows are missing = %v", lines, got, !cut)
		}
	}
}

func TestClip(t *testing.T) {
	for _, s := range []string{strings.Repeat("a", 100), strings.Repeat("—", 100), strings.Repeat("😀", 50), strings.Repeat("a\xff", 50)} {
		if got := clip(s, 100); got != s {
			t.Fatalf("%.10q at the limit was cut", s)
		}
		got := clip(s+"é", 100)
		if n := apiUnits(got); n > 100 || n < 98 || !strings.HasSuffix(got, cutNote) {
			t.Fatalf("%.10q over the limit: %d units, %q", s, n, got)
		}
	}
}

func TestLatestThatFit(t *testing.T) {
	if got := latestThatFit([]string{"one", "two"}); got != "one\ntwo" {
		t.Fatalf("%q", got)
	}
	var texts []string
	for i := range 100 {
		texts = append(texts, fmt.Sprintf("ruling-%03d %s", i, strings.Repeat("x", 1500)))
	}
	got := latestThatFit(texts)
	kept := strings.Count(got, "ruling-")
	if units(got) > maxPartUnits+100 || kept < 25 || !strings.Contains(got, "ruling-099") || strings.Contains(got, "ruling-000") ||
		!strings.HasPrefix(got, fmt.Sprintf("(These are the latest %d. %d from before them are left out.)", kept, 100-kept)) {
		t.Fatalf("kept %d, %d units: %.120q", kept, units(got), got)
	}
}

// strictClient refuses what memory-api refuses.
type strictClient struct {
	*llm.FakeClient
	t *testing.T
}

func (c *strictClient) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	for _, m := range req.Messages {
		if n := apiUnits(m.Content); n > apiLimit {
			c.t.Errorf("a %s message of %d units goes out", m.Role, n)
			return llm.Response{}, &llm.Error{Class: llm.ErrorMalformed, Message: "content exceeds 65536 chars"}
		}
	}
	return c.FakeClient.Complete(ctx, req)
}

// The hearing of 2026-12-23: he reads the constable's long day, and gets to his ruling.
func TestHear_ALongRecordDoesNotEndTheSession(t *testing.T) {
	w, ctx, _ := courtTestWorld(t)
	client := &strictClient{t: t, FakeClient: llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{
			call("c1", "read_record", map[string]any{"person": "Constable Gideon Marsh", "from": "2026-12-22", "to": "2026-12-22", "kinds": []string{"talk"}}),
		}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{
			call("c2", "read_record", map[string]any{"person": "Constable Gideon Marsh", "from": "2026-12-22", "to": "2026-12-22", "kinds": []string{"talk"}, "part": 2}),
		}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{
			call("c3", "rule", map[string]any{"result": "no_case", "words": "Nothing is shown."}),
		}}},
	)}
	r := &Runner{ctx: ctx, w: w, client: client, records: &longRecords{lines: 250, width: 300}, notes: &fakeNotes{notes: map[string]string{}},
		lastAttempt: map[sim.CourtCaseID]time.Time{}}
	res, err := w.Send(sim.CourtCaseList())
	if err != nil {
		t.Fatal(err)
	}
	r.hear(res.([]*sim.CourtCase)[0])
	res, _ = w.Send(sim.CourtCaseList())
	if c := res.([]*sim.CourtCase)[0]; c.Status != sim.CourtCaseStatusRuled {
		t.Fatalf("the case is %s", c.Status)
	}
	msgs := client.Requests()[2].Messages
	if last := msgs[len(msgs)-1].Content; !strings.Contains(last, "part 2 of 2") || !strings.Contains(last, "line-00249 ") {
		t.Fatalf("the second part answered %.120q", last)
	}
}

// What the clerk adds to a full answer stays whole; the answer gives way.
func TestTell_AFullAnswerMakesRoomForTheClerk(t *testing.T) {
	s := &session{transcript: []llm.Message{{Role: llm.RoleTool, ToolCallID: "c1", Content: strings.Repeat("x", maxMessageUnits)}}}
	clerk := "The court sits. " + strings.Repeat("y", 3000)
	s.tell(clerk)
	got := s.transcript[0].Content
	if len(s.transcript) != 1 || units(got) > maxMessageUnits || !strings.HasSuffix(got, cutNote+"\n\n"+clerk) {
		t.Fatalf("%d messages, %d units", len(s.transcript), units(got))
	}
	s.tell(strings.Repeat("z", 2*maxMessageUnits))
	if n := units(s.transcript[0].Content); n > maxMessageUnits {
		t.Fatalf("%d units", n)
	}
	s = &session{}
	s.tell(strings.Repeat("z", 2*maxMessageUnits))
	if n := units(s.transcript[0].Content); n > maxMessageUnits {
		t.Fatalf("an opening of %d units", n)
	}
}
