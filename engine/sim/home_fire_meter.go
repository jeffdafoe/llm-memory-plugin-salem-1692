package sim

import (
	"cmp"
	"encoding/json"
	"log"
	"slices"
	"time"
)

// home_fire_meter.go — LLM-1581, step 1. How long the fires in the homes burn, before
// they are to burn firewood. It only counts and writes to the log: nothing in the village
// reads it. When the fires do burn wood, it can go.
//
// Every ten minutes it writes one line of JSON:
//
//	sim/home_fire: {"watched":10,"homes":[{"id":"…","name":"Scott Residence","fire":7,"asleep":2,"night":5},…]}
//
// The counts are in memory, so a restart loses up to ten minutes. The restarts come in the
// daytime, many on some days, and a sum over all lines would then have too much night in
// it. So take the share of fire / watched for each hour of the day by itself, by the time
// of the line, and add up the 24 shares: that is the hours of fire in a day.
//
// "watched" is one number for all homes. A home that gets its first villager, or loses its
// last one, within the ten minutes is a little wrong in that one line.

// homeFireReportMinutes is how many minutes one line in the log is about.
const homeFireReportMinutes = 10

// homeFireLogPrefix starts the line, for whoever looks for it.
const homeFireLogPrefix = "sim/home_fire: "

// homeFireCount is one home's minutes since the last line.
type homeFireCount struct {
	ID   StructureID `json:"id"`
	Name string      `json:"name"`
	// Fire is how long the fire burned.
	Fire int `json:"fire"`
	// Asleep is the part of Fire in which every villager in the house who can sleep was
	// asleep. The people who are only scenery never sleep, so they do not count here; a
	// house with nobody else in it has 0, and Night has to serve for it.
	Asleep int `json:"asleep"`
	// Night is the part of Fire that was in the night phase.
	Night int `json:"night"`
}

// homeFireReport is the line in the log.
type homeFireReport struct {
	Watched int              `json:"watched"`
	Homes   []*homeFireCount `json:"homes"`
}

// homeFireMeter is what is counted and not written yet. The zero value is ready for use.
type homeFireMeter struct {
	watched int
	homes   map[StructureID]*homeFireCount
}

// MeterHomeFires returns a Command that counts elapsedMinutes of fire for every home whose
// fire burns now, and writes the line when homeFireReportMinutes are full. Driven once a minute by
// RunColdTicker.
func MeterHomeFires(elapsedMinutes int) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			meterHomeFires(w, elapsedMinutes, time.Now().UTC())
			return nil, nil
		},
	}
}

// meterHomeFires is MeterHomeFires at the instant now.
func meterHomeFires(w *World, elapsedMinutes int, now time.Time) {
	if elapsedMinutes <= 0 {
		return
	}
	m := &w.homeFires
	if m.homes == nil {
		m.homes = make(map[StructureID]*homeFireCount)
	}
	m.watched += elapsedMinutes
	for member := range w.household() {
		// Every villager's home gets a line, also one whose fire is out all the time. A home over
		// a hearth is not under this rule: its fire is fed with wood already.
		home := member.Home
		if !member.Villager || home == "" || m.homes[home] != nil || IsHearth(w.VillageObjects[VillageObjectID(home)]) {
			continue
		}
		m.homes[home] = &homeFireCount{ID: home, Name: structureLabel(w, home)}
	}
	for id, count := range m.homes {
		// The zero rules: how long a fire is wanted, also where there is no wood for it.
		if !HomeFireBurns(w.VillageObjects, id, HomeWoodRules{}, w.household()) {
			continue
		}
		count.Fire += elapsedMinutes
		if houseAsleep(w, id, now) {
			count.Asleep += elapsedMinutes
		}
		if w.Phase == PhaseNight {
			count.Night += elapsedMinutes
		}
	}
	if m.watched >= homeFireReportMinutes {
		m.report()
	}
}

// houseAsleep reports whether every villager in the house who can sleep is asleep, and
// there is one. Players do not count: they do not keep a home's fire.
func houseAsleep(w *World, id StructureID, now time.Time) bool {
	sleeper := false
	for _, a := range w.Actors {
		if a == nil || a.InsideStructureID != id || a.Kind == KindPC || !ActorIsDriven(a) {
			continue
		}
		if !actorAsleepAt(a, now) {
			return false
		}
		sleeper = true
	}
	return sleeper
}

// report writes the line and starts again from nothing.
func (m *homeFireMeter) report() {
	line := homeFireReport{Watched: m.watched, Homes: make([]*homeFireCount, 0, len(m.homes))}
	for _, count := range m.homes {
		line.Homes = append(line.Homes, count)
	}
	// A map has no order of its own; by id, two lines can be compared.
	slices.SortFunc(line.Homes, func(a, b *homeFireCount) int { return cmp.Compare(a.ID, b.ID) })
	*m = homeFireMeter{}
	text, err := json.Marshal(line)
	if err != nil {
		log.Printf("sim/home_fire: the report could not be written: %v", err)
		return
	}
	log.Printf("%s%s", homeFireLogPrefix, text)
}
