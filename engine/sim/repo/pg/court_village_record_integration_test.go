package pg

import (
	"context"
	"slices"
	"testing"
	"time"
)

// court_village_record_integration_test.go — the record of the whole village (LLM-1562).

func TestLoadVillageRecord(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.Pool.Exec(ctx, `INSERT INTO actor (id, display_name, current_x, current_y) VALUES ($1, 'Hannah Boggs', 0, 0), ($2, 'Ezekiel Crane', 0, 0)`, personHannah, personEzekiel); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC)
	for _, r := range []personRow{
		{-1, personHannah, "Hannah Boggs", "walked", "ok", `{}`},
		{0, personHannah, "Hannah Boggs", "produced", "ok", `{"item":"porridge"}`},
		{2, "", "Asa Larkin the salt-peddler", "delivered", "ok", `{"item":"salt"}`},
		{2, personEzekiel, "Ezekiel Crane", "spoke", "ok", `{"text":"Salt?"}`},
		{3, personHannah, "Hannah Boggs", "paid", "undone", `{"amount":1}`},
		{4, "", "Magistrate", "spoke", "ok", `{"text":"Order."}`},
		{24, personEzekiel, "Ezekiel Crane", "walked", "ok", `{}`},
	} {
		if _, err := f.Pool.Exec(ctx, `INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name)
			VALUES (NULLIF($1, '')::uuid, $2, 'agent', $3, $4, $5, $6)`,
			r.actor, day.Add(time.Duration(r.hour*float64(time.Hour))), r.kind, r.payload, r.result, r.speaker); err != nil {
			t.Fatalf("%+v: %v", r, err)
		}
	}
	repo := NewActionLogRepo(f.Pool)
	for _, c := range []struct {
		limit int
		want  []string
	}{
		{100, []string{"Hannah Boggs produced", "Asa Larkin the salt-peddler delivered", "Ezekiel Crane spoke", "Magistrate spoke"}},
		{2, []string{"Hannah Boggs produced", "Asa Larkin the salt-peddler delivered"}},
	} {
		events, err := repo.LoadVillageRecord(ctx, day, day.AddDate(0, 0, 1), c.limit)
		if err != nil {
			t.Fatal(err)
		}
		if got := personLines(events); !slices.Equal(got, c.want) {
			t.Errorf("limit %d: %q\nwant %q", c.limit, got, c.want)
		}
	}
}

// The log is never trimmed, so a search may not walk through all of it.
func TestLoadVillageRecord_GoesThroughAnIndex(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	seedLongLog(t, ctx, f.Pool)
	conn, err := f.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	requireLogReadThroughIndex(t, ctx, conn, "seven days", loadVillageRecordSQL, loadDayEnd.AddDate(0, 0, -7), loadDayEnd, 60001)
	requireGenericPlanThroughIndex(t, ctx, conn, loadVillageRecordSQL)
}
