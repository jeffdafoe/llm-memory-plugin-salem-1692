package court

import (
	"fmt"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// render_live.go — LLM-1321 and LLM-1327, what the Magistrate reads and says on a day
// when he comes to the village. He is told the situation as it is, and why: an advanced
// model that knows how the day runs, and who the villagers are, needs no list of rules.

// readingText opens the session, and readingNudge answers prose in this part of it.
// courtNudge does that in the room.
const (
	readingText  = "You have the matter before you, in private. Read what you need of the record, then name the people you want at the Meeting House with summon. The tools with which you speak, hear people and rule are for the time when the court sits."
	readingNudge = "The court has not sat yet, and nobody hears you. Read what you still need, then name the people you want there with summon; an empty list is fine."
	courtNudge   = "Nobody has heard that: only what you do with a tool reaches the room. The court is waiting on you."
)

// What he is told when something changes in the room.
const (
	secondSession = "This is a second session on the same matter: the first one broke off, and the people have waited. You have nothing of the record in front of you, so read what you need."
	openedForHim  = "The people have waited, so the clerk has opened the court, and the complaint has been read aloud in your voice. The court is yours."
	courtRisen    = "The court's time is up. You have left the Meeting House, and the people are free to go. Give your ruling all the same; it is sent to everyone the matter concerns. You may look at the record once more before it."
)

// What he says when he has no words of his own: the end of a court he did not close, a
// matter on which his model has failed, and the same with other matters waiting.
const (
	closedAloud        = "The court is closed."
	noRulingAloud      = "The court gives no ruling on this matter today. It stays open, and word of the ruling will be sent."
	noMoreRulingsAloud = "The court hears nothing more today. What has no ruling yet stays open, and word of the ruling will be sent."
)

// renderCourtDay explains how this court goes.
func renderCourtDay(day *sim.CourtDay, loc *time.Location) string {
	called := "at " + clockProse(day.Calls, loc)
	if day.Forced {
		called = "as soon as you have read"
	}
	theEnd, floor := "a word from those it concerns, if they want one, and your own last words, which close the court.", ""
	if day.Pace.Floor {
		theEnd = "a word from those it concerns, if they want one;\n- the open floor, for anyone else who would bring you something;\n- your own last words, which close the court."
		floor = renderFloorDay(day.Pace)
	}
	return fmt.Sprintf(`## How the court goes today
You hear this matter in the village itself, not from afar. At %[1]s you come into the Meeting House and stand at the front, and whoever is there hears every word you say. To the villagers you are the Magistrate; they know no other name for you.

It goes in two parts, and this session holds both, so what you read now is still before you when the court sits.

First, now, in private: read the record as the matter needs, and say with summon whom you want in the room. The village is called %[2]s. The villagers have their own day, with work, hunger and sleep, and nobody is brought to court: they are told, and they decide. The call says whom the matter concerns and who brought it, never what the complaint says.

Then, at %[1]s, in the room. If people are still on the road you wait for them a few minutes. From there on you run the court; the clerk only reads the complaint and keeps the time. Your first words open the court, and right after them the complaint is read aloud in your voice, word for word as it was brought. What comes next is for you to decide. A good session often has this shape:

- the one who brought the matter says what they saw themselves, and what they only heard;
- each of those it concerns is heard, and asked again where something does not fit;
- then those who can bear witness, and a question to the whole room;
- a quiet moment, in which you weigh it and look once more at the record;
- the ruling, with what you have to say to each person;
- %[4]s

Leave out what the matter does not need, call on somebody twice, change the order. A plain matter may be short. People have come to see this, and for the village it is an event: let it have its time, but nobody minds a court that knows what it wants.

### Those you speak with
The villagers are played by a small language model. Asked about a thing in detail, they tend to agree with it, and from then on they remember what the question told them. "What did you see?" tells you more than a question that carries its answer. What somebody says in court proves that it was said. What happened is in the record, and you can read it between two answers and hold it against what you were told. Newcomers are real people at a keyboard: they may speak up at any time, and need a minute to answer.

Everyone in the room hears all of it, and what you say of somebody becomes village talk.

### The ruling
It counts in the moment you give it with rule, and cannot be taken back. Its words are spoken aloud as you write them, so write them to be heard by the people in front of you. They may be longer than the few sentences of a ruling that is sent, when you have something to say to each of them. Those it concerns who are not there are sent the same words. Nobody's absence or silence holds it up, for it rests on the record. On a day like this the ruling does not end the hearing: you can still hear people after it, and you finish with close_court.
%[5]s
The court sits until %[3]s at the latest. Every answer you get tells you the time, and you are told when to come to your ruling. If the time runs out before it, the people go home, and the ruling you give then is sent to those it concerns.

`, clockProse(day.Sits, loc), called, clockProse(day.Closes, loc), theEnd, floor)
}

// clockProse is a moment as the village says it ("noon", "12:20 in the afternoon").
func clockProse(t time.Time, loc *time.Location) string {
	l := t.In(loc)
	return sim.ClockHourProse(l.Hour()*60 + l.Minute())
}

// complaintAloud is the complaint as it is read to the people: as it was brought, so that
// the village hears what the court rules on.
func complaintAloud(c *sim.CourtCase) string {
	return fmt.Sprintf("%s brings this complaint, concerning %s: %s", c.FiledByName, strings.Join(c.Concerning(), ", "), sim.QuoteWords(c.Complaint))
}

// renderPeople lists who is in the room.
func renderPeople(people []sim.CourtPerson) string {
	if len(people) == 0 {
		return "Nobody is in the room."
	}
	return "In the room: " + personNames(people) + "."
}

func personNames(people []sim.CourtPerson) string {
	names := make([]string, 0, len(people))
	for _, p := range people {
		names = append(names, personName(people, p.ID, p.Name))
	}
	return strings.Join(names, ", ")
}

// renderInRoom tells him that the court sits, and who is there. said is what was said in
// a first session on the matter that broke off.
func renderInRoom(there sim.CourtAttendance, wanted []sim.CourtVillager, h *hearing, said []sim.CourtLine) string {
	if !there.Room.Presides() {
		return "The court is not sitting in the Meeting House any more, and nobody is there to hear you. Give your ruling all the same; it is sent to everyone the matter concerns. You may look again at the record before it."
	}
	var b strings.Builder
	b.WriteString("The court sits, and you stand at the front of the Meeting House. ")
	if !h.first {
		b.WriteString("This matter is the next one before it. ")
	}
	b.WriteString(renderPeople(there.Room.People) + "\n")
	here := map[sim.ActorID]bool{}
	for _, p := range there.Room.People {
		here[p.ID] = true
	}
	for _, v := range wanted {
		if here[v.ID] {
			continue
		}
		switch there.Where[v.ID] {
		case "coming":
			b.WriteString("You sent for " + v.Name + ", who is still on the way.\n")
		case "asleep":
			b.WriteString("You sent for " + v.Name + ", who is asleep.\n")
		default:
			b.WriteString("You sent for " + v.Name + ", who has not come.\n")
		}
	}
	if len(said) > 0 {
		b.WriteString("\nWhat has been said before the court on this matter:\n")
		for _, l := range said {
			fmt.Fprintf(&b, "- %s: %s\n", personName(there.Room.People, l.ID, l.Name), sim.QuoteWords(l.Text))
		}
	}
	if h.more > 0 {
		b.WriteString("\nAnother matter waits after this one, so each has its share of the time.\n")
	}
	if h.read {
		b.WriteString("\nThe complaint has been read aloud, and the court is yours.")
	} else {
		b.WriteString("\nThe people are waiting for your first words. Open the matter with say; the complaint is read aloud right after it.")
	}
	return b.String()
}

// renderTime tells him the village time, how long he has, and, when it is time, what is
// left to do.
func renderTime(h *hearing, now time.Time, loc *time.Location, ruled bool) string {
	at := "It is " + clockProse(now, loc) + "."
	if ruled && h.pace.Floor && h.more == 0 {
		return at + renderFloorTime(h, loc)
	}
	if ruled {
		return at + " The ruling is given. Hear those it concerns if they have something to say, then close the court with close_court. At " +
			clockProse(h.closeBy, loc) + " it is closed for you."
	}
	if h.final {
		return at + fmt.Sprintf(" There is no time left for questions. Give your ruling now with rule; you have %d more steps in all, if you must look at the record first.", h.left)
	}
	if h.more > 0 {
		at += " This matter has until " + clockProse(h.end, loc) + "."
	} else {
		at += " The court sits until " + clockProse(h.end, loc) + "."
	}
	// A short court would otherwise be told to hurry from the beginning.
	lead := min(h.pace.RulingLead, h.end.Sub(h.begins)/3)
	if h.end.Sub(now) <= lead {
		at += " The time is running out: come to your ruling."
	} else if left := h.roundLimit - h.rounds; left <= roundsWarning {
		at += fmt.Sprintf(" You have %d more steps before you must rule: come to your ruling.", left)
	}
	return at
}

// renderComings says who has come in and who has gone out since the last look.
func renderComings(before, now []sim.CourtPerson) string {
	missing := func(from, in []sim.CourtPerson) string {
		there := map[sim.ActorID]bool{}
		for _, p := range in {
			there[p.ID] = true
		}
		var out []sim.CourtPerson
		for _, p := range from {
			if !there[p.ID] {
				out = append(out, p)
			}
		}
		return personNames(out)
	}
	text := ""
	if came := missing(now, before); came != "" {
		text += "\nCome in since: " + came + "."
	}
	if went := missing(before, now); went != "" {
		text += "\nGone out since: " + went + "."
	}
	return text
}

// renderReply is what came of a question, or of the floor.
func renderReply(r sim.CourtReply) string {
	var lines []string
	byOutcome := map[sim.CourtOutcome][]string{}
	for _, a := range r.Answers {
		name := personName([]sim.CourtPerson{a.Who}, a.Who.ID, a.Who.Name)
		if a.Outcome == sim.CourtAnswered {
			// A newcomer types what he likes, line breaks too: on one line and in quote
			// marks, it cannot pass for the answer of somebody else (LLM-1450).
			lines = append(lines, name+": "+sim.QuoteWords(strings.Join(a.Words, " ")))
			continue
		}
		byOutcome[a.Outcome] = append(byOutcome[a.Outcome], name)
	}
	if r.Floor && len(lines) == 0 {
		lines = append(lines, "Nobody has brought you anything.")
	} else if r.To == nil && len(lines) == 0 {
		lines = append(lines, "Nobody in the room had anything to say.")
	}
	for _, o := range []struct {
		outcome sim.CourtOutcome
		text    string
	}{
		{sim.CourtPassed, "Had the word and kept silent"},
		{sim.CourtSilent, "No answer came from"},
		{sim.CourtLeft, "Went out without an answer"},
		{sim.CourtAsleep, "Fell asleep"},
	} {
		if names := byOutcome[o.outcome]; len(names) > 0 {
			lines = append(lines, o.text+": "+strings.Join(names, ", ")+".")
		}
	}
	if r.Floor && len(r.NotAsked) > 0 {
		lines = append(lines, "Still to have the floor: "+personNames(r.NotAsked)+". Go on with hear_floor when you have answered.")
	} else if r.Floor {
		lines = append(lines, "Everybody in the room has had the floor.")
	} else if r.To == nil && len(r.NotAsked) > 0 {
		lines = append(lines, "Not asked, for want of time or because others had said enough: "+personNames(r.NotAsked)+".")
	}
	if r.End == sim.CourtEndOver {
		lines = append(lines, "The court's time was up before more could be said.")
	}
	return strings.Join(lines, "\n")
}
