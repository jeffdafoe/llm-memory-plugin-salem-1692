package perception

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// roads.go — "## The roads to other villages" (LLM-1545).
//
// That a road leads to Beverly, and on which side of the village, everybody knows. If it can
// be used, one sees only at its sign, or hears it from somebody (sim/road_news.go). The sign
// itself has only the name of the road.
//
// The section is not there on every turn, only when it matters: at the sign, when somebody
// speaks of that village, and for some hours after a sign has changed, for a subject who
// knows of it. Asked without having heard, he reads just that. Else
// the model makes up an answer.
//
// Without a road sign in the village there is nothing of it in any prompt.

// roadNewsFresh is how long a change is worth telling to others without being asked.
const roadNewsFresh = 12 * time.Hour

// RoadView is one road to another village as the subject knows it.
type RoadView struct {
	// Sign is what is written on the sign that the subject stands at, or "", and State how he
	// sees the road there, "The Beverly road is impassable", or "" when nothing is wrong with
	// it. The fields below are not used then.
	Sign, State string
	// Road is "Beverly road" and Side is where it leaves the village: "west".
	Road, Side string
	// NoRoad is the village to which there is no road yet. With Sign, those of that sign.
	NoRoad string
	// Heard is false when he knows nothing of how it is now.
	Heard bool
	Open  bool
	Again bool // it is open, and was impassable until not long ago
	Told  bool // somebody told him; false: he saw it at the sign
	// News: the sign has changed not long ago. Without a word about that the model answers a
	// question about the road, but never tells of it by itself.
	News bool
	When SightingWhen
	// Block is what lies on the road at its sign, as far as he knows (LLM-1629). "" also when
	// the road is impassable and nothing could be put there.
	Block sim.RoadBlockKind
}

// buildRoads reads the recent conversation and the warrants of the payload, so Build must
// call it after those are set.
func buildRoads(snap *sim.Snapshot, subject *sim.ActorSnapshot, p *Payload) []RoadView {
	if subject.Kind != sim.KindNPCStateful && subject.Kind != sim.KindNPCShared {
		return nil
	}
	signs := sim.RoadSigns(snap.VillageObjects)
	if len(signs) == 0 {
		return nil
	}
	var out []RoadView
	done := map[string]bool{} // villages that have their line
	if subject.InsideStructureID == "" {
		if sign := sim.NearestRoadSign(snap.VillageObjects, subject.Pos); sign != nil {
			v := RoadView{Sign: sim.RoadSignWords(sign, snap.KnownVillages), Road: sign.DisplayName, Open: noneShut(sign, snap.KnownVillages), NoRoad: sim.NoRoadTo(sign, snap.KnownVillages)}
			if !v.Open {
				v.State = sim.RoadState(sign, snap.KnownVillages)
			}
			v.Block = snap.BlockedRoads[sign.ID]
			out = append(out, v)
			for _, id := range sign.LeadsTo {
				done[id] = true
			}
		}
	}
	texts := conversationTexts(p)
	for _, sign := range signs {
		for _, id := range sign.LeadsTo {
			village := snap.KnownVillages[id]
			if done[id] || village.Name == "" {
				continue
			}
			done[id] = true
			news, heard := subject.RoadNews[id]
			fresh := !news.ChangedAt.IsZero() && snap.PublishedAt.Sub(news.ChangedAt) < roadNewsFresh
			named := slices.ContainsFunc(texts, func(text string) bool { return sim.NamesVillage(text, village.Name) })
			if village.NoRoad {
				if named {
					v := RoadView{NoRoad: village.Name, Side: sim.RoadDirection(snap.Terrain, sign)}
					if snap.BlockedRoads[sign.ID] == sim.RoadGrowth {
						v.Block = sim.RoadGrowth // it has always been so, and everybody knows it
					}
					out = append(out, v)
				}
				continue
			}
			if !fresh && !named {
				continue
			}
			v := RoadView{Road: village.Name + " road", Side: sim.RoadDirection(snap.Terrain, sign), Heard: heard}
			if heard {
				v.Open, v.Told, v.When = news.Open, news.Told, sightingWhen(snap, news.AsOf)
				v.Again, v.News = news.Open && fresh, fresh
				v.Block = news.Block
			}
			out = append(out, v)
		}
	}
	return out
}

// noneShut: no road of the sign is impassable. One that is not there yet does not count.
func noneShut(sign *sim.VillageObject, known map[string]sim.KnownVillage) bool {
	return !slices.ContainsFunc(sign.LeadsTo, func(id string) bool { return !known[id].Open && !known[id].NoRoad })
}

func renderRoads(b *strings.Builder, roads []RoadView) {
	if len(roads) == 0 {
		return
	}
	b.WriteString("## The roads to other villages\n")
	shut, unseen := false, false // unseen: nobody can say what lies there
	for _, v := range roads {
		if v.Sign != "" {
			fmt.Fprintf(b, "- You are at the signpost of the %s. It says: \"%s.\"", sanitizeInline(v.Road), sanitizeInline(v.Sign))
			if v.State != "" {
				fmt.Fprintf(b, " %s.", sanitizeInline(v.State))
			}
			if v.NoRoad != "" {
				fmt.Fprintf(b, " But there is no road to %s yet, and nobody can go there or come from there.", sanitizeInline(v.NoRoad))
			}
			if v.Block != "" {
				b.WriteString(" " + v.Block.Scene())
			}
			b.WriteString("\n")
			shut, unseen = shut || !v.Open || v.Block != "", unseen || !v.Open && v.Block == ""
			continue
		}
		if v.NoRoad != "" {
			fmt.Fprintf(b, "- There is no road to %s yet. A signpost for it stands in the %s, and nobody can go there or come from there.", sanitizeInline(v.NoRoad), v.Side)
			if v.Block != "" {
				b.WriteString(" " + v.Block.Short())
				shut = true
			}
			b.WriteString("\n")
			continue
		}
		fmt.Fprintf(b, "- The %s leaves the village to the %s. ", sanitizeInline(v.Road), v.Side)
		state := "impassable"
		switch {
		case v.Again:
			state = "open again"
		case v.Open:
			state = "open"
		}
		switch {
		case !v.Heard:
			b.WriteString("You have not heard whether it is open or impassable just now. One sees it at the signpost there.")
		case v.Told:
			fmt.Fprintf(b, "You were told that it is %s: somebody saw it at its signpost %s.", state, sightingWhenPhrase(v.When))
		default:
			fmt.Fprintf(b, "You saw at its signpost %s that it is %s.", sightingWhenPhrase(v.When), state)
		}
		if v.Block != "" {
			b.WriteString(" " + v.Block.Short())
		}
		if v.News {
			b.WriteString(" That is news here: others may not have heard it.")
		}
		b.WriteString("\n")
		shut, unseen = shut || v.Heard && !v.Open, unseen || v.Heard && !v.Open && v.Block == ""
	}
	switch {
	case shut && !unseen:
		b.WriteString("Nobody can go to that village by this road or come from there, for it is as bad for miles further out. " +
			"All the shovels of this village would make no mark on it, and nobody here is paid to try.\n")
	case shut:
		b.WriteString("While a road is impassable nobody can go to that village or come from there. What blocks it lies some miles out. " +
			"Nobody here has seen it, and nobody here can clear it or is paid to.\n")
	}
	b.WriteString("\n")
}
