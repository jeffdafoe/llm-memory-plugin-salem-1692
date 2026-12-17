package pg

// Real-pg integration tests for the magistrates (LLM-695): the docket and its
// rulings round-trip through SaveWorld → LoadWorld against the real court_case
// columns and CHECKs, and LoadDealingsBetween returns what passed between two
// villagers and nothing else.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

func TestIntegration_CourtCases_RoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	now := time.Now().UTC().Truncate(time.Microsecond)

	w := checkpointableWorld(repo)
	w.CourtCases = map[sim.CourtCaseID]*sim.CourtCase{
		"case-0000aa01": {
			ID: "case-0000aa01", FiledAt: now.Add(-3 * time.Hour), FiledByID: "gideon", FiledByName: "Constable Gideon Marsh",
			Parties:   []sim.CourtParty{{ActorID: "josiah", Name: "Josiah Thorne"}},
			Complaint: "the ledger was taken", Status: sim.CourtCaseStatusPending, Seeded: true,
		},
		"case-0000aa04": { // LLM-1329: from the open floor, and waiting for the next court
			ID: "case-0000aa04", FiledAt: now.Add(-time.Hour), FiledByID: "wendy", FiledByName: "Wendy",
			Parties:   []sim.CourtParty{{ActorID: "wendy", Name: "Wendy"}, {ActorID: "josiah", Name: "Josiah Thorne"}},
			Complaint: "the shovel broke on the first day", Status: sim.CourtCaseStatusPending, FromFloor: true,
		},
		"case-0000aa02": {
			ID: "case-0000aa02", FiledAt: now.Add(-30 * time.Hour), FiledByID: "gideon", FiledByName: "Constable Gideon Marsh",
			Parties: []sim.CourtParty{
				{ActorID: "josiah", Name: "Josiah Thorne"}, {ActorID: "lewis", Name: "Lewis Walker"},
			},
			Complaint: "the whetstone debt", Status: sim.CourtCaseStatusRuled,
			RuledAt: now.Add(-26 * time.Hour), Result: sim.CourtResultPay,
			PayerID: "josiah", PayeeID: "lewis", AmountOrdered: 30, AmountPaid: 17,
			Words: "Josiah Thorne is to hand Lewis Walker thirty coins.", InPerson: true,
		},
		"case-0000aa03": {
			ID: "case-0000aa03", FiledAt: now.Add(-50 * time.Hour), FiledByID: "gideon", FiledByName: "Constable Gideon Marsh",
			Parties:   []sim.CourtParty{{ActorID: "moses", Name: "Moses James"}},
			Complaint: "a hex on the cows", Status: sim.CourtCaseStatusRuled,
			RuledAt: now.Add(-48 * time.Hour), Result: sim.CourtResultNoSuchCharge, Words: "This court hears no such charge.",
		},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	// A second checkpoint after the pending case is ruled updates it in place.
	w.CourtCases["case-0000aa01"].Status = sim.CourtCaseStatusRuled
	w.CourtCases["case-0000aa01"].RuledAt = now
	w.CourtCases["case-0000aa01"].Result = sim.CourtResultNoCase
	w.CourtCases["case-0000aa01"].Words = "No ledger was ever kept."
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("second SaveWorld: %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	if len(loaded.CourtCases) != 4 {
		t.Fatalf("loaded %d cases, want 4", len(loaded.CourtCases))
	}
	if c4 := loaded.CourtCases["case-0000aa04"]; !c4.FromFloor || c4.Seeded || c4.FiledByName != "Wendy" || len(c4.Parties) != 2 || loaded.CourtCases["case-0000aa01"].FromFloor {
		t.Errorf("the case from the floor = %+v", c4)
	}
	c1 := loaded.CourtCases["case-0000aa01"]
	if !c1.Seeded || c1.Status != sim.CourtCaseStatusRuled || c1.Result != sim.CourtResultNoCase || !c1.RuledAt.Equal(now) || c1.Words != "No ledger was ever kept." {
		t.Errorf("updated case = %+v", c1)
	}
	c2 := loaded.CourtCases["case-0000aa02"]
	if c2.AmountOrdered != 30 || c2.AmountPaid != 17 || c2.PayerID != "josiah" || c2.PayeeID != "lewis" ||
		len(c2.Parties) != 2 || c2.Parties[1].Name != "Lewis Walker" || !c2.FiledAt.Equal(now.Add(-30*time.Hour)) {
		t.Errorf("pay case = %+v", c2)
	}
	// LLM-1327: where it was ruled, so that the texts are the same after a restart.
	if !c2.InPerson || c1.InPerson {
		t.Errorf("ruled in the Meeting House: %v and %v, want only the pay case", c2.InPerson, c1.InPerson)
	}
	if c3 := loaded.CourtCases["case-0000aa03"]; c3.Result != sim.CourtResultNoSuchCharge || c3.AmountOrdered != 0 {
		t.Errorf("witchcraft case = %+v", c3)
	}
}

func TestIntegration_CourtCases_StatusCheckRefusesARuledCaseWithoutAResult(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	w := checkpointableWorld(repo)
	w.CourtCases = map[sim.CourtCaseID]*sim.CourtCase{
		"case-0000aa09": {
			ID: "case-0000aa09", FiledAt: time.Now().UTC(), FiledByName: "x",
			Complaint: "x", Status: sim.CourtCaseStatusRuled, RuledAt: time.Now().UTC(),
		},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err == nil {
		t.Fatal("a ruled case with no result was saved; the table CHECK should refuse it")
	}
}

func TestLoadDealingsBetween(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	const (
		josiah = "11111111-1111-1111-1111-111111111111"
		lewis  = "22222222-2222-2222-2222-222222222222"
		anne   = "33333333-3333-3333-3333-333333333333"
	)
	seedActorForLog(t, ctx, f.Pool, josiah, "Josiah Thorne")
	seedActorForLog(t, ctx, f.Pool, lewis, "Lewis Walker")
	seedActorForLog(t, ctx, f.Pool, anne, "Anne Walker")
	at := func(h int) time.Time { return loadDayStart.Add(time.Duration(h) * time.Hour) }

	// A conversation both were in: all of it, Anne's line included.
	insertAgentActionRow(t, ctx, f.Pool, josiah, "spoke", "Josiah Thorne", "hud-1", `{"text":"I owe you nothing"}`, at(9), "ok")
	insertAgentActionRow(t, ctx, f.Pool, lewis, "spoke", "Lewis Walker", "hud-1", `{"text":"You owe me a whetstone"}`, at(9), "ok")
	insertAgentActionRow(t, ctx, f.Pool, anne, "spoke", "Anne Walker", "hud-1", `{"text":"Peace, both of you"}`, at(9), "ok")
	// Josiah pays Lewis away from any shared conversation: by id, and an older row by name only.
	insertAgentActionRow(t, ctx, f.Pool, josiah, "paid", "Josiah Thorne", "", `{"recipient":"Lewis Walker","recipient_actor_id":"`+lewis+`","amount":4,"for":"settlement of the whetstone debt"}`, at(10), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "paid", "Josiah Thorne", "", `{"recipient":"Lewis Walker","amount":2}`, at(11), "ok")
	// Not between them: Josiah pays Anne; Anne and Lewis talk alone; Josiah talks elsewhere.
	insertAgentActionRow(t, ctx, f.Pool, josiah, "paid", "Josiah Thorne", "", `{"recipient":"Anne Walker","recipient_actor_id":"`+anne+`","amount":9}`, at(12), "ok")
	insertAgentActionRow(t, ctx, f.Pool, lewis, "spoke", "Lewis Walker", "hud-2", `{"text":"Anne, a word"}`, at(13), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "spoke", "Josiah Thorne", "hud-3", `{"text":"Good morning"}`, at(14), "ok")
	// Lapse rows name the other party as counterparty (LLM-1097): by id, and an
	// older order_lapsed row by name only. Both are between them.
	insertAgentActionRow(t, ctx, f.Pool, lewis, "order_lapsed", "Lewis Walker", "", `{"counterparty":"Josiah Thorne","counterparty_actor_id":"`+josiah+`","text":"the whetstone order lapsed"}`, at(15), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "booking_lapsed", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","counterparty_actor_id":"`+lewis+`","text":"the room was never taken up"}`, at(16), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "order_lapsed", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","text":"an older lapse, name only"}`, at(17), "ok")
	// The id decides over a stale name too (Lewis renamed since the row).
	insertAgentActionRow(t, ctx, f.Pool, josiah, "order_lapsed", "Josiah Thorne", "", `{"counterparty":"Lew Walker","counterparty_actor_id":"`+lewis+`","text":"a lapse under an old name"}`, at(17).Add(30*time.Minute), "ok")
	// Not between them: a lapse whose id names someone else decides by the id,
	// even with the name the same.
	insertAgentActionRow(t, ctx, f.Pool, josiah, "order_lapsed", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","counterparty_actor_id":"`+anne+`","text":"another Lewis Walker"}`, at(18), "ok")
	// A visitor who shares Lewis's name: no id, the visitor marker, no name fallback.
	insertAgentActionRow(t, ctx, f.Pool, josiah, "order_lapsed", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","counterparty_visitor":true,"text":"a traveler's order lapsed"}`, at(18).Add(30*time.Minute), "ok")
	// An unpaid finished job (LLM-1100) is between them by counterparty_actor_id
	// alone: both parties' rows, one under a stale name.
	insertAgentActionRow(t, ctx, f.Pool, lewis, "labor_unpaid", "Lewis Walker", "", `{"counterparty":"Jos Thorne","counterparty_actor_id":"`+josiah+`","role":"worker","text":"unpaid, under an old name"}`, at(19), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "labor_unpaid", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","counterparty_actor_id":"`+lewis+`","role":"employer","text":"could not pay Lewis"}`, at(19).Add(10*time.Minute), "ok")
	// Not between them: the id names Anne under Lewis's name; a traveler of
	// Lewis's name (no id, no marker: every row the writer has written for a
	// traveler); a traveler marked the lapse way; an employer who had left (no
	// id, empty name).
	insertAgentActionRow(t, ctx, f.Pool, josiah, "labor_unpaid", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","counterparty_actor_id":"`+anne+`","role":"employer","text":"another Lewis Walker"}`, at(19).Add(20*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "labor_unpaid", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","role":"employer","text":"a traveler's job, unmarked"}`, at(19).Add(30*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "labor_unpaid", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","counterparty_visitor":true,"role":"employer","text":"a traveler's job, marked"}`, at(19).Add(40*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, lewis, "labor_unpaid", "Lewis Walker", "", `{"counterparty":"","role":"worker","text":"the employer had left"}`, at(19).Add(50*time.Minute), "ok")
	// The other branch: Lewis's row naming a traveler of Josiah's name, no id.
	insertAgentActionRow(t, ctx, f.Pool, lewis, "labor_unpaid", "Lewis Walker", "", `{"counterparty":"Josiah Thorne","role":"worker","text":"worked for a traveler, unmarked"}`, at(19).Add(55*time.Minute), "ok")
	// The seller's settled row stays unread (LLM-1019).
	insertAgentActionRow(t, ctx, f.Pool, lewis, "settled", "Lewis Walker", "", `{"counterparty":"Josiah Thorne","counterparty_actor_id":"`+josiah+`","text":"Josiah Thorne paid you 4 coins."}`, at(20), "ok")
	// The id keys decide over their paired name keys (LLM-1102). Between them:
	// rows whose id names the other party under a stale name.
	insertAgentActionRow(t, ctx, f.Pool, josiah, "paid", "Josiah Thorne", "", `{"recipient":"Lew Walker","recipient_actor_id":"`+lewis+`","amount":3,"for":"paid under an old name"}`, at(21), "ok")
	insertAgentActionRow(t, ctx, f.Pool, lewis, "labored", "Lewis Walker", "", `{"employer":"Jos Thorne","employer_actor_id":"`+josiah+`","amount":5}`, at(21).Add(10*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "delivered", "Josiah Thorne", "", `{"recipient":"Lewis Walker","recipient_actor_id":"`+lewis+`","item":"whetstone","qty":1}`, at(21).Add(20*time.Minute), "ok")
	// The payer pair: by id under a stale name, and an older row by name only.
	insertAgentActionRow(t, ctx, f.Pool, lewis, "collected", "Lewis Walker", "", `{"payer":"Jos Thorne","payer_actor_id":"`+josiah+`","amount":1,"for":"collected under an old name"}`, at(21).Add(30*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, lewis, "collected", "Lewis Walker", "", `{"payer":"Josiah Thorne","amount":1,"for":"collected by name only"}`, at(21).Add(40*time.Minute), "ok")
	// Not between them: the name is Lewis's, but the id names someone else — a
	// traveler of the same name (a "vstr-" id) or another villager.
	const visitor = "vstr-0000beef"
	insertAgentActionRow(t, ctx, f.Pool, josiah, "paid", "Josiah Thorne", "", `{"recipient":"Lewis Walker","recipient_actor_id":"`+visitor+`","amount":7}`, at(22), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "paid", "Josiah Thorne", "", `{"recipient":"Lewis Walker","recipient_actor_id":"`+anne+`","amount":8}`, at(22).Add(5*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "delivered", "Josiah Thorne", "", `{"recipient":"Lewis Walker","recipient_actor_id":"`+visitor+`","item":"shovel","qty":1}`, at(22).Add(10*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, lewis, "labored", "Lewis Walker", "", `{"employer":"Josiah Thorne","employer_actor_id":"`+anne+`","amount":6}`, at(22).Add(15*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, lewis, "collected", "Lewis Walker", "", `{"payer":"Josiah Thorne","payer_actor_id":"`+anne+`","amount":2}`, at(22).Add(20*time.Minute), "ok")
	// The visitor refund pair: a traveler named Lewis Walker let an order from
	// Josiah lapse. The traveler's order_lapsed row (marker, no id) stays out
	// (above, 18:30), and so must Josiah's refund to the traveler, which
	// carries the traveler's id.
	insertAgentActionRow(t, ctx, f.Pool, josiah, "order_lapsed", "Josiah Thorne", "", `{"counterparty":"Lewis Walker","counterparty_visitor":true,"text":"the traveler's shovel order lapsed"}`, at(22).Add(30*time.Minute), "ok")
	insertAgentActionRow(t, ctx, f.Pool, josiah, "refunded", "Josiah Thorne", "", `{"recipient":"Lewis Walker","recipient_actor_id":"`+visitor+`","amount":6,"item":"shovel"}`, at(22).Add(30*time.Minute), "ok")
	// Outside the window.
	insertAgentActionRow(t, ctx, f.Pool, josiah, "paid", "Josiah Thorne", "", `{"recipient":"Lewis Walker","recipient_actor_id":"`+lewis+`","amount":50}`, loadDayEnd.Add(time.Hour), "ok")

	repo := &ActionLogRepo{pool: f.Pool}
	got, err := repo.LoadDealingsBetween(ctx, josiah, lewis, "Josiah Thorne", "Lewis Walker", loadDayStart, loadDayEnd, 100)
	if err != nil {
		t.Fatalf("LoadDealingsBetween: %v", err)
	}
	var summary []string
	for _, e := range got {
		summary = append(summary, e.Speaker+":"+string(e.Kind))
	}
	want := []string{
		"Josiah Thorne:spoke", "Lewis Walker:spoke", "Anne Walker:spoke",
		"Josiah Thorne:paid", "Josiah Thorne:paid",
		"Lewis Walker:order_lapsed", "Josiah Thorne:booking_lapsed", "Josiah Thorne:order_lapsed", "Josiah Thorne:order_lapsed",
		"Lewis Walker:labor_unpaid", "Josiah Thorne:labor_unpaid",
		"Josiah Thorne:paid", "Lewis Walker:labored", "Josiah Thorne:delivered",
		"Lewis Walker:collected", "Lewis Walker:collected",
	}
	if len(summary) != len(want) {
		t.Fatalf("got %v, want %v", summary, want)
	}
	for i := range want {
		if summary[i] != want[i] {
			t.Fatalf("got %v, want %v", summary, want)
		}
	}
	if got[3].Payload["for"] != "settlement of the whetstone debt" {
		t.Fatalf("payload not decoded: %+v", got[3].Payload)
	}
	if got[7].Payload["text"] != "an older lapse, name only" || got[8].Payload["text"] != "a lapse under an old name" {
		t.Fatalf("the last lapse rows = %+v / %+v, want the name-only one and the stale-name one (the rows naming Anne by id, and the visitor, stay out)", got[7].Payload, got[8].Payload)
	}
	if got[9].Payload["text"] != "unpaid, under an old name" || got[10].Payload["text"] != "could not pay Lewis" {
		t.Fatalf("rows 9-10 = %+v / %+v, want both parties' labor_unpaid rows by id (the one naming Anne, the travelers' and the departed employer's stay out)", got[9].Payload, got[10].Payload)
	}
	if got[11].Payload["for"] != "paid under an old name" {
		t.Fatalf("row 11 = %+v, want the payment under Lewis's old name (the payments naming the traveler or Anne by id stay out)", got[11].Payload)
	}
	if got[14].Payload["for"] != "collected under an old name" || got[15].Payload["for"] != "collected by name only" {
		t.Fatalf("rows 14-15 = %+v / %+v, want the collection by Josiah's id under an old name and the name-only one (the one naming Anne by id stays out)", got[14].Payload, got[15].Payload)
	}
	// The cap holds.
	capped, err := repo.LoadDealingsBetween(ctx, josiah, lewis, "Josiah Thorne", "Lewis Walker", loadDayStart, loadDayEnd, 2)
	if err != nil || len(capped) != 2 {
		t.Fatalf("capped = %d rows, err %v; want 2", len(capped), err)
	}
}

// LLM-1101. Both court reads carry each row's source, so the court render can
// frame an engine row's second-person text as the villager's record rather than
// as the villager speaking.
func TestCourtReads_CarryTheRowSource(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	const (
		ezekiel = "77777777-7777-7777-7777-777777777777"
		mary    = "88888888-8888-8888-8888-888888888888"
	)
	seedActorForLog(t, ctx, f.Pool, ezekiel, "Ezekiel Crane")
	seedActorForLog(t, ctx, f.Pool, mary, "Mary Ellis")
	at := loadDayStart.Add(10 * time.Hour)
	// An agent row (the helper writes source 'agent') in a conversation both
	// were in, so the paired read finds the payment through the shared
	// conversation AND the direct recipient_actor_id test; and an engine row.
	insertAgentActionRow(t, ctx, f.Pool, mary, "spoke", "Mary Ellis", "hud-s", `{"text":"Two coins, then"}`, at.Add(30*time.Second), "ok")
	insertAgentActionRow(t, ctx, f.Pool, ezekiel, "paid", "Ezekiel Crane", "hud-s", `{"recipient":"Mary Ellis","recipient_actor_id":"`+mary+`","amount":2}`, at, "ok")
	if _, err := f.Pool.Exec(ctx,
		`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name)
		 VALUES ($1, $2, 'engine', 'order_lapsed', $3::jsonb, 'ok', 'Ezekiel Crane')`,
		ezekiel, at.Add(time.Minute), `{"role":"seller","counterparty":"Mary Ellis","counterparty_actor_id":"`+mary+`","text":"you"}`); err != nil {
		t.Fatal(err)
	}

	repo := &ActionLogRepo{pool: f.Pool}
	check := func(name string, got []sim.SimDayEvent, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// The payment once, Mary's line after it (heard or shared), then the lapse.
		if len(got) != 3 || got[0].Kind != sim.ActionTypePaid || got[0].Source != "agent" ||
			got[1].Kind != sim.ActionTypeSpoke || got[1].Source != "agent" ||
			got[2].Kind != sim.ActionTypeOrderLapsed || got[2].Source != "engine" {
			t.Fatalf("%s = %+v, want the paid row once and Mary's spoke row from source agent, then the order_lapsed row from source engine", name, got)
		}
	}
	day, err := repo.LoadDayEvents(ctx, ezekiel, loadDayStart, loadDayEnd)
	check("LoadDayEvents", day, err)
	dealings, err := repo.LoadDealingsBetween(ctx, ezekiel, mary, "Ezekiel Crane", "Mary Ellis", loadDayStart, loadDayEnd, 100)
	check("LoadDealingsBetween", dealings, err)
}

// crashingSink writes durable rows straight into agent_action_log, in order,
// the way the production async writer eventually does — and, when keep is
// non-negative, "crashes" after that many rows: the rest never land.
type crashingSink struct {
	pool    Pool
	keep    int
	written int
}

func (s *crashingSink) Append(ctx context.Context, row sim.DurableActionLogRow) error {
	if s.keep >= 0 && s.written >= s.keep {
		return nil
	}
	s.written++
	payload, err := json.Marshal(row.Payload)
	if err != nil {
		return err
	}
	var actor any
	if row.ActorID != "" {
		actor = string(row.ActorID)
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name, durable_seq)
		 VALUES ($1, $2, $3, $4, $5::jsonb, 'ok', $6, $7)`,
		actor, row.OccurredAt, row.Source, string(row.ActionType), string(payload), row.SpeakerName, row.Seq)
	return err
}

// TestIntegration_Court_CrashBetweenRulingAndCheckpoint — the crash window
// code_review raised, at every point the writes can stop: after the first
// `ruled` row, after every `ruled` row but before the payment, and after all of
// them. A ruling is given; the engine dies before the checkpoint, so the reload
// has the case pending and the purses as they were. Recovery reads the record,
// finishes the recorded ruling and writes what is missing; a different second
// ruling is refused; after the next checkpoint and a reload there is one
// ruling and one payment, delivered to everyone, and the case, the purses, the
// coin record and the log agree.
func TestIntegration_Court_CrashBetweenRulingAndCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name string
		keep int // durable rows that land before the crash (3 ruled + 1 paid in all)
	}{
		{"after the first ruled row", 1},
		{"after every ruled row, before the payment", 3},
		{"after every row", 4},
	} {
		t.Run(tc.name, func(t *testing.T) { crashAndRecover(t, tc.keep, false) })
		// LLM-1329: opened on the floor and ruled on between two checkpoints.
		t.Run(tc.name+", a case that no checkpoint has seen", func(t *testing.T) { crashAndRecover(t, tc.keep, true) })
	}
}

// LLM-1329: a case from the open floor is saved when it is opened. A crash before its ruling
// leaves it for the next court, and the write never undoes a ruling that is saved already.
func TestIntegration_CourtCases_SaveOpenedCase(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	c := &sim.CourtCase{ID: "case-0000aa05", FiledAt: time.Now().UTC().Truncate(time.Microsecond), FiledByID: "wendy", FiledByName: "Wendy",
		Parties: []sim.CourtParty{{ActorID: "wendy", Name: "Wendy"}, {ActorID: "josiah", Name: "Josiah Thorne"}}, Complaint: "the shovel broke",
		Status: sim.CourtCaseStatusPending, FromFloor: true}
	w := checkpointableWorld(repo)
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatal(err)
	}
	store := NewCourtCasesRepo(f.Pool)
	if err := store.SaveOpenedCase(ctx, c); err != nil {
		t.Fatal(err)
	}
	load := func() *sim.CourtCase {
		t.Helper()
		loaded, err := LoadWorld(ctx, repo, true)
		if err != nil {
			t.Fatal(err)
		}
		return loaded.CourtCases[c.ID]
	}
	if got := load(); got == nil || got.Status != sim.CourtCaseStatusPending || !got.FromFloor || got.FiledByID != "wendy" || len(got.Parties) != 2 || !got.FiledAt.Equal(c.FiledAt) || got.Complaint != c.Complaint {
		t.Fatalf("after the crash: %+v", got)
	}
	w.CourtCases = map[sim.CourtCaseID]*sim.CourtCase{c.ID: c.Clone()}
	ruled := w.CourtCases[c.ID]
	ruled.Status, ruled.Result, ruled.RuledAt, ruled.Words = sim.CourtCaseStatusRuled, sim.CourtResultNoCase, c.FiledAt.Add(time.Minute), "There is no case."
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveOpenedCase(ctx, c); err != nil {
		t.Fatal(err)
	}
	if got := load(); got.Status != sim.CourtCaseStatusRuled {
		t.Errorf("a late write has undone the ruling: %+v", got)
	}
}

func crashAndRecover(t *testing.T, keep int, fromFloor bool) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	const (
		gideon = "66666666-6666-6666-6666-666666666666"
		josiah = "44444444-4444-4444-4444-444444444444"
		lewis  = "55555555-5555-5555-5555-555555555555"
		caseID = sim.CourtCaseID("case-0000cc01")
	)
	filed := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)

	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		gideon: {ID: gideon, DisplayName: "Constable Gideon Marsh", Kind: sim.KindNPCStateful, State: sim.StateIdle, Inventory: map[sim.ItemKind]int{}},
		josiah: {ID: josiah, DisplayName: "Josiah Thorne", Kind: sim.KindNPCStateful, State: sim.StateIdle, Coins: 17, Inventory: map[sim.ItemKind]int{}},
		lewis:  {ID: lewis, DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Coins: 44, Inventory: map[sim.ItemKind]int{}},
	}
	w.CourtCases = map[sim.CourtCaseID]*sim.CourtCase{caseID: {
		ID: caseID, FiledAt: filed, FiledByID: gideon, FiledByName: "Constable Gideon Marsh",
		Parties:   []sim.CourtParty{{ActorID: josiah, Name: "Josiah Thorne"}, {ActorID: lewis, Name: "Lewis Walker"}},
		Complaint: "the whetstone debt", Status: sim.CourtCaseStatusPending, FromFloor: fromFloor,
	}}
	docket := w.CourtCases
	if fromFloor {
		w.CourtCases = nil // not opened yet
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld before the ruling: %v", err)
	}
	if w.CourtCases = docket; fromFloor {
		if err := NewCourtCasesRepo(f.Pool).SaveOpenedCase(ctx, docket[caseID]); err != nil {
			t.Fatalf("SaveOpenedCase: %v", err)
		}
	}

	// The ruling is given; `keep` of its rows reach the record. No checkpoint.
	w.SetActionLogSink(&crashingSink{pool: f.Pool, keep: keep})
	ruledAt := time.Now().UTC().Truncate(time.Microsecond)
	words := "Josiah Thorne is to hand Lewis Walker ten coins for the whetstone."
	if _, err := sim.ApplyCourtRuling(caseID, sim.CourtRuling{Result: sim.CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker", Amount: 10, Words: words, InPerson: true}, ruledAt).Fn(w); err != nil {
		t.Fatalf("first ruling: %v", err)
	}

	// Crash and reload.
	loaded, err := LoadWorld(ctx, repo, true)
	if err != nil {
		t.Fatalf("LoadWorld after the crash: %v", err)
	}
	if c := loaded.CourtCases[caseID]; c.Status != sim.CourtCaseStatusPending || loaded.Actors[josiah].Coins != 17 {
		t.Fatalf("precondition: reload should have the case pending and the purse at 17; got %s / %d", c.Status, loaded.Actors[josiah].Coins)
	}
	loaded.SetActionLogSink(&crashingSink{pool: f.Pool, keep: -1})

	// Recovery, as the runner does it.
	alr := &ActionLogRepo{pool: f.Pool}
	rec, found, err := alr.LoadCourtRecord(ctx, caseID)
	if err != nil || !found || rec.Ruling == nil {
		t.Fatalf("LoadCourtRecord found=%v ruling=%v err=%v", found, rec.Ruling != nil, err)
	}
	if len(rec.RuledFor) != min(keep, 3) || (len(rec.Payments) == 1) != (keep == 4) {
		t.Fatalf("record: ruled for %d, payment %v; want %d, %v", len(rec.RuledFor), len(rec.Payments) == 1, min(keep, 3), keep == 4)
	}
	ruling, err := sim.CourtRulingFromRecord(rec)
	if err != nil {
		t.Fatalf("CourtRulingFromRecord: %v", err)
	}
	if _, err := sim.ApplyCourtRuling(caseID, ruling, time.Now().UTC()).Fn(loaded); err != nil {
		t.Fatalf("recovery: %v", err)
	}
	if d := loaded.CoinDealingsFor(lewis, josiah, time.Now().UTC()); d.ReceivedTotal != 10 {
		t.Fatalf("coin record after recovery: lewis received %d from josiah, want 10", d.ReceivedTotal)
	}
	if _, err := sim.ApplyCourtRuling(caseID, sim.CourtRuling{Result: sim.CourtResultNoCase, Words: "There is no case."}, time.Now().UTC()).Fn(loaded); err == nil {
		t.Fatal("a second, different ruling was applied to a recovered case")
	}
	if err := SaveWorld(ctx, repo, loaded.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld after recovery: %v", err)
	}

	final, err := LoadWorld(ctx, repo, true)
	if err != nil {
		t.Fatalf("final LoadWorld: %v", err)
	}
	c := final.CourtCases[caseID]
	if c.Status != sim.CourtCaseStatusRuled || c.Result != sim.CourtResultPay || c.Words != words || !c.InPerson ||
		c.AmountOrdered != 10 || c.AmountPaid != 10 || !c.RuledAt.Equal(ruledAt) {
		t.Fatalf("final case = %+v", c)
	}
	if final.Actors[josiah].Coins != 7 || final.Actors[lewis].Coins != 54 {
		t.Fatalf("final purses josiah=%d lewis=%d, want 7 and 54", final.Actors[josiah].Coins, final.Actors[lewis].Coins)
	}
	var paidRows, ruledRows, ruledActors int
	if err := f.Pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE action_type = 'paid' AND payload->>'court_case_id' = $1),
		        count(*) FILTER (WHERE action_type = 'ruled' AND payload->>'case_id' = $1),
		        count(DISTINCT actor_id) FILTER (WHERE action_type = 'ruled' AND payload->>'case_id' = $1)
		   FROM agent_action_log WHERE result = 'ok'`, string(caseID)).Scan(&paidRows, &ruledRows, &ruledActors); err != nil {
		t.Fatal(err)
	}
	if paidRows != 1 || ruledRows != 3 || ruledActors != 3 {
		t.Fatalf("record holds %d paid and %d ruled rows (%d recipients); want 1, 3, 3", paidRows, ruledRows, ruledActors)
	}
	if d := final.CoinDealingsFor(lewis, josiah, time.Now().UTC()); d.ReceivedTotal != 10 {
		t.Fatalf("coin record after reload: lewis received %d from josiah, want 10", d.ReceivedTotal)
	}
}

// TestIntegration_Court_CrashEndsOnlyTheRecordedOrders — LLM-1266 across the
// crash boundary, through the real record, loader and checkpoint. A pay ruling
// that named an open order is given, its `ruled` rows reach the record, and the
// engine dies before the checkpoint: the order reloads Ready and the case
// pending. Recovery must end exactly the recorded order (and a ruling that named
// none — the shape of every record from before LLM-1266 — must end none); after
// the next checkpoint and reload the ended order is closed_by_court in
// pay_ledger, never reloaded, and the case names it.
func TestIntegration_Court_CrashEndsOnlyTheRecordedOrders(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ends  []sim.OrderID
		keep  int
		want1 string
	}{
		{"named, crash after the ruled rows", []sim.OrderID{901}, 3, "closed_by_court"},
		{"named, crash after the first ruled row", []sim.OrderID{901}, 1, "closed_by_court"},
		{"named none (a legacy record)", nil, 3, "ready"},
	} {
		t.Run(tc.name, func(t *testing.T) { crashAndRecoverOrders(t, tc.ends, tc.keep, tc.want1) })
	}
}

func crashAndRecoverOrders(t *testing.T, ends []sim.OrderID, keep int, want901 string) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	const (
		gideon = "66666666-6666-6666-6666-666666666666"
		josiah = "44444444-4444-4444-4444-444444444444"
		lewis  = "55555555-5555-5555-5555-555555555555"
		caseID = sim.CourtCaseID("case-0000cc02")
	)
	if _, err := f.Pool.Exec(ctx, `INSERT INTO item_kind (name, display_label, category) VALUES ('shovel', 'Shovel', 'material')`); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)

	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		gideon: {ID: gideon, DisplayName: "Constable Gideon Marsh", Kind: sim.KindNPCStateful, State: sim.StateIdle, Inventory: map[sim.ItemKind]int{}},
		josiah: {ID: josiah, DisplayName: "Josiah Thorne", Kind: sim.KindNPCStateful, State: sim.StateIdle, Coins: 100, Inventory: map[sim.ItemKind]int{}},
		lewis:  {ID: lewis, DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Coins: 44, Inventory: map[sim.ItemKind]int{}},
	}
	// 901 is the order the ruling names; 902 is owed between the same two and
	// is never named, so it must stay open whatever happens.
	for _, id := range []sim.OrderID{901, 902} {
		w.Orders[id] = &sim.Order{ID: id, LedgerID: sim.LedgerID(id), State: sim.OrderStateReady, SellerID: josiah, BuyerID: lewis,
			Item: "shovel", Qty: 4, Amount: 40, ConsumerIDs: []sim.ActorID{lewis},
			CreatedAt: now.Add(-3 * time.Hour), ReadyBy: now.Add(-3 * time.Hour), ExpiresAt: now.Add(48 * time.Hour)}
	}
	w.CourtCases = map[sim.CourtCaseID]*sim.CourtCase{caseID: {
		ID: caseID, FiledAt: now.Add(-2 * time.Hour), FiledByID: gideon, FiledByName: "Constable Gideon Marsh",
		Parties:   []sim.CourtParty{{ActorID: josiah, Name: "Josiah Thorne"}, {ActorID: lewis, Name: "Lewis Walker"}},
		Complaint: "the shovels never made", Status: sim.CourtCaseStatusPending,
	}}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld before the ruling: %v", err)
	}

	w.SetActionLogSink(&crashingSink{pool: f.Pool, keep: keep})
	if _, err := sim.ApplyCourtRuling(caseID, sim.CourtRuling{Result: sim.CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker",
		Amount: 40, Words: "Josiah Thorne is to hand Lewis Walker forty coins for the shovels.", EndsOrders: ends}, now).Fn(w); err != nil {
		t.Fatalf("first ruling: %v", err)
	}

	// Crash and reload: no checkpoint since the ruling.
	loaded, err := LoadWorld(ctx, repo, true)
	if err != nil {
		t.Fatalf("LoadWorld after the crash: %v", err)
	}
	if loaded.CourtCases[caseID].Status != sim.CourtCaseStatusPending || loaded.Orders[901] == nil || loaded.Orders[901].State != sim.OrderStateReady {
		t.Fatalf("precondition: the case should reload pending and order 901 Ready")
	}
	loaded.SetActionLogSink(&crashingSink{pool: f.Pool, keep: -1})

	alr := &ActionLogRepo{pool: f.Pool}
	rec, found, err := alr.LoadCourtRecord(ctx, caseID)
	if err != nil || !found || rec.Ruling == nil {
		t.Fatalf("LoadCourtRecord found=%v ruling=%v err=%v", found, rec.Ruling != nil, err)
	}
	ruling, err := sim.CourtRulingFromRecord(rec)
	if err != nil {
		t.Fatalf("CourtRulingFromRecord: %v", err)
	}
	if _, err := sim.ApplyCourtRuling(caseID, ruling, time.Now().UTC()).Fn(loaded); err != nil {
		t.Fatalf("recovery: %v", err)
	}
	if err := SaveWorld(ctx, repo, loaded.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld after recovery: %v", err)
	}

	final, err := LoadWorld(ctx, repo, true)
	if err != nil {
		t.Fatalf("final LoadWorld: %v", err)
	}
	status := map[int64]string{}
	rows, err := f.Pool.Query(ctx, `SELECT id, fulfillment_status FROM pay_ledger WHERE id IN (901, 902)`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		var s string
		if err := rows.Scan(&id, &s); err != nil {
			t.Fatal(err)
		}
		status[id] = s
	}
	rows.Close()
	if status[901] != want901 || status[902] != "ready" {
		t.Fatalf("pay_ledger after recovery: 901=%q 902=%q; want %q and ready", status[901], status[902], want901)
	}
	if (final.Orders[901] == nil) != (want901 == "closed_by_court") || final.Orders[902] == nil {
		t.Fatalf("reload: order 901 loaded=%v, 902 loaded=%v", final.Orders[901] != nil, final.Orders[902] != nil)
	}
	c := final.CourtCases[caseID]
	if c.Status != sim.CourtCaseStatusRuled || len(c.EndedOrders) != len(ends) {
		t.Fatalf("final case = %+v; want ruled, ending %v", c, ends)
	}
	// Goods is the catalog's count phrase; this test catalog has no plural label.
	if len(ends) > 0 && (c.EndedOrders[0].OrderID != 901 || c.EndedOrders[0].Paid != 40 || c.EndedOrders[0].Goods == "") {
		t.Fatalf("final case EndedOrders = %+v", c.EndedOrders)
	}
	// Coin: the court's 40 once, and no lapse refund for an ended order.
	if final.Actors[josiah].Coins != 60 || final.Actors[lewis].Coins != 84 {
		t.Fatalf("final purses josiah=%d lewis=%d, want 60 and 84", final.Actors[josiah].Coins, final.Actors[lewis].Coins)
	}
}

// TestIntegration_Court_CrashThenTheNamedOrderLapsesAtLoad — LLM-1266, the
// startup order. The ruling names an order that is already past its time; the
// engine dies before the checkpoint. LoadWorld lapses that order and refunds
// the buyer before the court runner recovers anything, so replaying the ruling
// would pay the buyer twice. Recovery must refuse before any coin moves and
// leave the case pending for the operator.
func TestIntegration_Court_CrashThenTheNamedOrderLapsesAtLoad(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	const (
		gideon = "66666666-6666-6666-6666-666666666666"
		josiah = "44444444-4444-4444-4444-444444444444"
		lewis  = "55555555-5555-5555-5555-555555555555"
		caseID = sim.CourtCaseID("case-0000cc03")
	)
	if _, err := f.Pool.Exec(ctx, `INSERT INTO item_kind (name, display_label, category) VALUES ('shovel', 'Shovel', 'material')`); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{
		gideon: {ID: gideon, DisplayName: "Constable Gideon Marsh", Kind: sim.KindNPCStateful, State: sim.StateIdle, Inventory: map[sim.ItemKind]int{}},
		josiah: {ID: josiah, DisplayName: "Josiah Thorne", Kind: sim.KindNPCStateful, State: sim.StateIdle, Coins: 100, Inventory: map[sim.ItemKind]int{}},
		lewis:  {ID: lewis, DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Coins: 44, Inventory: map[sim.ItemKind]int{}},
	}
	// Past its time but not yet swept: the sweep runs once a minute.
	w.Orders[901] = &sim.Order{ID: 901, LedgerID: 901, State: sim.OrderStateReady, SellerID: josiah, BuyerID: lewis,
		Item: "shovel", Qty: 4, Amount: 40, ConsumerIDs: []sim.ActorID{lewis},
		CreatedAt: now.Add(-72 * time.Hour), ReadyBy: now.Add(-72 * time.Hour), ExpiresAt: now.Add(-time.Minute)}
	w.CourtCases = map[sim.CourtCaseID]*sim.CourtCase{caseID: {
		ID: caseID, FiledAt: now.Add(-2 * time.Hour), FiledByID: gideon, FiledByName: "Constable Gideon Marsh",
		Parties:   []sim.CourtParty{{ActorID: josiah, Name: "Josiah Thorne"}, {ActorID: lewis, Name: "Lewis Walker"}},
		Complaint: "the shovels never made", Status: sim.CourtCaseStatusPending,
	}}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld before the ruling: %v", err)
	}
	w.SetActionLogSink(&crashingSink{pool: f.Pool, keep: 3})
	if _, err := sim.ApplyCourtRuling(caseID, sim.CourtRuling{Result: sim.CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker",
		Amount: 40, Words: "Josiah Thorne is to hand Lewis Walker forty coins for the shovels.", EndsOrders: []sim.OrderID{901}}, now).Fn(w); err != nil {
		t.Fatalf("first ruling: %v", err)
	}

	loaded, err := LoadWorld(ctx, repo, true)
	if err != nil {
		t.Fatalf("LoadWorld after the crash: %v", err)
	}
	if o := loaded.Orders[901]; o == nil || o.State != sim.OrderStateExpired || loaded.Actors[josiah].Coins != 60 || loaded.Actors[lewis].Coins != 84 {
		t.Fatalf("precondition: the load should lapse order 901 and refund its 40 coins (josiah=%d lewis=%d)", loaded.Actors[josiah].Coins, loaded.Actors[lewis].Coins)
	}
	loaded.SetActionLogSink(&crashingSink{pool: f.Pool, keep: -1})

	alr := &ActionLogRepo{pool: f.Pool}
	rec, found, err := alr.LoadCourtRecord(ctx, caseID)
	if err != nil || !found {
		t.Fatalf("LoadCourtRecord found=%v err=%v", found, err)
	}
	ruling, err := sim.CourtRulingFromRecord(rec)
	if err != nil {
		t.Fatalf("CourtRulingFromRecord: %v", err)
	}
	if _, err := sim.ApplyCourtRuling(caseID, ruling, time.Now().UTC()).Fn(loaded); err == nil || !strings.Contains(err.Error(), "left for the operator") {
		t.Fatalf("recovery err = %v, want a refusal left for the operator", err)
	}
	if loaded.CourtCases[caseID].Status != sim.CourtCaseStatusPending || loaded.Actors[josiah].Coins != 60 || loaded.Actors[lewis].Coins != 84 {
		t.Fatalf("a refused recovery moved something: case %s, josiah %d, lewis %d", loaded.CourtCases[caseID].Status, loaded.Actors[josiah].Coins, loaded.Actors[lewis].Coins)
	}
	var paidRows int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM agent_action_log WHERE action_type = 'paid' AND payload->>'court_case_id' = $1`, string(caseID)).Scan(&paidRows); err != nil {
		t.Fatal(err)
	}
	if paidRows != 0 {
		t.Fatalf("%d court payments on record after a refused recovery, want 0", paidRows)
	}
}

// LLM-1319: what the Magistrate asks to see in later cases is written at once and replaced by
// a later one on the same case.
func TestIntegration_CourtRequests(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewCourtRequestsRepo(f.Pool)
	now := time.Now().UTC().Truncate(time.Microsecond)
	load := func() map[sim.CourtCaseID]sim.CourtVisibilityRequest {
		t.Helper()
		rows, err := repo.LoadVisibilityRequests(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[sim.CourtCaseID]sim.CourtVisibilityRequest{}
		for _, q := range rows {
			q.AskedAt = q.AskedAt.UTC()
			if !q.MailedAt.IsZero() {
				q.MailedAt = q.MailedAt.UTC()
			}
			out[q.CaseID] = q
		}
		return out
	}
	save := func(q sim.CourtVisibilityRequest) {
		t.Helper()
		if err := repo.SaveVisibilityRequest(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if got := load(); len(got) != 0 {
		t.Fatalf("a new table holds %v", got)
	}
	// No case is in the database: the next checkpoint saves it, and the request is earlier.
	first := sim.CourtVisibilityRequest{CaseID: "case-0000aa01", Want: "The first", AskedAt: now}
	second := sim.CourtVisibilityRequest{CaseID: "case-0000aa01", Want: "The second", Why: "Because", SceneID: "s", AskedAt: now.Add(time.Minute)}
	save(first)
	if got := load(); got[first.CaseID] != first {
		t.Errorf("loaded %+v, want %+v", got, first)
	}
	save(second)
	if got := load(); len(got) != 1 || got[second.CaseID] != second {
		t.Errorf("loaded %+v, want %+v", got, second)
	}
	second.MailedAt = now.Add(2 * time.Minute)
	save(second)
	if got := load(); got[second.CaseID] != second {
		t.Errorf("with the mark: %+v, want %+v", got, second)
	}
}

// TestLoadDealingsBetween_LapsedWork — LLM-1352: a promised job that never began is between
// the two by the other party's id, from both sides, and a third party's is not.
func TestLoadDealingsBetween_LapsedWork(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	const (
		josiah = "11111111-1111-1111-1111-111111111111"
		lewis  = "22222222-2222-2222-2222-222222222222"
		anne   = "33333333-3333-3333-3333-333333333333"
	)
	seedActorForLog(t, ctx, f.Pool, josiah, "Josiah Thorne")
	seedActorForLog(t, ctx, f.Pool, lewis, "Lewis Walker")
	seedActorForLog(t, ctx, f.Pool, anne, "Anne Walker")
	at := loadDayStart.Add(10 * time.Hour)
	row := func(who, name, other string) {
		insertAgentActionRow(t, ctx, f.Pool, who, "labor_lapsed", name, "", `{"counterparty_actor_id":"`+other+`","labor_id":39}`, at, "ok")
		at = at.Add(time.Minute)
	}
	row(lewis, "Lewis Walker", josiah)
	row(josiah, "Josiah Thorne", lewis)
	row(josiah, "Josiah Thorne", anne)
	got, err := (&ActionLogRepo{pool: f.Pool}).LoadDealingsBetween(ctx, josiah, lewis, "Josiah Thorne", "Lewis Walker", loadDayStart, loadDayEnd, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Speaker != "Lewis Walker" || got[1].Speaker != "Josiah Thorne" {
		t.Errorf("rows = %+v, want Lewis's and Josiah's on each other", got)
	}
}
