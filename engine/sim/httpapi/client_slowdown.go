package httpapi

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// client_slowdown.go — LLM-1630. The Godot client saves a "slowdown" event when
// the game gets slow for its player, with the place where they were
// (client/scripts/slowdown.gd). This file makes the list by place that
// GET /umbilical/client-events?kind=slowdown shows next to the rows: "Tavern: 6
// slowdowns, all on the tablet".

const (
	clientEventSlowdown = "slowdown"
	// slowdownPlacesMaxRows bounds the rows the list is made from. A client sends at
	// most one a minute, so this is over 80 hours of play that was slow all the time.
	slowdownPlacesMaxRows = 5000
)

// SlowdownPlaceDTO is one place where the game got slow.
type SlowdownPlaceDTO struct {
	// Text is the whole entry as a line to read.
	Text  string `json:"text"`
	Place string `json:"place"`
	// Slowdowns counts every record; Freezes is how many of them were one long
	// frame and not a low frame rate.
	Slowdowns int            `json:"slowdowns"`
	Freezes   int            `json:"freezes"`
	Devices   map[string]int `json:"devices"`
	Players   map[string]int `json:"players"`
	// LowestFPS is 0 when all of them were freezes.
	LowestFPS float64   `json:"lowest_fps"`
	WorstMS   float64   `json:"worst_ms"`
	LastAt    time.Time `json:"last_at"`
}

// slowdownPlaces groups slowdown events by place, the place with the most first.
// The detail is what a client claimed: a field that is missing or of another type
// counts as unknown, and never drops the row.
func slowdownPlaces(events []sim.ClientEvent) []SlowdownPlaceDTO {
	byPlace := map[string]*SlowdownPlaceDTO{}
	for _, ev := range events {
		var detail map[string]any
		if err := json.Unmarshal(ev.Detail, &detail); err != nil {
			// An error can come after some of the fields were read. Reading a nil map
			// is allowed in Go, so every field is now unknown.
			detail = nil
		}
		text := func(key string) string {
			if s, ok := detail[key].(string); ok && s != "" {
				return s
			}
			return "unknown"
		}
		// A failed type assertion yields 0.
		fps, _ := detail["fps"].(float64)
		worst, _ := detail["worst_ms"].(float64)

		name := text("place")
		place := byPlace[name]
		if place == nil {
			place = &SlowdownPlaceDTO{Place: name, Devices: map[string]int{}, Players: map[string]int{}}
			byPlace[name] = place
		}
		place.Slowdowns++
		if text("what") == "freeze" {
			place.Freezes++
		}
		place.Devices[text("device")]++
		place.Players[ev.Username]++
		if fps > 0 && (place.LowestFPS == 0 || fps < place.LowestFPS) {
			place.LowestFPS = fps
		}
		place.WorstMS = max(place.WorstMS, worst)
		if ev.At.After(place.LastAt) {
			place.LastAt = ev.At
		}
	}

	out := make([]SlowdownPlaceDTO, 0, len(byPlace))
	for _, place := range byPlace {
		place.Text = slowdownText(*place)
		out = append(out, *place)
	}
	// A Go map has no order. cmp.Or takes the first comparison that is not a tie.
	slices.SortFunc(out, func(a, b SlowdownPlaceDTO) int {
		return cmp.Or(cmp.Compare(b.Slowdowns, a.Slowdowns), b.LastAt.Compare(a.LastAt), strings.Compare(a.Place, b.Place))
	})
	return out
}

// slowdownText is one place as a line: "Tavern: 6 slowdowns, all on the tablet",
// or with more kinds of device "Tavern: 6 slowdowns (4 tablet, 2 computer)".
func slowdownText(place SlowdownPlaceDTO) string {
	line := fmt.Sprintf("%s: %d slowdowns", place.Place, place.Slowdowns)
	if place.Slowdowns == 1 {
		line = place.Place + ": 1 slowdown"
	}
	devices := make([]string, 0, len(place.Devices))
	for device := range place.Devices {
		devices = append(devices, device)
	}
	slices.SortFunc(devices, func(a, b string) int {
		return cmp.Or(cmp.Compare(place.Devices[b], place.Devices[a]), strings.Compare(a, b))
	})
	if len(devices) == 1 {
		where := "the " + devices[0]
		if devices[0] == "unknown" {
			where = "an unknown device"
		}
		if place.Slowdowns == 1 {
			return line + ", on " + where
		}
		return line + ", all on " + where
	}
	parts := make([]string, 0, len(devices))
	for _, device := range devices {
		parts = append(parts, fmt.Sprintf("%d %s", place.Devices[device], device))
	}
	return line + " (" + strings.Join(parts, ", ") + ")"
}
