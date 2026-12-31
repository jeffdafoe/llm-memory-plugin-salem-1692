package sim

import (
	"sort"
	"time"
)

// court_notices.go — LLM-706: the magistrates on the notice boards and the
// ticker.
//
// A pending case posts a neutral hearing notice — the parties and the sitting,
// never the complaint, which can name a suspect before the court has read
// anything. A ruling posts a short form of the outcome in the engine's words for
// CourtRulingNoticeDays (on the ticker for CourtRulingTickerTime); the
// magistrate's own words stay with the parties (they address them directly and run
// past a board line).
//
// Like the public-works lines, these are DERIVED from World.CourtCases, so they
// come back after a restart. Filing and ruling resync at once; the court runner
// resyncs every minute (SyncTownNotices) so a ruling leaves the boards when its
// days run out.

// TownNoticeLines is every pinned line the town puts on its boards: the public
// works (LLM-654) first, then the magistrates. Each notice is two lines, so a
// full board drops whole notices from the end (PostNoticeboardWithPinned).
func TownNoticeLines(w *World, now time.Time) []string {
	return append(PublicWorksNoticeLines(w), CourtNoticeLines(w, now)...)
}

// CourtNoticeLines returns two lines per pending case (oldest filing first),
// then two per ruling still inside its notice window (newest ruling first: a full
// board drops from the end, and the ruling to lose is the one the village has had
// longest to hear). The ticker keeps its own order (courtDocketForSnapshot).
func CourtNoticeLines(w *World, now time.Time) []string {
	var pending, ruled []*CourtCase
	for _, c := range w.CourtCases {
		switch {
		case c == nil || courtHearsNow(w, c):
		case c.Status == CourtCaseStatusPending:
			pending = append(pending, c)
		case courtRulingStands(c, now):
			ruled = append(ruled, c)
		}
	}
	sort.Slice(pending, func(i, j int) bool {
		if !pending[i].FiledAt.Equal(pending[j].FiledAt) {
			return pending[i].FiledAt.Before(pending[j].FiledAt)
		}
		return pending[i].ID < pending[j].ID
	})
	sort.Slice(ruled, func(i, j int) bool {
		if !ruled[i].RuledAt.Equal(ruled[j].RuledAt) {
			return ruled[i].RuledAt.After(ruled[j].RuledAt)
		}
		return ruled[i].ID < ruled[j].ID
	})
	var out []string
	live := courtLive(w)
	for _, c := range pending {
		out = append(out, courtHearingNoticeLines(c, w.Settings.CourtSittingTime, courtHeardAt(w, c.FiledAt), live)...)
	}
	for _, c := range ruled {
		out = append(out, courtRulingNoticeLines(c, live)...)
	}
	return out
}

// courtRulingStands reports whether a ruled case is still inside the notice
// window — on the boards and in the parties' standing line. The ticker's is
// shorter (CourtRulingTickerTime).
func courtRulingStands(c *CourtCase, now time.Time) bool {
	return c != nil && c.Status == CourtCaseStatusRuled && c.RuledAt.After(now.AddDate(0, 0, -CourtRulingNoticeDays))
}

// courtHearingNoticeLines names the sitting's date as well as its hour: a board
// line stands for days, so "at noon" alone does not say which noon. heard must
// be in the village's location (NextCourtSittingAfter returns it so). live: the
// Magistrate comes to the Meeting House (courtLive).
func courtHearingNoticeLines(c *CourtCase, sittingSpec string, heard time.Time, live bool) []string {
	if live {
		return []string{
			"The Magistrate comes to the Meeting House at " + CourtSittingPhrase(sittingSpec) + " on " + heard.Format("2 January") + " to hear a matter concerning " + joinCourtNames(courtPartyNames(c.Parties)) + ". All are welcome.",
			"His ruling will be posted here once given.",
		}
	}
	return []string{
		"A matter concerning " + joinCourtNames(courtPartyNames(c.Parties)) + " goes before the magistrates in Salem Town at " + CourtSittingPhrase(sittingSpec) + " on " + heard.Format("2 January") + ".",
		"Their word will be posted here once given.",
	}
}

func courtRulingNoticeLines(c *CourtCase, live bool) []string {
	who, they := "The magistrates in Salem Town have", "They"
	if live || c.InPerson {
		who, they = "The Magistrate has", "He"
	}
	return []string{
		who + " ruled on the matter concerning " + joinCourtNames(courtPartyNames(c.Parties)) + ".",
		courtRulingOutcome(c, they) + " The matter is closed.",
	}
}

func courtRulingOutcome(c *CourtCase, they string) string {
	switch c.Result {
	case CourtResultFoundFor:
		return they + " found for " + c.PartyName(c.FoundForID) + "."
	case CourtResultPay:
		line := they + " ordered " + c.PartyName(c.PayerID) + " to hand " + c.PartyName(c.PayeeID) + " " + coinCount(c.AmountOrdered) + "."
		// For a player who was away, this line is all that explains their purse (LLM-1329).
		if c.AmountPaid <= 0 {
			line += " There was no coin to hand over, and " + courtAsksNoMore(c) + "."
		} else if c.AmountPaid < c.AmountOrdered {
			line += " Only " + coinCount(c.AmountPaid) + " could be handed over, and " + courtAsksNoMore(c) + "."
		}
		return line
	case CourtResultNoSuchCharge:
		// Never name the charge: "witchcraft" posted beside a villager's name
		// would spread the accusation the court refused to hear.
		return they + " would not hear it."
	default:
		return they + " found no case."
	}
}

// CourtTickerLine is one court notice for the top ticker.
type CourtTickerLine struct {
	CaseID CourtCaseID
	Text   string
}

// courtFloorTickerText goes with the notice of a hearing on the ticker, which only players
// read (LLM-1329). The boards do not say it: villagers read those, and an invitation to
// bring a grievance would have them look for one.
const courtFloorTickerText = " When he has ruled, he hears what anyone would bring him."

// CourtRulingTickerTime is how long a ruling runs on the ticker (LLM-1671). It is
// shorter than CourtRulingNoticeDays: the ticker shows every notice in one scroll, so
// the rulings of three days crowd it.
const CourtRulingTickerTime = 24 * time.Hour

// CourtTickerLines lists the court notices as one ticker line each: the hearing
// notice's first line, or the whole ruling while its CourtRulingTickerTime lasts.
// Pure over the snapshot: its docket and recent rulings are already ordered
// (courtDocketForSnapshot), and PublishedAt is the clock.
//
// Nothing tells the client that a ruling's time here is over, because the boards do not
// change then. The line goes at the client's next read of the world.
func CourtTickerLines(s *Snapshot) []CourtTickerLine {
	var out []CourtTickerLine
	var told time.Time // the court whose floor was told of last; the docket is in order of time
	for _, e := range s.CourtDocket {
		line := CourtTickerLine{CaseID: e.Case.ID, Text: courtHearingNoticeLines(e.Case, s.CourtSittingTime, e.HeardAt, s.CourtLive)[0]}
		if s.CourtLive && s.CourtFloor && !e.HeardAt.Equal(told) {
			line.Text += courtFloorTickerText
			told = e.HeardAt
		}
		out = append(out, line)
	}
	for _, r := range s.CourtRecentRulings {
		if !r.Case.RuledAt.After(s.PublishedAt.Add(-CourtRulingTickerTime)) {
			continue
		}
		lines := courtRulingNoticeLines(r.Case, s.CourtLive)
		out = append(out, CourtTickerLine{CaseID: r.Case.ID, Text: lines[0] + " " + lines[1]})
	}
	return out
}

// SyncTownNotices resyncs the boards and the ticker against the clock. The court
// runner sends it each minute so a ruling comes down when its notice days run
// out; a no-op while nothing changed.
func SyncTownNotices(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		syncPublicWorksNews(w, now)
		return nil, nil
	}}
}
