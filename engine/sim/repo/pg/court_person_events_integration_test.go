package pg

import (
	"context"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// court_person_events_integration_test.go — what the court reads of one villager: their day
// as in the day notes, and what others handed over or paid to them (LLM-1513).

const (
	personHannah   = "11111111-0000-0000-0000-000000001513"
	personEzekiel  = "22222222-0000-0000-0000-000000001513"
	personNamesake = "33333333-0000-0000-0000-000000001513" // also "Hannah Boggs"
)

// personRow is one row of the log for these tests. actor "" is a traveler.
type personRow struct {
	hour                         float64
	actor, speaker, kind, result string
	payload                      string
}

// personLines is who did what, in short: "Asa Larkin the salt-peddler delivered". A payment
// has its coins, to tell one from another.
func personLines(events []sim.SimDayEvent) []string {
	lines := []string{}
	for _, e := range events {
		line := e.Speaker + " " + string(e.Kind)
		if e.Kind == sim.ActionTypePaid {
			line += fmt.Sprint(" ", e.Payload["amount"])
		}
		lines = append(lines, line)
	}
	return lines
}

func TestLoadPersonEvents(t *testing.T) {
	// To Hannah, by her id, by the id of the one who has her name, and by the name alone.
	const (
		toHannah   = `"recipient":"Hannah Boggs","recipient_actor_id":"` + personHannah + `"`
		toNamesake = `"recipient":"Hannah Boggs","recipient_actor_id":"` + personNamesake + `"`
		toName     = `"recipient":"Hannah Boggs"`
		fromSmith  = `"counterparty":"Ezekiel Crane","counterparty_actor_id":"` + personEzekiel + `"`
	)
	smith := func(hour float64, kind, payload string) personRow {
		return personRow{hour, personEzekiel, "Ezekiel Crane", kind, "ok", payload}
	}
	peddler := func(hour float64, kind, payload string) personRow {
		return personRow{hour, "", saltPeddler, kind, "ok", payload}
	}
	hannah := func(hour float64, kind, payload string) personRow {
		return personRow{hour, personHannah, "Hannah Boggs", kind, "ok", payload}
	}
	for _, c := range []struct {
		name string
		rows []personRow // in the order in which they are written
		want []string
	}{
		{
			// The case of 2026-12-23. The handover is written before the payment, and both
			// have one moment.
			"a traveler sells to her",
			[]personRow{
				peddler(8, "delivered", `{`+toHannah+`,"item":"salt","qty":2}`),
				hannah(8, "paid", `{"recipient":"`+saltPeddler+`","recipient_actor_id":"vstr-1","amount":10,"for":"2x salt","ledger_id":1}`),
			},
			[]string{"Hannah Boggs paid 10", saltPeddler + " delivered"},
		},
		{
			"a villager sells to her, and hands over later",
			[]personRow{
				hannah(8, "paid", `{"recipient":"Ezekiel Crane","recipient_actor_id":"`+personEzekiel+`","amount":6,"for":"shovel","ledger_id":1}`),
				smith(12, "delivered", `{`+toHannah+`,"item":"shovel","qty":1}`),
			},
			[]string{"Hannah Boggs paid 6", "Ezekiel Crane delivered"},
		},
		{
			"coins come back to her",
			[]personRow{smith(9, "refunded", `{`+toHannah+`,"amount":6,"order_id":4}`)},
			[]string{"Ezekiel Crane refunded"},
		},
		{
			"a payment that no row of hers tells: the court ordered it",
			[]personRow{smith(9, "paid", `{`+toHannah+`,"amount":6,"court_case_id":"case-1"}`)},
			[]string{"Ezekiel Crane paid 6"},
		},
		{
			"her own row tells of the sale and of the gift: one line for each",
			[]personRow{
				smith(9, "paid", `{`+toHannah+`,"amount":6,"for":"porridge","ledger_id":1}`),
				hannah(9, "settled", `{`+fromSmith+`,"settlement":"sale","ledger_id":1,"text":"Ezekiel Crane bought porridge from you for 6 coins."}`),
				smith(10, "paid", `{`+toHannah+`,"amount":0,"for":"","ledger_id":2,"pay_items":[{"item":"nail","qty":3}]}`),
				hannah(10, "settled", `{`+fromSmith+`,"settlement":"gift","ledger_id":2,"text":"Ezekiel Crane gave you 3 nails as a gift."}`),
				peddler(11, "paid", `{`+toHannah+`,"amount":5,"for":"porridge","ledger_id":3}`),
				hannah(11, "settled", `{"counterparty":"`+saltPeddler+`","settlement":"sale","ledger_id":3,"text":"Asa Larkin bought porridge from you for 5 coins."}`),
			},
			[]string{"Hannah Boggs settled", "Hannah Boggs settled", "Hannah Boggs settled"},
		},
		{
			// One pass of the engine takes the rent of every lodger.
			"two pay in one moment, and her own row tells of one",
			[]personRow{
				smith(9, "paid", `{`+toHannah+`,"amount":4,"lodging_grant":"inn"}`),
				hannah(9, "settled", `{`+fromSmith+`,"settlement":"rent","text":"Ezekiel Crane paid you 4 coins."}`),
				peddler(9, "paid", `{`+toHannah+`,"amount":4,"lodging_grant":"inn"}`),
			},
			[]string{"Hannah Boggs settled", saltPeddler + " paid 4"},
		},
		{
			// Her row names the villager by id, so it is not about a traveler of that name.
			"a villager and a traveler of his name pay in one moment",
			[]personRow{
				hannah(9, "settled", `{`+fromSmith+`,"settlement":"rent","text":"Ezekiel Crane paid you 4 coins."}`),
				smith(9, "paid", `{`+toHannah+`,"amount":4,"lodging_grant":"inn"}`),
				{9, "", "Ezekiel Crane", "paid", "ok", `{` + toHannah + `,"amount":7}`},
			},
			[]string{"Hannah Boggs settled", "Ezekiel Crane paid 7"},
		},
		{
			"one man pays twice in one moment, and her own row tells of one deal",
			[]personRow{
				hannah(9, "settled", `{`+fromSmith+`,"settlement":"sale","ledger_id":1,"text":"Ezekiel Crane bought porridge from you for 4 coins."}`),
				smith(9, "paid", `{`+toHannah+`,"amount":4,"for":"porridge","ledger_id":1}`),
				smith(9, "paid", `{`+toHannah+`,"amount":5,"for":"stew","ledger_id":2}`),
			},
			[]string{"Hannah Boggs settled", "Ezekiel Crane paid 5"},
		},
		{
			"another woman of her name: the id decides, and the name only where there is no id",
			[]personRow{
				smith(9, "delivered", `{`+toNamesake+`,"item":"shovel","qty":1}`),
				smith(10, "refunded", `{`+toName+`,"amount":2}`),
			},
			[]string{"Ezekiel Crane refunded"},
		},
		{
			"she has another name now",
			[]personRow{smith(9, "delivered", `{"recipient":"Hannah Brown","recipient_actor_id":"`+personHannah+`","item":"nail","qty":1}`)},
			[]string{"Ezekiel Crane delivered"},
		},
		{
			"what brought her nothing, and what is not good",
			[]personRow{
				smith(9, "delivered", `{"recipient":"John Ellis","item":"shovel","qty":1}`),
				smith(9, "offered", `{"seller":"Hannah Boggs","item":"porridge","qty":1,"amount":2}`),
				smith(9, "declined", `{"buyer":"Hannah Boggs","item":"shovel","qty":1}`),
				{9, personEzekiel, "Ezekiel Crane", "delivered", "undone", `{` + toHannah + `,"item":"shovel","qty":1}`},
				smith(-1, "delivered", `{`+toHannah+`,"item":"shovel","qty":1}`),
				smith(24, "delivered", `{`+toHannah+`,"item":"shovel","qty":1}`),
			},
			[]string{},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			seedActorForLog(t, ctx, f.Pool, personHannah, "Hannah Boggs")
			seedActorForLog(t, ctx, f.Pool, personEzekiel, "Ezekiel Crane")
			seedActorForLog(t, ctx, f.Pool, personNamesake, "Hannah Boggs")
			for _, r := range c.rows {
				at := loadDayStart.Add(time.Duration(r.hour * float64(time.Hour)))
				insertAgentActionRow(t, ctx, f.Pool, r.actor, r.kind, r.speaker, "", r.payload, at, r.result)
			}
			repo := NewActionLogRepo(f.Pool)
			got, err := repo.LoadPersonEvents(ctx, personHannah, "Hannah Boggs", loadDayStart, loadDayEnd)
			if err != nil {
				t.Fatal(err)
			}
			if lines := personLines(got); !slices.Equal(lines, c.want) {
				t.Errorf("her record:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(c.want, "\n"))
			}
			// The day notes have her own rows only (there is no speech here).
			day, err := repo.LoadDayEvents(ctx, personHannah, loadDayStart, loadDayEnd)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range day {
				if e.Speaker != "Hannah Boggs" {
					t.Errorf("the day note has a row of %s: %+v", e.Speaker, e)
				}
			}
		})
	}
}

// The villager's day is in the record as it is in the day notes: the same rows, and those of
// one moment in the same order. The random logs name nobody, so there is nothing to add.
func TestLoadPersonEvents_HasTheDayUnchanged(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := NewActionLogRepo(f.Pool)
	actors, speakers := []string{personHannah, personEzekiel}, []string{"Hannah Boggs", "Ezekiel Crane"}
	for i, id := range actors {
		seedActorForLog(t, ctx, f.Pool, id, speakers[i])
	}
	for seed := range uint64(6) {
		if _, err := f.Pool.Exec(ctx, "TRUNCATE agent_action_log"); err != nil {
			t.Fatal(err)
		}
		insertRandomLog(t, ctx, f.Pool, rand.New(rand.NewPCG(1513, seed)), 500, actors, speakers)
		for i, id := range actors {
			day, err := r.LoadDayEvents(ctx, sim.ActorID(id), loadDayStart, loadDayEnd)
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.LoadPersonEvents(ctx, sim.ActorID(id), speakers[i], loadDayStart, loadDayEnd)
			if err != nil {
				t.Fatal(err)
			}
			if len(day) == 0 || !reflect.DeepEqual(got, day) {
				t.Fatalf("log %d, %s: %d rows, and the day has %d, or the order differs", seed, speakers[i], len(got), len(day))
			}
		}
	}
}

// The log is never trimmed, so the court may not walk through all of it either.
func TestLoadPersonEvents_GoesThroughAnIndex(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	seedLongLog(t, ctx, f.Pool)
	// Every tenth row is a handover or a payment to our villager, every fourth of those from a
	// traveler. ANALYZE counts them for the planner.
	for _, sql := range []string{
		fmt.Sprintf(`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name)
		 SELECT CASE WHEN n %% 4 > 0 THEN ('00000000-0000-0000-0000-' || lpad((n %% 7)::text, 12, '0'))::uuid END,
		        timestamptz '2026-06-03 00:00:00Z' - n * interval '10 minutes',
		        'agent', CASE WHEN n %% 2 = 0 THEN 'paid' ELSE 'delivered' END,
		        '{"recipient":"Villager 7","recipient_actor_id":"%s"}', 'ok', 'somebody'
		   FROM generate_series(1, 4000) n`, longLogVillager),
		`ANALYZE agent_action_log`,
		`ANALYZE actor`,
	} {
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	conn, err := f.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	requireLogReadThroughIndex(t, ctx, conn, "one day", loadPersonEventsSQL, longLogVillager, loadDayStart, loadDayEnd, "Villager 7")
	requireLogReadThroughIndex(t, ctx, conn, "seven days", loadPersonEventsSQL, longLogVillager, loadDayEnd.AddDate(0, 0, -7), loadDayEnd, "Villager 7")
	requireGenericPlanThroughIndex(t, ctx, conn, loadPersonEventsSQL)
}
