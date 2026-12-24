package httpapi

import (
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// agent_resync.go — LLM-1201. What an actor is in the middle of, for a client
// that loads /agents after the live frame that announced it.

// mealDTO is a meal in progress. The fields are npc_meal_started's: credits is
// how many npc_meal_ended frames are still to come.
type mealDTO struct {
	Item        string `json:"item"`
	StructureID string `json:"structure_id"`
	Credits     int    `json:"credits"`
}

// agentMeal is the food the actor is eating, or nil. With two on the go, the one
// that fed them last.
func agentMeal(a *sim.ActorSnapshot) *mealDTO {
	var latest *sim.DwellCredit
	for _, c := range a.DwellCredits {
		if c == nil || c.Source != sim.DwellSourceItem || c.Kind == "" {
			continue
		}
		if latest == nil || c.LastCreditedAt.After(latest.LastCreditedAt) ||
			(c.LastCreditedAt.Equal(latest.LastCreditedAt) && c.Kind < latest.Kind) {
			latest = c
		}
	}
	if latest == nil {
		return nil
	}
	meal := &mealDTO{Item: string(latest.Kind), StructureID: string(latest.ObjectID)}
	for _, c := range a.DwellCredits {
		if c != nil && c.Source == sim.DwellSourceItem && c.Kind == latest.Kind && c.ObjectID == latest.ObjectID {
			meal.Credits++
		}
	}
	return meal
}

// agentDrinkingAt is the object the actor goes on drinking at, or "". The
// credit outlives their leaving by up to one period (the dwell tick finds them
// gone when it next comes due), so it counts only while they stand there: the
// outdoor half of the tick's own test (actorAtCreditObject).
func agentDrinkingAt(s *sim.Snapshot, a *sim.ActorSnapshot) string {
	if a.MoveDestKind != "" || a.InsideStructureID != "" {
		return ""
	}
	at := ""
	for _, c := range a.DwellCredits {
		if c == nil || c.Source != sim.DwellSourceObject || c.Attribute != "thirst" ||
			!sim.ActorAtObjectPin(s.VillageObjects, s.Assets, a.Pos, c.ObjectID) {
			continue
		}
		// Two wells in reach at once: the lower id, so every read agrees.
		if id := string(c.ObjectID); at == "" || id < at {
			at = id
		}
	}
	return at
}

// agentWalk is the rest of the walk the actor is on, in npc_walking's shape, or
// nil. The path starts on the actor's own tile; one who stepped off the path
// announced (round someone in the way) rejoins it at its nearest tile.
func agentWalk(id sim.ActorID, a *sim.ActorSnapshot) *walkWireDTO {
	if a.MoveDestKind == "" || len(a.WalkPath) == 0 {
		return nil
	}
	here := sim.GridPoint{X: a.Pos.X, Y: a.Pos.Y}
	nearest, best := 0, -1
	for i, p := range a.WalkPath {
		dx, dy := p.X-here.X, p.Y-here.Y
		if d := dx*dx + dy*dy; best < 0 || d <= best {
			nearest, best = i, d
		}
	}
	path := []tilePointDTO{{X: here.X, Y: here.Y}}
	for _, p := range a.WalkPath[nearest:] {
		if p != here {
			path = append(path, tilePointDTO{X: p.X, Y: p.Y})
		}
	}
	if len(path) < 2 {
		return nil
	}
	return &walkWireDTO{
		ID:          string(id),
		Path:        path,
		DestKind:    string(a.MoveDestKind),
		StructureID: string(a.MoveDestStructureID),
		ObjectID:    string(a.MoveDestObjectID),
		AttemptID:   uint64(a.WalkAttemptID),
	}
}
