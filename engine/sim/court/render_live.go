package court

import (
	"fmt"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// render_live.go — LLM-1321, what the Magistrate reads and says on a day when he comes
// to the village. He is told the situation as it is: an advanced model that knows how the
// day runs, and why, needs no list of rules for it.

// readingText opens the session, and readingNudge answers prose in this part of it.
const (
	readingText  = "You have the matter before you, in private. Read what you need of the record, then name the people you want at the Meeting House with summon."
	readingNudge = "The court has not sat yet, and nobody hears you. Read what you still need, then name the people you want there with summon; an empty list is fine."

	// noRulingAloud is said when the model has failed in front of the people.
	noRulingAloud = "The court gives no ruling on this matter today. It stays open, and word of the ruling will be sent."
)

// renderCourtDay explains how this court goes.
func renderCourtDay(day *sim.CourtDay, loc *time.Location) string {
	at := func(t time.Time) string {
		l := t.In(loc)
		return sim.ClockHourProse(l.Hour()*60 + l.Minute())
	}
	called := "at " + at(day.Calls)
	if day.Forced {
		called = "as soon as you have read"
	}
	return fmt.Sprintf(`## How the court goes today
You hear this matter in the village itself, not from afar. At %[1]s you come into the Meeting House and stand at the front, and whoever is there hears every word you say. To the villagers you are the Magistrate; they know no other name for you.

It goes in two parts, and this session holds both, so what you read now is still before you when the court sits.

First, now, in private: read the record as the matter needs, and say with summon whom you want in the room. The village is called %[2]s. The villagers have their own day, with work, hunger and sleep, and nobody is brought to court: they are told, and they decide. The call says whom the matter concerns and who brought it, never what the complaint says.

Then, at %[1]s, in the room: the complaint is read aloud in your voice, word for word as it was brought. You are told who is there, and you give your ruling with rule. Its words are spoken aloud as you write them, so write them to be heard by the people in front of you. Those the matter concerns who stayed away are sent the same words. This court has no questions and answers yet: the people listen, and cannot reply to you. Nobody's absence holds up the ruling, which rests on the record.

The court sits until %[3]s at the latest. Then the people go home, and a ruling given later is sent to those it concerns.

`, at(day.Sits), called, at(day.Closes))
}

// complaintAloud is how the Magistrate opens a matter in the room. The complaint is
// said as it was brought, so that the village hears what the court rules on.
func complaintAloud(c *sim.CourtCase, first bool) string {
	open := "The court turns to the next matter."
	if first {
		open = "The court is open."
	}
	return fmt.Sprintf("%s %s brings this complaint, concerning %s: \"%s\"", open, c.FiledByName, partyNames(c), strings.TrimSpace(c.Complaint))
}

// renderInRoom tells him that the court sits, and who is there. again: the session is a
// new one, because the first failed with the people in the room.
func renderInRoom(room sim.CourtRoomView, wanted []sim.CourtVillager, where map[sim.ActorID]string, again bool) string {
	var b strings.Builder
	if !room.Sitting {
		b.WriteString("The court is not sitting in the Meeting House any more, and nobody is there to hear you. Give your ruling all the same; it is sent to everyone the matter concerns.")
	} else {
		b.WriteString("The court sits. You stand at the front of the Meeting House, and the complaint has been read aloud.\n")
		here := map[sim.ActorID]bool{}
		var people []string
		for _, p := range room.People {
			here[p.ID] = true
			name := p.Name
			if p.Player {
				name += " (a newcomer)"
			}
			people = append(people, name)
		}
		if len(people) == 0 {
			b.WriteString("Nobody has come. The room is empty.\n")
		} else {
			b.WriteString("In the room: " + strings.Join(people, ", ") + ".\n")
		}
		for _, v := range wanted {
			if here[v.ID] {
				continue
			}
			switch where[v.ID] {
			case "coming":
				b.WriteString("You sent for " + v.Name + ", who is still on the way.\n")
			case "asleep":
				b.WriteString("You sent for " + v.Name + ", who is asleep.\n")
			default:
				b.WriteString("You sent for " + v.Name + ", who has not come.\n")
			}
		}
		b.WriteString("\nGive your ruling with rule; what you write in words is what they hear now.")
	}
	if again {
		b.WriteString(" You have nothing of the record in front of you: read what you need first.")
	} else {
		b.WriteString(" Some time has passed since you read the record, and you may look again at anything that could have changed.")
	}
	return b.String()
}
