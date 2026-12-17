package sim

import (
	"log"
	"reflect"
	"slices"
	"strings"
	"time"
)

// change_notice.go — LLM-1012. The per-actor notice inbox: how a change made
// to an NPC outside its own turn reaches that NPC's prompt.
//
// A warrant alone cannot carry such a change. A sleeper is never admitted to a
// turn, a shelved actor's warrant cycle is evicted after MaxWarrantAge (90 s),
// and the action-log ring the "## What you've recently done" trail reads keeps
// a line for only 30 minutes. A sweep that moved an NPC's coins at checkout
// while it slept therefore left nothing in the prompt it woke to.
//
// A notice is held on the actor, apart from the warrant cycle, until a turn
// that showed it answers (CompleteReactorTick, terminalStatusAnswered). The
// change_notice warrant the inbox stamps only asks for a turn: perception
// renders every pending notice on whatever turn comes next, so a lost or
// evicted warrant delays a notice but never deletes it.
//
// Producers call RecordChangeNotice at the change. Each producer still writes
// its own action-log entry and durable row; the inbox writes neither, so a
// notice never doubles a memory row.
//
// The inbox outlives a restart (change_notice_store.go). It is saved at the DB
// checkpoint, together with the changes it tells of. A change that a crash undid
// leaves no notice. A notice that was saved, and read since the last DB checkpoint,
// is told a second time after a crash. It is not an audit ledger: it is bounded by age
// (NoticeRetention) and by count (MaxNoticesPerActor); a count overflow drops
// the oldest notice and leaves an explicit marker (NoticeOverflow).
//
// Notices never merge. A merged notice re-shows the part an earlier turn
// already saw, and every kind recorded today is a separate settlement with its
// own sum, a few per actor per day at most. A later kind that needs merging
// must define what an in-flight turn that showed the earlier version means.

// NoticeID is the unique delivery identity of one pending notice (or of the
// overflow marker). Minted from a per-run world counter (World.nextNoticeSeq),
// like the other per-run seq counters: world-goroutine only, first id 1,
// NoticeID(0) the unset sentinel. It is not saved: a saved notice gets a new id at
// the start, and no turn outlives a restart to acknowledge an old one.
type NoticeID uint64

// NoticeKind names the kind of change a notice reports: for logs, for the umbilical
// view, and for the saved row, whose data only the kind can explain. So the name of a
// kind must not change while rows with it can be in the table.
type NoticeKind string

// NoticeData is the typed payload of a notice. Closed at the sim package
// boundary by the unexported marker method, like WarrantReason. Every
// implementation is a plain value: no maps and no pointers, and any slice is
// copied when the payload is built and never changed after. A recorded notice
// is never edited, so the shallow copy CloneActor and the snapshot take is safe.
//
// A new kind needs its type in noticeKinds. Its JSON is its saved form, so each field
// has a tag.
type NoticeData interface {
	isNoticeData()
	Kind() NoticeKind
	// Line is the sentence the villager reads.
	Line() string
}

// ChangeNotice is one pending notice on an actor.
type ChangeNotice struct {
	ID NoticeID
	// OccurredAt is when the producer recorded the change, which is at the
	// change: every producer records in the same command that makes it. It
	// orders the section, oldest first, and bounds retention.
	OccurredAt time.Time
	// Asleep records whether the actor was asleep at OccurredAt. It picks the
	// section heading ("## While you slept" and its siblings).
	Asleep bool
	Data   NoticeData
}

// Kind returns the payload's kind, or "" for a notice with no payload.
func (n ChangeNotice) Kind() NoticeKind {
	if n.Data == nil {
		return ""
	}
	return n.Data.Kind()
}

// NoticeOverflow is the "more happened" marker: how many notices the count
// bound dropped since a turn last showed the marker. ID is a delivery id like
// a notice's, re-minted on every new drop, so a turn that showed an older count
// cannot clear a newer one. At is the latest drop; the marker ages out with
// NoticeRetention like a notice. Zero value = no overflow.
type NoticeOverflow struct {
	ID      NoticeID
	Dropped int
	At      time.Time
}

const (
	// NoticeRetention is how long an unacknowledged notice stays pending. An
	// actor that has taken no answering turn in two days is not helped by a
	// line about the day before yesterday.
	NoticeRetention = 48 * time.Hour

	// MaxNoticesPerActor bounds the pending list. Real volume is a handful a
	// day; the bound protects the prompt and memory from a runaway producer.
	MaxNoticesPerActor = 32
)

// NoticeExpired reports whether something that happened at `at` is past
// NoticeRetention at `now`. The one cutoff the world (pruning) and perception
// (render) share.
func NoticeExpired(at, now time.Time) bool {
	return now.Sub(at) > NoticeRetention
}

// nextNoticeSeq increments the per-run notice counter and returns the new id.
// World-goroutine only. First id is 1.
func (w *World) nextNoticeSeq() NoticeID {
	w.noticeSeq++
	return NoticeID(w.noticeSeq)
}

// actorAsleepAt is the sleeper test actorCanReactNow uses: the State enum or
// the authoritative SleepingUntil window, either one.
func actorAsleepAt(a *Actor, at time.Time) bool {
	if a.State == StateSleeping {
		return true
	}
	return a.SleepingUntil != nil && a.SleepingUntil.After(at)
}

// RecordChangeNotice adds a notice to an NPC's inbox and asks for a turn to
// deliver it. Call it at the change, on the world goroutine, with the change's
// time. Returns false, changing nothing, when there is no actor, the actor never
// takes a turn (a PC or a decorative, the warrant funnel's rule), or the payload
// is not a plain value of one of the noticeKinds with a line (DeliverableNotice): a
// notice that can never render could never be acknowledged either.
//
// Above MaxNoticesPerActor the earliest-recorded notice is dropped into the
// overflow marker, which gets a new id, and the drop is counted
// (World.NoticesDropped) and logged. Producers record at the change with the
// current time, so the earliest recorded is also the oldest the section shows.
func RecordChangeNotice(w *World, a *Actor, data NoticeData, at time.Time) bool {
	if w == nil || a == nil || !isAgentNPC(a) || !DeliverableNotice(data) {
		return false
	}
	pruneExpiredNotices(a, at)
	notice := ChangeNotice{
		ID:         w.nextNoticeSeq(),
		OccurredAt: at,
		Asleep:     actorAsleepAt(a, at),
		Data:       data,
	}
	// A fresh slice every time: a published snapshot may hold the previous one,
	// and a notice list is never edited in place.
	next := make([]ChangeNotice, 0, len(a.Notices)+1)
	next = append(next, a.Notices...)
	next = append(next, notice)
	if over := len(next) - MaxNoticesPerActor; over > 0 {
		next = next[over:]
		a.NoticeOverflow = NoticeOverflow{
			ID:      w.nextNoticeSeq(),
			Dropped: a.NoticeOverflow.Dropped + over,
			At:      at,
		}
		w.noticesDropped += uint64(over)
		log.Printf("sim/notice: inbox full for %s: dropped %d oldest notice(s), %d unacknowledged drops",
			a.DisplayName, over, a.NoticeOverflow.Dropped)
	}
	a.Notices = next
	requestNoticeTurn(w, a, at)
	return true
}

// DeliverableNotice reports whether data is a payload of one of the noticeKinds, with
// something to say. The inbox and perception both ask it. Comparing the types also
// refuses a nil, a typed nil and a pointer to a payload: a pointer has the methods of
// NoticeData too, but Line on a nil one would panic, and the code that looks for a kind
// looks for the plain value.
func DeliverableNotice(data NoticeData) bool {
	known := slices.ContainsFunc(noticeKinds, func(k NoticeData) bool {
		return reflect.TypeOf(k) == reflect.TypeOf(data)
	})
	return known && strings.TrimSpace(data.Line()) != ""
}

// cloneNotices copies the list for a clone or a snapshot. The elements are
// values whose payloads are never edited (NoticeData), so a shallow element
// copy is a full copy. nil stays nil.
func cloneNotices(ns []ChangeNotice) []ChangeNotice {
	if ns == nil {
		return nil
	}
	return append([]ChangeNotice(nil), ns...)
}

// HasPendingNotices reports whether the actor holds a notice or an overflow
// marker that no answering turn has shown yet.
func HasPendingNotices(a *Actor) bool {
	return a != nil && (len(a.Notices) > 0 || a.NoticeOverflow.ID != 0)
}

// pruneExpiredNotices drops notices, and the overflow marker, older than
// NoticeRetention at now.
func pruneExpiredNotices(a *Actor, now time.Time) {
	if a.NoticeOverflow.ID != 0 && NoticeExpired(a.NoticeOverflow.At, now) {
		a.NoticeOverflow = NoticeOverflow{}
	}
	keep := 0
	for _, n := range a.Notices {
		if !NoticeExpired(n.OccurredAt, now) {
			keep++
		}
	}
	if keep == len(a.Notices) {
		return
	}
	var next []ChangeNotice
	if keep > 0 {
		next = make([]ChangeNotice, 0, keep)
		for _, n := range a.Notices {
			if !NoticeExpired(n.OccurredAt, now) {
				next = append(next, n)
			}
		}
	}
	a.Notices = next
}

// requestNoticeTurn asks for a turn to deliver pending notices. It prunes
// expired ones first. With nothing left pending it also removes any
// change_notice warrant still in the open cycle — one carried forward from a
// failed turn after the last notice aged out, say — so an empty inbox never
// costs a turn.
//
// A sleeper gets no warrant: the reactor never interrupts sleep, a stamp would
// only age out, and wakeNPC asks again at the wake. Anyone awake, mid-turn
// included, gets one change_notice warrant through the normal funnel and every
// normal gate. A stamp during a turn opens a fresh cycle that fires after that
// turn completes, which is the follow-up turn a notice arriving mid-turn needs.
// One per open cycle: the warrant carries nothing (perception renders the inbox
// itself), so a second one would say nothing new.
//
// Callers: RecordChangeNotice; askNoticeTurnsOnLoad, for the saved notices; wakeNPC,
// ExpireEndedBreaks and endRestState (a shelve ending, after the shelve evicted the
// warrant); and CompleteReactorTick after every matching completion, because a turn that
// consumed the warrant without answering (failed after render) leaves its
// notices pending with nothing else to ask for the next turn — the idle
// backstop does not cover every actor (it skips visitors).
func requestNoticeTurn(w *World, a *Actor, now time.Time) {
	pruneExpiredNotices(a, now)
	if !HasPendingNotices(a) {
		pruneNoticeWarrants(a)
		return
	}
	if actorAsleepAt(a, now) {
		return
	}
	for _, m := range a.Warrants {
		if m.Kind() == WarrantKindChangeNotice {
			return
		}
	}
	tryStampWarrant(w, a, WarrantMeta{
		TriggerActorID: a.ID,
		Reason:         ChangeNoticeWarrantReason{},
		OccurredAt:     now,
	}, now)
}

// acknowledgeNotices clears the notices a completed turn showed. The caller
// (CompleteReactorTick) calls it only for a matching attempt that answered
// (terminalStatusAnswered): a failed, stale, cancelled or skipped turn
// acknowledges nothing. Only the shown ids are cleared, so a notice recorded
// after the turn's snapshot, or an overflow re-counted since, stays for the
// next turn. When nothing is left pending, a change_notice warrant still in the
// open cycle (stamped while the turn was in flight, for a notice the turn then
// showed) is pruned, so it does not cost a second turn with nothing to say.
func acknowledgeNotices(a *Actor, shown []NoticeID, now time.Time) {
	if len(shown) > 0 {
		seen := make(map[NoticeID]struct{}, len(shown))
		for _, id := range shown {
			seen[id] = struct{}{}
		}
		if a.NoticeOverflow.ID != 0 {
			if _, ok := seen[a.NoticeOverflow.ID]; ok {
				a.NoticeOverflow = NoticeOverflow{}
			}
		}
		var next []ChangeNotice
		for _, n := range a.Notices {
			if _, ok := seen[n.ID]; ok {
				continue
			}
			next = append(next, n)
		}
		a.Notices = next
	}
	pruneExpiredNotices(a, now)
	if !HasPendingNotices(a) {
		pruneNoticeWarrants(a)
	}
}

// pruneNoticeWarrants removes change_notice warrants from the open cycle. The
// cycle keeps its clock when other warrants remain (they are genuinely newer
// stimuli, the dischargeRenderedStimuli posture) and is cleared when none do.
func pruneNoticeWarrants(a *Actor) {
	if a.WarrantedSince == nil {
		return
	}
	kept := make([]WarrantMeta, 0, len(a.Warrants))
	for _, m := range a.Warrants {
		if m.Kind() == WarrantKindChangeNotice {
			continue
		}
		kept = append(kept, m)
	}
	if len(kept) == len(a.Warrants) {
		return
	}
	if len(kept) == 0 {
		clearWarrant(a)
		return
	}
	a.Warrants = kept
}

// NoticesDropped is the running count of notices the count bound dropped this
// run (LLM-1012), for /umbilical/state. World-goroutine read; the snapshot
// carries it for other goroutines (Snapshot.NoticesDropped).
func (w *World) NoticesDropped() uint64 {
	return w.noticesDropped
}
