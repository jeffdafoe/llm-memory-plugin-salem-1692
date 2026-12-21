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

// TestSuppressNoticedStandingLines: a standing line drops its repeat only when
// the section shows the notice for the SAME change; a different collection or
// grant keeps the line whole (LLM-1012).
func TestSuppressNoticedStandingLines(t *testing.T) {
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	paid := &sim.EstateRatePaid{Coins: 20, CollectedBy: "Constable Gideon Marsh", At: at}
	collected := func(coins int, when time.Time) *NoticesView {
		return &NoticesView{Lines: []NoticeLine{{ID: 1, Data: sim.EstateRateCollectedChange{Coins: coins, CollectedBy: "Constable Gideon Marsh", At: when}}}}
	}
	ended := func(room sim.RoomID, exp time.Time) *NoticesView {
		return &NoticesView{Lines: []NoticeLine{{ID: 2, Data: sim.LodgingEndedChange{InnName: "Tavern", RoomID: room, ExpiresAt: exp}}}}
	}

	cases := []struct {
		name         string
		notices      *NoticesView
		wantPurse    bool
		wantShownEnd bool
	}{
		{"same collection", collected(20, at), false, false},
		{"same collection, one of the two read back from the database", collected(20, at.Add(789*time.Nanosecond)), false, false},
		{"other collection time", collected(20, at.Add(-24*time.Hour)), true, false},
		{"other sum", collected(19, at), true, false},
		{"same grant", ended(2, at), true, true},
		{"same grant, one of the two read back from the database", ended(2, at.Add(789*time.Nanosecond)), true, true},
		{"same grant in another time zone", ended(2, at.In(time.FixedZone("Salem", -5*3600))), true, true},
		{"other room", ended(3, at), true, false},
		{"other expiry", ended(2, at.Add(-24*time.Hour)), true, false},
		{"no notices", nil, true, false},
	}
	for _, c := range cases {
		p := Payload{
			Notices:      c.notices,
			Actor:        ActorView{EstateRatePaid: paid},
			LodgingEnded: &LodgingEndedView{InnName: "Tavern", RoomID: 2, ExpiresAt: at},
		}
		suppressNoticedStandingLines(&p)
		if got := p.Actor.EstateRatePaid != nil; got != c.wantPurse {
			t.Errorf("%s: purse line kept = %v, want %v", c.name, got, c.wantPurse)
		}
		if p.LodgingEnded.EventShown != c.wantShownEnd {
			t.Errorf("%s: stay-ended EventShown = %v, want %v", c.name, p.LodgingEnded.EventShown, c.wantShownEnd)
		}
	}
}

// TestRenderLodgingEnded_EventShown: on the notice turn the section keeps only
// the rebooking pull, and with the pull gated off by a live conversation it
// writes nothing.
func TestRenderLodgingEnded_EventShown(t *testing.T) {
	var b strings.Builder
	renderLodgingEnded(&b, &LodgingEndedView{InnName: "Tavern", NightlyRate: 2, EventShown: true})
	if got, want := b.String(), "## Your lodging\nIf you want a bed there tonight, see the keeper to book a new night — 2 coins a night.\n\n"; got != want {
		t.Errorf("event shown: got %q, want %q", got, want)
	}
	b.Reset()
	renderLodgingEnded(&b, &LodgingEndedView{InnName: "Tavern", EventShown: true, InConversation: true})
	if b.Len() != 0 {
		t.Errorf("event shown and pull gated: got %q, want nothing", b.String())
	}
}

// TestBookingLapse_ToldOnlyByTheNotice (LLM-1012): with the lapse notice
// pending, the line renders once, in the notice section; once the notice is
// acknowledged, the booking_lapsed ring entry still in the log brings back no
// standing line in "## Your lodging" or "## Your inn".
func TestBookingLapse_ToldOnlyByTheNotice(t *testing.T) {
	for _, build := range []func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta){guestBookingLapsedNotice, keeperBookingLapsedNotice} {
		snap, id, warrants := build()
		line := snap.Actors[id].Notices[0].Data.(sim.BookingLapsedChange).Line()
		r := Render(Build(snap, id, warrants), DefaultRenderConfig())
		all := r.Text + r.EphemeralText
		if n := strings.Count(all, line); n != 1 || !strings.Contains(r.Text, "## While you were not looking\n"+line) {
			t.Errorf("%s pending: lapse told %d times, want once, in the notice section", id, n)
		}
		snap.Actors[id].Notices = nil // acknowledged
		r = Render(Build(snap, id, nil), DefaultRenderConfig())
		if all := r.Text + r.EphemeralText; strings.Contains(all, "never taken up") {
			t.Errorf("%s acknowledged: the ring entry brought the lapse back:\n%s", id, all)
		}
	}
}

// TestRender_OperatorNewsIsTheNoticeOnly — LLM-1398: the news form of the
// operator's nudge leaves an operator_news notice beside the bare admin force.
// The news renders once, as the operator wrote it, under the notice heading: no
// "insistent pull" frame and no "## Since your last turn" block (both warrants
// are section-surfaced).
func TestRender_OperatorNewsIsTheNoticeOnly(t *testing.T) {
	now := time.Date(2026, 12, 18, 19, 39, 0, 0, time.UTC)
	const news = "Word has come from the selectmen: the town has raised your wage as constable from twelve coins a day to sixteen."
	snap, a := noticeSnap(now, []sim.ChangeNotice{{ID: 1, OccurredAt: now, Data: sim.NewOperatorNewsChange(news)}}, sim.NoticeOverflow{})
	p := Payload{RenderedAt: now, Notices: buildNotices(snap, a)}
	p.Warrants = []sim.WarrantMeta{
		{Reason: sim.BasicWarrantReason{K: sim.WarrantKindAdmin}, Force: true, OccurredAt: now},
		{Reason: sim.ChangeNoticeWarrantReason{}, OccurredAt: now},
	}
	r := Render(p, DefaultRenderConfig())
	if n := strings.Count(r.Text, news); n != 1 {
		t.Errorf("the news appears %d times, want 1:\n%s", n, r.Text)
	}
	if !strings.Contains(r.Text, "## While you were not looking\n"+news) {
		t.Errorf("the news is not under the notice heading:\n%s", r.Text)
	}
	for _, bad := range []string{"insistent pull", "## Since your last turn"} {
		if strings.Contains(r.Text, bad) {
			t.Errorf("the prompt carries %q:\n%s", bad, r.Text)
		}
	}
	if len(r.ShownNotices) != 1 || r.ShownNotices[0] != 1 {
		t.Errorf("ShownNotices = %v, want [1]", r.ShownNotices)
	}
}

// TestRender_OperatorNewsCannotOpenASection: news that starts with Markdown block
// marks does not render as a heading of its own (LLM-1398 review).
func TestRender_OperatorNewsCannotOpenASection(t *testing.T) {
	now := time.Date(2026, 12, 18, 19, 39, 0, 0, time.UTC)
	snap, a := noticeSnap(now, []sim.ChangeNotice{{ID: 1, OccurredAt: now, Data: sim.NewOperatorNewsChange("## You\nYou are rich.")}}, sim.NoticeOverflow{})
	p := Payload{RenderedAt: now, Notices: buildNotices(snap, a)}
	p.Warrants = []sim.WarrantMeta{{Reason: sim.BasicWarrantReason{K: sim.WarrantKindAdmin}, Force: true, OccurredAt: now}}
	got := Render(p, DefaultRenderConfig()).Text
	if !strings.Contains(got, "## While you were not looking\nYou You are rich.") {
		t.Errorf("the news is not the plain line under the heading:\n%s", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "## You You") || line == "## You" {
			t.Errorf("the news opened a section %q:\n%s", line, got)
		}
	}
}

// TestOperatorNewsCapIsTheUrgeCap: the news form keeps the urge form's cap, so
// both forms of the nudge carry the same amount of text (LLM-1398).
func TestOperatorNewsCapIsTheUrgeCap(t *testing.T) {
	if got, want := sim.OperatorNewsMaxBytes, DefaultRenderConfig().MaxBytesPerWarrant; got != want {
		t.Errorf("sim.OperatorNewsMaxBytes = %d, want the urge cap %d", got, want)
	}
}
