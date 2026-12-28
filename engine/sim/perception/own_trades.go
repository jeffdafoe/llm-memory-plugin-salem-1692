package perception

import (
	"fmt"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// own_trades.go — "## Your own trades with those just named, this past week" (LLM-1601).
//
// When somebody names a person who is not here, the subject reads what they bought of
// that person or sold to them. Without it the model answers a question about a trade
// with whatever sounds right: Ezekiel Crane swore that he had sold no firewood, three
// hours after a carter had bought eleven bundles of him.
//
// The trigger is narrower than that of the sightings (sighting.go), whose name matching
// it shares: only what others have said since the subject's last turn, and the
// Magistrate's question. A name that stays in view in the recent conversation does not
// bring the list back on every turn.
//
// The trades are not in the snapshot. Build says who was named (NamedAbsent), the
// harness reads the record (handlers/own_trades.go), and WithOwnTrades brings the
// answer back.

// WithOwnTrades puts the subject's trades with the people named into the payload. Like
// WithOwnNotes, every Build of the turn has to be given them again.
func WithOwnTrades(trades []sim.CourtDealings) BuildOption {
	return func(o *buildOptions) {
		o.ownTrades = trades
	}
}

// buildNamedAbsent returns the people named to the subject on this turn who are not in the
// scene, in the order they were first named. In court it leaves out those whose dealings
// with the subject the question brings along (renderCourtDealings).
func buildNamedAbsent(snap *sim.Snapshot, subjectID sim.ActorID, subject *sim.ActorSnapshot, p *Payload) []sim.TradePartner {
	// A traveler has no rows of their own in the record.
	if subject.VisitorState != nil || (subject.Kind != sim.KindNPCStateful && subject.Kind != sim.KindNPCShared) {
		return nil
	}
	texts := append(speechSinceLastTurn(p), speechAfterTheWake(p)...)
	skip := presentActorIDs(p.Surroundings)
	skip[subjectID] = true
	if q := p.CourtQuestion; q != nil {
		texts = append(texts, q.Text)
		for _, d := range q.Dealings {
			// Not a traveler's: that list has only what the subject bought of them. What
			// they bought is on their own rows, which have no id (LoadDealings).
			if !sim.IsVisitorActorID(d.With) {
				skip[d.With] = true
			}
		}
	}
	if len(texts) == 0 {
		return nil
	}
	var out []sim.TradePartner
	for _, n := range namedActors(snap, texts) {
		if !skip[n.id] {
			out = append(out, sim.TradePartner{ID: n.id, Name: n.name, Traveler: n.traveler})
		}
	}
	return out
}

// speechAfterTheWake is what others said after the last thing that woke the subject, and
// before this prompt was built. It stands in the recent conversation only. The turn
// answers it and its own warrant is then dropped (discharged_keys.go), so no later turn
// has it as new.
//
// A line that woke nobody, because it was said to somebody else while the court sat or at
// a Tavern party, counts only if it comes after the wake. The subject owes it no answer.
func speechAfterTheWake(p *Payload) []string {
	var woken time.Time
	for _, w := range p.Warrants {
		if w.OccurredAt.After(woken) {
			woken = w.OccurredAt
		}
	}
	if woken.IsZero() {
		return nil // an ambient turn: nothing says which lines are new
	}
	var out []string
	for _, u := range p.RecentConversation {
		if !u.IsSelf && u.At.After(woken) {
			out = append(out, u.Text)
		}
	}
	return out
}

// renderOwnTrades writes the section. No sum, and nothing about what the lines mean.
func renderOwnTrades(b *strings.Builder, trades []sim.CourtDealings) {
	if len(trades) == 0 {
		return
	}
	b.WriteString("## Your own trades with those just named, this past week\n")
	b.WriteString("These you know for certain.\n")
	for _, d := range trades {
		if d.More {
			fmt.Fprintf(b, "- Before these there were more trades between you and %s in those days, but you cannot name each of them any more.\n", sanitizeInline(d.Name))
		}
		for _, line := range d.Lines {
			fmt.Fprintf(b, "- %s\n", sanitizeInline(line))
		}
	}
	b.WriteString("\n")
}
