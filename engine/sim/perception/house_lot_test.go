package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The constable knows of the lot of a player he talks with, and of nobody else's (LLM-1725).
func TestHouseLots_WhatTheConstableKnows(t *testing.T) {
	const section = "## The town's house lots"
	for name, tc := range map[string]struct {
		change func(*sim.Snapshot, *sim.ActorSnapshot)
		want   string
	}{
		"the player has a lot": {func(*sim.Snapshot, *sim.ActorSnapshot) {}, "The town has given Jefferey one of"},
		"he does not know their name": {func(_ *sim.Snapshot, c *sim.ActorSnapshot) { c.Acquaintances = nil },
			"The town has given the newcomer with you one of"},
		"nobody has the lot":       {func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.VillageObjects["lot"].OwnerActorID = "" }, ""},
		"something else of theirs": {func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.VillageObjects["lot"].AssetID = sim.TentAssetID }, ""},
		"the player is elsewhere": {func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.Actors["jeff"].InsideStructureID, s.Actors["jeff"].CurrentHuddleID = "", ""
		}, ""},
		"he is no constable": {func(_ *sim.Snapshot, c *sim.ActorSnapshot) { c.AttributeSlugs = nil }, ""},
	} {
		snap, id, warrants := constableAskedAboutAHouseLot()
		tc.change(snap, snap.Actors[id])
		out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		if strings.Contains(out, section) != (tc.want != "") || !strings.Contains(out, tc.want) {
			t.Errorf("%s: want %q in\n%s", name, tc.want, out)
		}
	}
	// The player's own lot says nothing to a keeper who stands beside them.
	snap, _, _ := constableAskedAboutAHouseLot()
	if out := combinedPrompt(Render(Build(snap, "josiah", nil), DefaultRenderConfig())); strings.Contains(out, section) {
		t.Error("the keeper reads of the lot")
	}
}
