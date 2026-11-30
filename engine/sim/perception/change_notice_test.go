package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// change_notice_test.go — LLM-1012: the notice section's build and render rules.

func noticeSnap(now time.Time, notices []sim.ChangeNotice, overflow sim.NoticeOverflow) (*sim.Snapshot, *sim.ActorSnapshot) {
	a := &sim.ActorSnapshot{Kind: sim.KindNPCStateful, DisplayName: "Ezekiel Crane", Notices: notices, NoticeOverflow: overflow}
	snap := &sim.Snapshot{PublishedAt: now, Actors: map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": a}}
	return snap, a
}

func endedAt(inn string) sim.LodgingEndedChange {
	return sim.LodgingEndedChange{InnName: inn, RoomID: 3}
}

func TestBuildNotices_OrderRetentionAndUnknownKinds(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	snap, a := noticeSnap(now, []sim.ChangeNotice{
		{ID: 5, OccurredAt: now.Add(-time.Hour), Data: endedAt("B")},
		{ID: 4, OccurredAt: now.Add(-2 * time.Hour), Data: endedAt("A")},
		{ID: 3, OccurredAt: now.Add(-sim.NoticeRetention - time.Minute), Data: endedAt("too old")},
		{ID: 6, OccurredAt: now.Add(-time.Minute), Data: nil},
	}, sim.NoticeOverflow{})
	v := buildNotices(snap, a)
	if v == nil || len(v.Lines) != 2 {
		t.Fatalf("lines = %+v, want the two live, known notices", v)
	}
	if v.Lines[0].ID != 4 || v.Lines[1].ID != 5 {
		t.Errorf("order = %d, %d; want oldest first (4, 5)", v.Lines[0].ID, v.Lines[1].ID)
	}

	var out RenderedPrompt
	var b strings.Builder
	renderNotices(&b, v, now, &out)
	if len(out.ShownNotices) != 2 || out.ShownNotices[0] != 4 || out.ShownNotices[1] != 5 {
		t.Errorf("ShownNotices = %v, want exactly the written lines [4 5]; a line never written must never be cleared", out.ShownNotices)
	}
}

func TestBuildNotices_ExpiredOverflowHidden(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	snap, a := noticeSnap(now, nil, sim.NoticeOverflow{ID: 9, Dropped: 4, At: now.Add(-sim.NoticeRetention - time.Minute)})
	if v := buildNotices(snap, a); v != nil {
		t.Errorf("an expired overflow marker alone still builds a section: %+v", v)
	}
}

func TestNoticesHeading(t *testing.T) {
	cases := []struct {
		asleep []bool
		want   string
	}{
		{[]bool{true, true}, "## While you slept\n"},
		{[]bool{false}, "## While you were not looking\n"},
		{[]bool{true, false}, "## While you slept or were not looking\n"},
		{nil, "## While you were not looking\n"},
	}
	for _, c := range cases {
		var lines []NoticeLine
		for _, s := range c.asleep {
			lines = append(lines, NoticeLine{Asleep: s})
		}
		if got := noticesHeading(lines); got != c.want {
			t.Errorf("asleep %v: heading %q, want %q", c.asleep, got, c.want)
		}
	}
}

// TestRender_NoticesThenBatch: with a real stimulus in the batch, the notices
// lead and "## Since your last turn" still renders, one blank line apart. With
// only the change_notice warrant, the generic block is left out.
func TestRender_NoticesThenBatch(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	snap, a := noticeSnap(now, []sim.ChangeNotice{{ID: 1, OccurredAt: now.Add(-time.Hour), Data: endedAt("the Tavern")}}, sim.NoticeOverflow{})
	p := Payload{RenderedAt: now, Notices: buildNotices(snap, a)}
	p.Warrants = []sim.WarrantMeta{
		{Reason: sim.ChangeNoticeWarrantReason{}},
		{Reason: sim.IdleBackstopWarrantReason{QuietDuration: 40 * time.Minute}},
	}
	got := Render(p, DefaultRenderConfig()).Text
	want := "## While you were not looking\nYour stay at the Tavern ended at checkout, and the room there is no longer yours. (1h ago)\n\n## Since your last turn\n"
	if !strings.Contains(got, want) {
		t.Errorf("notices and batch not joined as expected:\n%s", got)
	}

	p.Warrants = p.Warrants[:1]
	got = Render(p, DefaultRenderConfig()).Text
	if strings.Contains(got, "## Since your last turn") {
		t.Errorf("a batch of only change_notice still rendered the generic block:\n%s", got)
	}
}
