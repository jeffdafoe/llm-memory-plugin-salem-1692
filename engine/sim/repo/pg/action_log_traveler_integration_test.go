package pg

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log_traveler_integration_test.go — the record of a traveler (LLM-1505): the rows
// that have no actor id, only his name.

const (
	travelerHannah = "11111111-0000-0000-0000-000000001505"
	travelerJohn   = "22222222-0000-0000-0000-000000001505"
	saltPeddler    = "Asa Larkin the salt-peddler"
	ironBuyer      = "Asa Larkin the iron-buyer"
)

// seedTraveler writes two days of the village around Asa Larkin. The day that the tests
// read is loadDayStart; he came the evening before.
func seedTraveler(t *testing.T, ctx context.Context, pool Pool) {
	t.Helper()
	seedActorForLog(t, ctx, pool, travelerHannah, "Hannah Boggs")
	seedActorForLog(t, ctx, pool, travelerJohn, "John Ellis")
	row := func(hour float64, actor, kind, speaker, huddle, payload string) {
		t.Helper()
		at := loadDayStart.Add(time.Duration(hour * float64(time.Hour)))
		insertAgentActionRow(t, ctx, pool, actor, kind, speaker, huddle, payload, at, "ok")
	}
	say := func(hour float64, actor, speaker, huddle, text string) {
		t.Helper()
		row(hour, actor, "spoke", speaker, huddle, fmt.Sprintf(`{"text":%q}`, text))
	}
	// The night before: he is at the Inn, and sits there past midnight without a word.
	say(-2, "", saltPeddler, "hud-night", "before the day")
	say(0.5, travelerHannah, "Hannah Boggs", "hud-night", "after midnight")
	// The morning: a sale each way.
	say(7, travelerHannah, "Hannah Boggs", "hud-inn", "before he came")
	say(8, "", saltPeddler, "hud-inn", "Salt, ma'am?")
	say(8.1, travelerHannah, "Hannah Boggs", "hud-inn", "Two sacks.")
	row(8.2, travelerHannah, "paid", "Hannah Boggs", "hud-inn", `{"recipient":"Asa Larkin the salt-peddler","recipient_actor_id":"vstr-2b828d19","amount":10,"for":"2x salt","ledger_id":1}`)
	row(8.3, "", "paid", saltPeddler, "hud-inn", `{"recipient":"Hannah Boggs","recipient_actor_id":"`+travelerHannah+`","amount":5,"for":"porridge","ledger_id":2}`)
	row(8.3, travelerHannah, "settled", "Hannah Boggs", "", `{"counterparty":"Asa Larkin the salt-peddler","text":"told twice","settlement":"sale"}`)
	row(8.4, travelerHannah, "gathered", "Hannah Boggs", "hud-inn", `{"item":"water","qty":1}`)
	row(9, "", "walked", saltPeddler, "", `{"destination":"the Tavern"}`)
	say(9.1, travelerHannah, "Hannah Boggs", "hud-inn", "after he went")
	// The Tavern. The order that ends has its row outside of any conversation.
	say(10, "", saltPeddler, "hud-tavern", "Stew, please.")
	say(10.1, travelerJohn, "John Ellis", "hud-tavern", "Coming up.")
	row(11, travelerJohn, "order_lapsed", "John Ellis", "", `{"counterparty":"Asa Larkin the salt-peddler","counterparty_visitor":true,"role":"seller"}`)
	// Not his: a crash undid it, somebody else said it, and the Magistrate has no id either.
	insertAgentActionRow(t, ctx, pool, "", "paid", saltPeddler, "hud-tavern", `{"recipient":"John Ellis","amount":99}`, loadDayStart.Add(10*time.Hour), "undone")
	// The word of either one is undone: that conversation was not one of both.
	insertAgentActionRow(t, ctx, pool, "", "spoke", saltPeddler, "hud-undone", `{"text":"undone"}`, loadDayStart.Add(10*time.Hour), "undone")
	say(10.5, travelerJohn, "John Ellis", "hud-undone", "to somebody else")
	insertAgentActionRow(t, ctx, pool, travelerJohn, "spoke", "John Ellis", "hud-inn", `{"text":"undone"}`, loadDayStart.Add(8*time.Hour), "undone")
	// A traveler of whom only a villager's row tells.
	row(13, travelerHannah, "offered", "Hannah Boggs", "", `{"seller":"Silas Withrow the provisioner","item":"salt","qty":1,"amount":4}`)
	// And one of whom only another traveler's row tells.
	row(14, "", "paid", "Amos Tilden the salt-peddler", "", `{"recipient":"Jonas Penhallow the carter","amount":3,"for":"a ride"}`)
	say(10, "", "Amos Tilden the salt-peddler", "hud-other", "I am another man.")
	say(12, "", sim.MagistrateName, "hud-court", "The court sits.")
	// He comes back two days later for another good.
	say(50, "", ironBuyer, "hud-forge", "Iron, this time.")
}

// recordLine is a row in short, to compare.
func recordLine(e sim.SimDayEvent) string {
	for _, key := range []string{"text", "for", "destination", "counterparty", "item"} {
		if v, ok := e.Payload[key].(string); ok {
			return string(e.Kind) + ": " + v
		}
	}
	return string(e.Kind)
}

func recordLines(events []sim.SimDayEvent) []string {
	lines := []string{}
	for _, e := range events {
		lines = append(lines, recordLine(e))
	}
	return lines
}

func TestLoadTravelerNames(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	seedTraveler(t, ctx, f.Pool)
	r := NewActionLogRepo(f.Pool)

	for _, c := range []struct {
		name string
		from int // days after loadDayStart
		want []string
	}{
		{"the day", 0, []string{"Amos Tilden the salt-peddler", saltPeddler, "Jonas Penhallow the carter", "Silas Withrow the provisioner"}},
		{"the day after his last row", 1, []string{"Amos Tilden the salt-peddler", saltPeddler}},
		{"his next visit", 2, []string{ironBuyer}},
		{"long after", 9, nil},
	} {
		start := loadDayStart.AddDate(0, 0, c.from)
		got, err := r.LoadTravelerNames(ctx, start, start.AddDate(0, 0, 1))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLoadTravelerEvents(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	seedTraveler(t, ctx, f.Pool)

	got, err := NewActionLogRepo(f.Pool).LoadTravelerEvents(ctx, []string{saltPeddler}, loadDayStart, loadDayEnd)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"spoke: after midnight",
		"spoke: Salt, ma'am?",
		"spoke: Two sacks.",
		"paid: 2x salt",
		"paid: porridge",
		"walked: the Tavern",
		"spoke: Stew, please.",
		"spoke: Coming up.",
		"order_lapsed: " + saltPeddler,
	}
	if lines := recordLines(got); !slices.Equal(lines, want) {
		t.Errorf("his record:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}

	got, err = NewActionLogRepo(f.Pool).LoadTravelerEvents(ctx, []string{"Silas Withrow the provisioner"}, loadDayStart, loadDayEnd)
	if err != nil || len(got) != 1 || got[0].Kind != sim.ActionTypeOffered {
		t.Errorf("a traveler of whom only a villager's row tells: %+v, %v", got, err)
	}

	got, err = NewActionLogRepo(f.Pool).LoadTravelerEvents(ctx, []string{"Jonas Penhallow the carter"}, loadDayStart, loadDayEnd)
	if err != nil || !slices.Equal(recordLines(got), []string{"paid: a ride"}) {
		t.Errorf("a traveler of whom only another traveler's row tells: %+v, %v", got, err)
	}

	// Both visits, with both names.
	got, err = NewActionLogRepo(f.Pool).LoadTravelerEvents(ctx, []string{ironBuyer, saltPeddler}, loadDayStart, loadDayStart.AddDate(0, 0, 3))
	if err != nil {
		t.Fatal(err)
	}
	lines := recordLines(got)
	if len(lines) != len(want)+1 || lines[len(lines)-1] != "spoke: Iron, this time." {
		t.Errorf("both visits:\n%s", strings.Join(lines, "\n"))
	}
}

func TestLoadTravelerDealings(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	seedTraveler(t, ctx, f.Pool)
	r := NewActionLogRepo(f.Pool)

	for _, c := range []struct {
		id, name string
		want     []string
	}{
		// The whole conversation, as between two villagers, and nothing of the Tavern.
		{travelerHannah, "Hannah Boggs", []string{"spoke: after midnight", "spoke: before he came", "spoke: Salt, ma'am?", "spoke: Two sacks.", "paid: 2x salt", "paid: porridge", "gathered: water", "spoke: after he went"}},
		{travelerJohn, "John Ellis", []string{"spoke: Stew, please.", "spoke: Coming up.", "order_lapsed: " + saltPeddler}},
	} {
		got, err := r.LoadTravelerDealings(ctx, []string{saltPeddler}, sim.ActorID(c.id), c.name, loadDayStart, loadDayEnd, 100)
		if err != nil {
			t.Fatal(err)
		}
		if lines := recordLines(got); !slices.Equal(lines, c.want) {
			t.Errorf("with %s:\n%s\nwant:\n%s", c.name, strings.Join(lines, "\n"), strings.Join(c.want, "\n"))
		}
	}
	got, err := r.LoadTravelerDealings(ctx, []string{saltPeddler}, travelerHannah, "Hannah Boggs", loadDayStart, loadDayEnd, 2)
	if err != nil || len(got) != 2 {
		t.Errorf("with a cap of 2: %d rows, %v", len(got), err)
	}
}

// The log is never trimmed, so no read of a traveler may walk through all of it.
func TestTravelerReadsGoThroughAnIndex(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	seedTraveler(t, ctx, f.Pool)
	conn, err := f.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	// On a table this small a scan of all of it is always the cheapest plan.
	if _, err := conn.Exec(ctx, "SET enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	names := []string{saltPeddler}
	for _, q := range []struct {
		name, sql string
		args      []any
	}{
		{"names", loadTravelerNamesSQL, []any{loadDayStart, loadDayEnd}},
		{"events", loadTravelerEventsSQL, []any{names, loadDayStart, loadDayEnd}},
		{"dealings", loadTravelerDealingsSQL, []any{names, travelerHannah, "Hannah Boggs", loadDayStart, loadDayEnd, 100}},
	} {
		rows, err := conn.Query(ctx, "EXPLAIN "+q.sql, q.args...)
		if err != nil {
			t.Fatalf("%s: %v", q.name, err)
		}
		var plan []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, line)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		for i, line := range plan {
			if strings.Contains(line, "Seq Scan on agent_action_log") {
				t.Errorf("%s reads the whole log:\n%s", q.name, strings.Join(plan, "\n"))
			}
			// The plan has the condition of an index scan on the next line. Without one the
			// index is read from end to end.
			if strings.Contains(line, "on agent_action_log") && (i+1 == len(plan) || !strings.Contains(plan[i+1], "Cond:")) {
				t.Errorf("%s: a scan with no index condition:\n%s", q.name, strings.Join(plan, "\n"))
			}
		}
	}
}
