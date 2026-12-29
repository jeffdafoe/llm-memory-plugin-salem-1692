package httpapi

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_me_lodging_test.go — LLM-38 PC lodging surface. pcLodgingSurface is pure
// over (snapshot, PC actor), so it's exercised directly rather than through the
// full handlePCMe HTTP harness.

func ledgerGrant(roomID sim.RoomID, expires time.Time) *sim.RoomAccess {
	return &sim.RoomAccess{RoomID: roomID, Source: sim.AccessSourceLedger, LedgerID: 1, Active: true, ExpiresAt: &expires}
}

func TestPCLodgingSurface_ActiveGrant(t *testing.T) {
	now := time.Date(2026, 6, 19, 12, 0, 0, 0, time.UTC)
	expires := now.Add(72 * time.Hour)
	snap := &sim.Snapshot{
		PublishedAt: now,
		Structures: map[sim.StructureID]*sim.Structure{
			"inn": {ID: "inn", Rooms: []*sim.Room{{ID: 7, StructureID: "inn", Kind: sim.RoomKindPrivate}}},
		},
		// The inn name resolves via the village-object bridge (objectDisplayName),
		// not the structure row.
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"inn": {DisplayName: "The Tavern"},
		},
		// The keeper works at the inn — surfaced so the client can scope the
		// held-room empty-state to "my own innkeeper is co-present".
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"keeper": {WorkStructureID: "inn", DisplayName: "John Ellis"},
		},
	}
	pc := &sim.ActorSnapshot{RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
		{RoomID: 7, Source: sim.AccessSourceLedger}: ledgerGrant(7, expires),
	}}

	v := pcLodgingSurface(snap, pc)
	if v == nil {
		t.Fatal("want a lodging surface for a PC holding an active grant, got nil")
	}
	if v.InnName != "The Tavern" {
		t.Errorf("InnName = %q, want The Tavern", v.InnName)
	}
	if v.KeeperName != "John Ellis" {
		t.Errorf("KeeperName = %q, want John Ellis", v.KeeperName)
	}
	if v.UntilLabel != "for 3 more nights" {
		t.Errorf("UntilLabel = %q, want 'for 3 more nights'", v.UntilLabel)
	}
	if !v.ExpiresAt.Equal(expires) {
		t.Errorf("ExpiresAt = %v, want %v", v.ExpiresAt, expires)
	}
}

func TestPCLodgingSurface_NoGrant_Nil(t *testing.T) {
	snap := &sim.Snapshot{PublishedAt: time.Now()}
	if v := pcLodgingSurface(snap, &sim.ActorSnapshot{}); v != nil {
		t.Errorf("a PC with no grant has no lodging surface — want nil, got %+v", v)
	}
}

func TestPCLodgingSurface_ExpiredGrant_Nil(t *testing.T) {
	now := time.Date(2026, 6, 19, 12, 0, 0, 0, time.UTC)
	pc := &sim.ActorSnapshot{RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
		{RoomID: 7, Source: sim.AccessSourceLedger}: ledgerGrant(7, now.Add(-time.Hour)),
	}}
	if v := pcLodgingSurface(&sim.Snapshot{PublishedAt: now}, pc); v != nil {
		t.Errorf("an expired grant is not active lodging — want nil, got %+v", v)
	}
}

// The nights are counted by the village's calendar (LLM-1645): a stay ends at the
// check-out hour, 11 in the morning.
func TestPCLodgingUntilLabel(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2026, month, day, hour, minute, 0, 0, loc)
	}
	cases := []struct {
		name         string
		now, expires time.Time
		want         string
	}{
		{"evening, three nights to sleep", at(12, 20, 19, 0), at(12, 23, 11, 0), "for 3 more nights"},
		{"the same day, before check-out hour", at(12, 20, 9, 0), at(12, 23, 11, 0), "for 3 more nights"},
		{"evening, the last night", at(12, 22, 19, 0), at(12, 23, 11, 0), "for 1 more night"},
		{"a minute before midnight", at(12, 22, 23, 59), at(12, 23, 11, 0), "for 1 more night"},
		{"after midnight, the last night", at(12, 23, 0, 30), at(12, 23, 11, 0), "until 11am today"},
		{"the morning of check-out", at(12, 23, 10, 59), at(12, 23, 11, 0), "until 11am today"},
		{"over the end of a month and a year", at(12, 30, 19, 0), time.Date(2027, 1, 2, 11, 0, 0, 0, loc), "for 3 more nights"},
		{"over a day of 23 hours", at(3, 7, 19, 0), at(3, 9, 11, 0), "for 2 more nights"},
		{"over a day of 25 hours", at(10, 31, 0, 30), at(11, 2, 11, 0), "for 2 more nights"},
	}
	for _, c := range cases {
		// In UTC, as the snapshot has them.
		if got := pcLodgingUntilLabel(c.expires.UTC(), c.now.UTC(), loc); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := pcLodgingUntilLabel(time.Date(2026, 6, 20, 11, 0, 0, 0, time.UTC), time.Date(2026, 6, 19, 20, 0, 0, 0, time.UTC), nil); got != "for 1 more night" {
		t.Errorf("no village location: %q, want UTC's 'for 1 more night'", got)
	}
}
