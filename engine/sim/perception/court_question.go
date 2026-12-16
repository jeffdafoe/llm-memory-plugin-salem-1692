package perception

import (
	"fmt"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// court_question.go — LLM-1328. The prompt of a villager who has the turn before the
// court: the Magistrate calls on them, or asks the room and they are next. The turn is
// for that one thing, so it ends the prompt in place of the usual "weigh what's in
// front of you", and the tools are few (handlers/court_room_gating.go).
//
// The villagers run on a small model, which likes to agree with a question and to fill
// a gap with something made up. So the text asks for what they saw and heard, shows
// what others have said before, and makes "I do not know" and silence easy.

// CourtQuestionView is what the villager is asked.
type CourtQuestionView struct {
	*sim.CourtQuestionSnapshot
	// NeedUrgent: a need of their own presses them. They may go and see to it.
	NeedUrgent bool
}

// applyCourtQuestion sets the view, and takes out of this turn what has no place in it:
// a wake for a question that is over by now, and, unless they are in need, where to eat
// and rest.
func applyCourtQuestion(p *Payload, snap *sim.Snapshot, a *sim.ActorSnapshot) {
	if a.CourtQuestion != nil {
		p.CourtQuestion = &CourtQuestionView{CourtQuestionSnapshot: a.CourtQuestion, NeedUrgent: hasRedNeed(a, snap)}
		if !p.CourtQuestion.NeedUrgent {
			p.Satiation = nil
			p.RecoveryOptions = nil
		}
	}
	// A new list, because the caller keeps the old one.
	var kept []sim.WarrantMeta
	for _, w := range p.Warrants {
		if r, ok := w.Reason.(sim.CourtQuestionWarrantReason); ok && (a.CourtQuestion == nil || a.CourtQuestion.ID != r.ID) {
			continue
		}
		kept = append(kept, w)
	}
	p.Warrants = kept
}

// renderCourtTestimony writes what was said so far, in place of the last lines of the
// conversation: somebody who is asked about another person's words must see them.
func renderCourtTestimony(b *strings.Builder, v *CourtQuestionView, self sim.ActorID) {
	lines := v.Testimony
	// The question itself, when nobody has spoken since: it is the next section.
	if n := len(lines); n > 0 && sim.IsMagistrateActorID(lines[n-1].ID) && lines[n-1].Text == v.Text {
		lines = lines[:n-1]
	}
	if len(lines) == 0 {
		return
	}
	b.WriteString("## What has been said before the court\n")
	for i, l := range lines {
		if i == 1 && v.Gap {
			b.WriteString("(More was said here, some while ago.)\n")
		}
		text, _ := sanitizeText(l.Text, 0)
		if l.ID == self {
			fmt.Fprintf(b, "- You said: %s\n", text)
			continue
		}
		name := sanitizeInline(l.Name)
		if name == "" {
			name = "Someone"
		}
		fmt.Fprintf(b, "- %s said: %s\n", name, text)
	}
	b.WriteString("\n")
}

// renderCourtDealings writes the villager's own trades with those whom the matter concerns
// (LLM-1331), just above the question: without them the small model swears to whatever
// sounds kind. It says what changed hands, and the villager says what it means.
func renderCourtDealings(b *strings.Builder, dealings []sim.CourtDealings) {
	if len(dealings) == 0 {
		return
	}
	b.WriteString("## Your own dealings with those the matter concerns\n")
	b.WriteString("What passed between you and them, today and in the six days before. These you know for certain.\n")
	for _, d := range dealings {
		if d.More {
			fmt.Fprintf(b, "- Before these there were more dealings between you and %s in those days, but you cannot name each of them any more.\n", sanitizeInline(d.Name))
		}
		for _, line := range d.Lines {
			fmt.Fprintf(b, "- %s\n", sanitizeInline(line))
		}
	}
	b.WriteString("\n")
}

// renderCourtQuestion writes the question and how to answer it. It is the last thing in
// the prompt.
func renderCourtQuestion(b *strings.Builder, v *CourtQuestionView) {
	question, _ := sanitizeText(v.Text, 0)
	if v.Floor {
		b.WriteString("## The floor is yours\n")
		fmt.Fprintf(b, "The matter of the day has its ruling, and before he goes the Magistrate hears what people would bring him. He has said: \"%s\"\n", question)
		b.WriteString("Your turn has come. Most people here have nothing to bring him and let it pass, and nobody thinks less of them for it. " +
			"If there is something of your own that you have wanted him to know or to settle, or something wrong that you saw yourself, tell him plainly, and what you want of him. " +
			"What you only heard others say is nothing for him, and neither is a thing you are not sure of. If nothing comes to mind at once, there is nothing: let the next one have their turn.\n")
	} else if v.ToRoom && v.Ruled {
		b.WriteString("## The Magistrate asks the room\n")
		fmt.Fprintf(b, "He has given his ruling, and now he asks everyone here: \"%s\"\n", question)
		b.WriteString("Your turn has come. The ruling stands, whatever is said. Most people here have nothing to add, and he expects none from them. " +
			"If there is something you want to say to him, say it aloud. If not, let the next one have their turn.\n")
	} else if v.ToRoom {
		b.WriteString("## The Magistrate asks the room\n")
		fmt.Fprintf(b, "He asks everyone here: \"%s\"\n", question)
		b.WriteString("It is for anyone who knows something of it, and your turn has come. Most people here have nothing to add, and he expects none from them. " +
			"If you saw or heard something yourself that nobody has told yet, say it aloud. If not, let the next one have their turn.\n")
	} else if v.Ruled {
		b.WriteString("## The Magistrate gives you the word\n")
		fmt.Fprintf(b, "He has given his ruling, and now he has turned to you, and the room is quiet to hear you. He says: \"%s\"\n", question)
		b.WriteString("The ruling stands, whatever you say. If there is something you want to say to him about it, say it. You may also keep silent.\n")
	} else {
		b.WriteString("## The Magistrate calls on you\n")
		fmt.Fprintf(b, "He has turned to you, and the room is quiet to hear you. He says: \"%s\"\n", question)
		b.WriteString("Tell him what you saw with your own eyes and heard with your own ears. If you know a thing only because somebody told you, say who told you. " +
			"Do not guess, and do not agree to a thing only because he asks about it: \"I do not know\" is an honest answer. You may also keep silent.\n")
	}
	if v.NeedUrgent {
		b.WriteString("Your own need is urgent: a few words are enough, or go and see to it first (move_to).\n")
	}
	b.WriteString("To answer, call speak once, with all you have to say to him. To pass, call done() and say nothing.\n")
}

func renderCourtQuestionWarrantLine(n int, r sim.CourtQuestionWarrantReason, maxTextBytes int) (string, bool) {
	question, truncated := sanitizeText(r.Question, maxTextBytes)
	if r.Floor {
		return fmt.Sprintf("%d. The Magistrate has opened the floor, and it is your turn: \"%s\"\n", n, question), truncated
	}
	if r.ToRoom {
		return fmt.Sprintf("%d. The Magistrate asks everyone in the Meeting House: \"%s\"\n", n, question), truncated
	}
	return fmt.Sprintf("%d. Before the whole court, the Magistrate calls on you: \"%s\"\n", n, question), truncated
}
