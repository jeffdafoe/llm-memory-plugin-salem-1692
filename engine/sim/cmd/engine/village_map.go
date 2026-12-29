package main

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

// villageMap answers the coordinator's question what this village looks like (LLM-1612). It
// is the map that the village's own admins see, without people. It is drawn here, on the
// link's goroutine and from the published snapshot, so the world does not wait for it. have
// is the version that the coordinator has: if it is still right, nothing is drawn or sent.
func villageMap(world *sim.World) func(have string) (any, error) {
	return func(have string) (any, error) {
		snap := world.Published()
		if snap == nil {
			return nil, errors.New("the village has not begun")
		}
		v, err := villagemap.FromVillage(snap.Terrain, snap.Assets, snap.VillageObjects, snap.Structures, snap.KnownVillages)
		if err != nil {
			return nil, err
		}
		if v.Version() == have {
			return wire.Map{Version: have, Same: true}, nil
		}
		return mapForCoordinator(v)
	}
}

// mapForCoordinator draws a map that keeps to the limits of package wire.
func mapForCoordinator(v *villagemap.Village) (wire.Map, error) {
	land := v.Land()
	m := wire.Map{Version: v.Version(), X: land.X, Y: land.Y, W: land.W, H: land.H, Names: mapNames(v.Names())}
	names, err := wire.Encode(m.Names)
	if err != nil {
		return m, err
	}
	// What the names leave of a frame, which has the picture as base64: 4 bytes for 3.
	const envelope = 1 << 10
	room := min(wire.MaxMapFile, (wire.MaxFrame-envelope-len(names))/4*3)
	plan, err := v.Plan(villagemap.Options{})
	if err != nil {
		return m, err
	}
	for m.Scale = plan.Scale; m.Scale > 0; m.Scale-- {
		if land.W*m.Scale*land.H*m.Scale > wire.MaxMapPixels {
			continue
		}
		img, err := v.Draw(villagemap.Options{Scale: m.Scale})
		if err != nil {
			return m, err
		}
		var file bytes.Buffer
		if err := png.Encode(&file, img); err != nil {
			return m, err
		}
		if file.Len() <= room {
			m.PNG = file.Bytes()
			return m, nil
		}
	}
	return m, fmt.Errorf("the map of %d x %d tiles with %d names is too large", land.W, land.H, len(m.Names))
}

// mapNames is the list of names as the coordinator takes it. An owner may call a thing what
// he likes, so what a name may not have there is left out here. Otherwise one odd name would
// cost the village its map.
func mapNames(things []villagemap.Thing) []wire.MapName {
	names := []wire.MapName{}
	for _, t := range things {
		name := strings.TrimSpace(strings.Map(func(r rune) rune {
			if wire.NotInMapName(r) {
				return -1
			}
			return r
		}, t.Name))
		if runes := []rune(name); len(runes) > wire.MaxMapName {
			name = string(runes[:wire.MaxMapName])
		}
		if name == "" {
			continue
		}
		n := wire.MapName{Name: name, Kind: string(t.Kind), Area: wire.MapArea(t.Area)}
		for _, to := range t.LeadsTo[:min(len(t.LeadsTo), wire.MaxMapRoads)] {
			n.LeadsTo = append(n.LeadsTo, to.ID)
		}
		if t.Note != nil {
			n.Note = &wire.MapTile{X: t.Note.X, Y: t.Note.Y}
		}
		names = append(names, n)
	}
	// If there are too many, the last ones are the signs, and the first ones bridges and houses.
	return names[max(0, len(names)-wire.MaxMapNames):]
}
