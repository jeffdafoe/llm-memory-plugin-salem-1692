package perception

import (
	"sort"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// change_notice.go — LLM-1012 perception: the notice inbox section. Changes
// made to the NPC outside its own turn (sim.RecordChangeNotice) render here on
// every turn until a turn that showed them answers. The section sits in the
// durable stream, directly before "## Since your last turn": both are what the
// NPC should remember of the moment.
//
// The heading says whether the NPC slept through the changes, from each
// notice's Asleep flag (set at the change, not now):
//
//	all asleep  -> "## While you slept"
//	none asleep -> "## While you were not looking"
//	mixed       -> "## While you slept or were not looking"
//
// The mixed heading is time-neutral on purpose: an awake change can come just
// before bed and an asleep one after it, so "and since you woke" could be false.
// Oldest first. Each line
// is the producer's own sentence (the payload's Line) with the same "(6h ago)"
// stamp the warrant lines carry. Render records the ids it actually wrote
// (RenderedPrompt.ShownNotices); the harness hands exactly those to
// CompleteReactorTick to clear.

// NoticeLine is one notice as the section shows it.
type NoticeLine struct {
	ID         sim.NoticeID
	Text       string
	OccurredAt time.Time
	Asleep     bool
	// Data is the typed payload, kept so a standing line in another section
	// can tell whether this notice reports the same change it does.
	Data sim.NoticeData
}

// NoticesView is the section's content. nil when nothing is pending.
type NoticesView struct {
	Lines []NoticeLine
	// OverflowID is the overflow marker's delivery id; 0 when the inbox bound
	// dropped nothing unacknowledged.
	OverflowID sim.NoticeID
}

// noticeOverflowLine is the "more happened" marker: the bound dropped older
// changes the NPC will not be told about one by one.
const noticeOverflowLine = "More happened than you can call to mind just now."

// noticeLineText returns the sentence for one payload, or "" for a kind this
// build does not know how to say (never shown, never acknowledged). The cases
// are the kinds sim.RecordChangeNotice accepts (sim.deliverableNotice), so a
// recorded notice always has a line; a new kind is added in both places.
func noticeLineText(d sim.NoticeData) string {
	switch c := d.(type) {
	case sim.BookingLapsedChange:
		return c.Line()
	case sim.LaborUnpaidChange:
		return c.Line()
	case sim.LaborLapsedChange:
		return c.Line()
	case sim.EstateRateCollectedChange:
		return c.Line()
	case sim.LodgingEndedChange:
		return c.Line()
	case sim.OrderLapsedChange:
		return c.Line()
	case sim.OrderReadyChange:
		return c.Line()
	case sim.OrderErrandFailedChange:
		return c.Line()
	case sim.OrderBroughtChange:
		return c.Line()
	default:
		return ""
	}
}

// buildNotices reads the subject's pending notices off the snapshot. A notice
// past sim.NoticeRetention at the snapshot clock is left out (the world prunes
// it at its next record, wake or completion), as is the overflow marker past
// it. Oldest first; ties by id. Pure over the snapshot.
func buildNotices(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot) *NoticesView {
	if snap == nil || actorSnap == nil {
		return nil
	}
	now := snap.PublishedAt
	var v NoticesView
	if o := actorSnap.NoticeOverflow; o.ID != 0 && !sim.NoticeExpired(o.At, now) {
		v.OverflowID = o.ID
	}
	for _, n := range actorSnap.Notices {
		if sim.NoticeExpired(n.OccurredAt, now) {
			continue
		}
		text := sanitizeInline(noticeLineText(n.Data))
		if text == "" {
			continue
		}
		v.Lines = append(v.Lines, NoticeLine{ID: n.ID, Text: text, OccurredAt: n.OccurredAt, Asleep: n.Asleep, Data: n.Data})
	}
	if len(v.Lines) == 0 && v.OverflowID == 0 {
		return nil
	}
	sort.SliceStable(v.Lines, func(i, j int) bool {
		if !v.Lines[i].OccurredAt.Equal(v.Lines[j].OccurredAt) {
			return v.Lines[i].OccurredAt.Before(v.Lines[j].OccurredAt)
		}
		return v.Lines[i].ID < v.Lines[j].ID
	})
	return &v
}

// noticeShown reports whether the section shows a notice whose payload match
// accepts. Every line buildNotices keeps is rendered, so "in the view" is "in
// the prompt".
func noticeShown(v *NoticesView, match func(sim.NoticeData) bool) bool {
	if v == nil {
		return false
	}
	for _, l := range v.Lines {
		if match(l.Data) {
			return true
		}
	}
	return false
}

// suppressNoticedStandingLines leaves out of a standing line what this turn's
// notice section already says. Two standing lines outlast their notice on
// purpose (LLM-1012), and each is matched to its notice by the identity of the
// change, so a newer or different change keeps its line:
//
//   - the estate-rate purse line in "## You" (the same collection: coins and
//     time) is dropped for the turn;
//   - the "## Your lodging" stay-ended line (the same grant: room and expiry)
//     drops its first sentence and keeps the rebooking pull.
func suppressNoticedStandingLines(p *Payload) {
	if p.Notices == nil {
		return
	}
	if paid := p.Actor.EstateRatePaid; paid != nil && noticeShown(p.Notices, func(d sim.NoticeData) bool {
		c, ok := d.(sim.EstateRateCollectedChange)
		return ok && c.Matches(paid)
	}) {
		p.Actor.EstateRatePaid = nil
	}
	if ended := p.LodgingEnded; ended != nil && noticeShown(p.Notices, func(d sim.NoticeData) bool {
		c, ok := d.(sim.LodgingEndedChange)
		return ok && c.RoomID == ended.RoomID && c.ExpiresAt.Equal(ended.ExpiresAt)
	}) {
		ended.EventShown = true
	}
}

// noticesHeading picks the heading from the lines' Asleep flags. With only the
// overflow marker there is nothing to tell the two apart, so the neutral one.
func noticesHeading(lines []NoticeLine) string {
	asleep, awake := 0, 0
	for _, l := range lines {
		if l.Asleep {
			asleep++
		} else {
			awake++
		}
	}
	switch {
	case asleep > 0 && awake == 0:
		return "## While you slept\n"
	case asleep > 0:
		return "## While you slept or were not looking\n"
	default:
		return "## While you were not looking\n"
	}
}

// renderNotices writes the section and records, in out.ShownNotices, the id of
// every line it wrote and of the overflow marker when written. Content-gated: a
// nil view writes nothing. No trailing blank line: Render adds the separator
// only when "## Since your last turn" follows.
func renderNotices(b *strings.Builder, v *NoticesView, renderedAt time.Time, out *RenderedPrompt) {
	if v == nil || (len(v.Lines) == 0 && v.OverflowID == 0) {
		return
	}
	b.WriteString(noticesHeading(v.Lines))
	if v.OverflowID != 0 {
		b.WriteString(noticeOverflowLine + "\n")
		out.ShownNotices = append(out.ShownNotices, v.OverflowID)
	}
	for _, l := range v.Lines {
		line := l.Text
		if stamp := AgoPhrase(l.OccurredAt, renderedAt); stamp != "" {
			line += " (" + stamp + ")"
		}
		b.WriteString(line + "\n")
		out.ShownNotices = append(out.ShownNotices, l.ID)
	}
}
