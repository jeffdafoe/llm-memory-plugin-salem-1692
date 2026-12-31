package sim

import (
	"bytes"
	"encoding/json"
	"log"
	"strings"
	"testing"
	"time"
)

// home_fire_meter_internal_test.go — LLM-1581. The meter counts what the fire's own rule
// says, and changes nothing.

// meterWorld is a village at night with a house of each sort: the Scotts (one asleep, one
// up), the Wards (asleep), the Colbys (only scenery), the Coles (out), and John at home over
// the Tavern's hearth, which is lit.
func meterWorld(now time.Time) *World {
	w, _, hearth := frostTestWorld()
	hearth.HearthLitUntil = now.Add(12 * time.Hour)
	w.Structures = map[StructureID]*Structure{"scott": {ID: "scott", DisplayName: "Scott Residence"}}
	asleep := now.Add(8 * time.Hour)
	w.Actors = map[ActorID]*Actor{
		"joseph":    {ID: "joseph", Kind: KindNPCShared, LLMAgent: "a", HomeStructureID: "scott", InsideStructureID: "scott", SleepingUntil: &asleep},
		"constance": {ID: "constance", Kind: KindNPCShared, LLMAgent: "a", HomeStructureID: "scott", InsideStructureID: "scott"},
		"prudence":  {ID: "prudence", Kind: KindNPCStateful, LLMAgent: "b", HomeStructureID: "ward", InsideStructureID: "ward", SleepingUntil: &asleep},
		"ruth":      {ID: "ruth", Kind: KindDecorative, HomeStructureID: "colby", InsideStructureID: "colby"},
		"nathaniel": {ID: "nathaniel", Kind: KindNPCShared, LLMAgent: "a", HomeStructureID: "cole"},
		"john":      {ID: "john", Kind: KindNPCStateful, LLMAgent: "c", HomeStructureID: "tavern", InsideStructureID: "tavern"},
		// A player who is awake in the Wards' house does not keep Prudence's fire, nor her up.
		"wendy": {ID: "wendy", Kind: KindPC, LoginUsername: "wendy", HomeStructureID: "tent", InsideStructureID: "ward"},
	}
	return w
}

// meterLines runs f and returns the reports that it wrote to the log.
func meterLines(t *testing.T, f func()) []homeFireReport {
	t.Helper()
	var buf bytes.Buffer
	before := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(before)
	f()
	var out []homeFireReport
	for line := range strings.Lines(buf.String()) {
		_, text, ok := strings.Cut(line, homeFireLogPrefix)
		if !ok {
			continue
		}
		var r homeFireReport
		if err := json.Unmarshal([]byte(text), &r); err != nil {
			t.Fatalf("the line is no JSON: %v\n%s", err, line)
		}
		out = append(out, r)
	}
	return out
}

func TestMeterHomeFires_AnHour(t *testing.T) {
	now := time.Now().UTC()
	w := meterWorld(now)
	lines := meterLines(t, func() {
		for minute := range homeFireReportMinutes {
			switch minute {
			case 20: // the day begins, and Constance lies down
				w.Phase = PhaseDay
				until := now.Add(8 * time.Hour)
				w.Actors["constance"].SleepingUntil = &until
			case 50: // the Scotts' house is empty
				w.Actors["joseph"].InsideStructureID = ""
				w.Actors["constance"].InsideStructureID = ""
			}
			meterHomeFires(w, 1, now)
		}
	})
	if len(lines) != 1 {
		t.Fatalf("%d lines after an hour, want 1", len(lines))
	}
	if lines[0].Watched != homeFireReportMinutes {
		t.Errorf("watched = %d, want %d", lines[0].Watched, homeFireReportMinutes)
	}
	want := []homeFireCount{ // by id; the Tavern and the player's tent are not there
		{ID: "colby", Name: "colby", Fire: 60, Asleep: 0, Night: 20},
		{ID: "cole", Name: "cole", Fire: 0, Asleep: 0, Night: 0},
		{ID: "scott", Name: "Scott Residence", Fire: 50, Asleep: 30, Night: 20},
		{ID: "ward", Name: "ward", Fire: 60, Asleep: 60, Night: 20},
	}
	if len(lines[0].Homes) != len(want) {
		t.Fatalf("%d homes, want %d: %+v", len(lines[0].Homes), len(want), lines[0].Homes)
	}
	for i, got := range lines[0].Homes {
		if *got != want[i] {
			t.Errorf("home %d = %+v, want %+v", i, *got, want[i])
		}
	}
}

func TestMeterHomeFires_StartsAgainAfterALine(t *testing.T) {
	now := time.Now().UTC()
	w := meterWorld(now)
	lines := meterLines(t, func() {
		for range 2*homeFireReportMinutes + 59 {
			meterHomeFires(w, 1, now)
		}
	})
	if len(lines) != 2 {
		t.Fatalf("%d lines after 179 minutes, want 2", len(lines))
	}
	for i, line := range lines {
		for _, home := range line.Homes {
			if home.Fire > homeFireReportMinutes {
				t.Errorf("line %d: %s burned %d minutes of one hour", i, home.ID, home.Fire)
			}
		}
	}
	if w.homeFires.watched != 59 {
		t.Errorf("watched = %d after the second line, want 59", w.homeFires.watched)
	}
}

func TestMeterHomeFires_NoTimeCountsNothing(t *testing.T) {
	now := time.Now().UTC()
	w := meterWorld(now)
	meterHomeFires(w, 0, now)
	meterHomeFires(w, -5, now)
	if w.homeFires.watched != 0 || len(w.homeFires.homes) != 0 {
		t.Errorf("counted %d minutes for %d homes, want nothing", w.homeFires.watched, len(w.homeFires.homes))
	}
}
