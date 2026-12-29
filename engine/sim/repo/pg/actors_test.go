package pg

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// TestValidateFacing covers the facing write-path coalesce + enum guard:
// empty -> 'south' (schema default), valid enum members pass through, and a
// non-empty bad value is rejected before SQL so a CHECK violation can't fail
// the whole checkpoint Tx late.
func TestValidateFacing(t *testing.T) {
	for _, tc := range []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "south", false},
		{"north", "north", false},
		{"south", "south", false},
		{"east", "east", false},
		{"west", "west", false},
		{"South", "", true},     // wrong case — CHECK is exact
		{"northeast", "", true}, // not a member
		{"garbage", "", true},
	} {
		got, err := validateFacing(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("validateFacing(%q): want error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("validateFacing(%q): unexpected error %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("validateFacing(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// pgxmock-based tests for ActorsRepo (Slice 1, ZBBS-WORK-243). Asserts
// SQL shape + arg bindings + nullable scan mapping. Real-pg behaviors
// (CHECK constraints, FK CASCADE, advisory lock blocking, UNIQUE
// constraints) land with the testcontainers smoke slice (parked
// pending migrations/baseline.sql).
//
// Actor IDs follow v1-UUID-as-text shape (same posture as Structures /
// Huddles slices). The `*::text` cast in loadAllSQLA lets pgxmock
// return bare strings.

// Predictable actor IDs.
const (
	actA = "00000000-0000-0000-0000-aaaaaaaaaaa1"
	actB = "00000000-0000-0000-0000-bbbbbbbbbbb2"
	actC = "00000000-0000-0000-0000-ccccccccccc3"
	actV = "00000000-0000-0000-0000-deadbeef0001" // visitor actor
	objX = "11111111-1111-1111-1111-111111111111" // a village object (dwell credit)
)

// Predictable timestamps. Use a fixed point so test expectations stay
// stable across runs.
var (
	tsTickedAt = time.Date(2026, 5, 19, 14, 30, 0, 0, time.UTC)
	tsBreak    = time.Date(2026, 5, 19, 15, 0, 0, 0, time.UTC)
	tsSleep    = time.Date(2026, 5, 19, 22, 0, 0, 0, time.UTC)
	tsEntered  = time.Date(2026, 5, 19, 8, 0, 0, 0, time.UTC)
)

func newMockPoolA(t *testing.T) (pgxmock.PgxPoolIface, *ActorsRepo) {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(mock.Close)
	return mock, NewActorsRepo(mock)
}

// actorParentColumns is the SELECT column ordering for the parent
// LoadAll query. Centralized so per-test row builders stay in sync if
// the column list changes.
func actorParentColumns() []string {
	return []string{
		"id", "display_name", "current_x", "current_y",
		"inside_structure_id", "current_huddle_id", "inside_room_id",
		"home_structure_id", "work_structure_id",
		"coins", "llm_memory_agent", "role", "login_username",
		"schedule_start_minute", "schedule_end_minute",
		"last_agent_tick_at", "break_until", "sleeping_until",
		"estate_rate_assessed_at",
		"move_attempt_counter", "sim_state",
		"sprite_id", "facing",
		"admin", "move_destination",
		"production_item", "production_batch_qty", "production_remaining_seconds",
		"town_repair_object_id", "town_repair_bounty", "town_repair_started_at", "town_repair_until",
		"livestock_yield",
		"wearing",
		"closed_until",
		"standing", "standing_rank_seen",
		"lantern_lit_until", "lantern_candle_left_seconds",
		"farm_tools_worn_qty", "farm_tools_worn_at",
		"estate_rate_paid_coins", "estate_rate_paid_by", "estate_rate_paid_at",
		"wright_job_kind", "wright_job_order_id",
		"room_square_x", "room_square_y", "room_square_room", "room_chore",
		"room_square_structure_id",
		"production_total_seconds",
		"production_inputs",
		"presence", "away_since", "away_coins",
		"guest_village_id", "guest_village", "guest_home_id", "guest_trip",
		"guest_since", "guest_leaves_on", "guest_shop", "guest_visits",
		"guest_session",
	}
}

// emptyNeedRows / emptyInvRows: no-row sets for the child-table
// LoadAll queries. Used in tests that only exercise the parent path.
func emptyNeedRows() *pgxmock.Rows {
	return pgxmock.NewRows([]string{"actor_id", "key", "value"})
}

func emptyInvRows() *pgxmock.Rows {
	return pgxmock.NewRows([]string{"actor_id", "item_kind", "quantity", "uses_left", "worn_minutes_left", "worn_spares", "bought_from", "bought_at"})
}

// --- Slice 2 continuity-tier column lists + empty-row builders -----------

func relationshipColumns() []string {
	return []string{
		"actor_id", "other_actor_id", "summary_text", "salient_facts",
		"interaction_count", "last_interaction_at", "last_consolidated_at",
		"created_at", "updated_at", "dropped_fact_count",
	}
}

func narrativeColumns() []string {
	return []string{
		"actor_id", "seed_text", "evolving_summary", "about_me",
		"last_consolidated_at", "created_at", "updated_at",
	}
}

func acquaintanceColumns() []string {
	return []string{"actor_id", "other_name", "first_interacted_at"}
}

func emptyRelRows() *pgxmock.Rows  { return pgxmock.NewRows(relationshipColumns()) }
func emptyNarrRows() *pgxmock.Rows { return pgxmock.NewRows(narrativeColumns()) }
func emptyAcqRows() *pgxmock.Rows  { return pgxmock.NewRows(acquaintanceColumns()) }

// oneBareActorRows returns a parent result set with a single all-nullable
// actA row, for continuity child-loader tests that just need a valid
// parent to attach to.
func oneBareActorRows() *pgxmock.Rows {
	return pgxmock.NewRows(actorParentColumns()).AddRow(
		actA, "Hannah", 0, 0,
		(*string)(nil), (*string)(nil), (*int64)(nil),
		(*string)(nil), (*string)(nil),
		20, (*string)(nil), (*string)(nil), (*string)(nil),
		(*int16)(nil), (*int16)(nil),
		(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
		(*time.Time)(nil), // estate_rate_assessed_at — never assessed
		int64(0), "idle",
		(*string)(nil), "south",
		false, []byte(nil), "", 0, int64(0),
		"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
		[]byte(nil),       // livestock_yield — not an animal (LLM-797)
		[]string{},        // wearing — nothing worn (LLM-800)
		(*time.Time)(nil), // closed_until — not closed early (LLM-817)
		0, "",             // standing / standing_rank_seen (LLM-892)
		(*time.Time)(nil), 0, // lantern never lit, no stub (LLM-846)
		(*int)(nil), (*time.Time)(nil), // farm_tools_worn — no upkeep loss (LLM-1005)
		(*int)(nil), (*string)(nil), (*time.Time)(nil), // estate_rate_paid — none (LLM-1016)
		"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
		nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
		int64(0),                     // production_total_seconds — no cycle (LLM-1256)
		[]byte(nil),                  // production_inputs — no cycle (LLM-1538)
		"here", (*time.Time)(nil), 0, // presence, away_since, away_coins (LLM-1542)
		(*string)(nil), (*string)(nil), (*string)(nil), (*string)(nil), // guest_* (LLM-1544)
		(*time.Time)(nil), (*time.Time)(nil), (*string)(nil), (*int)(nil), // guest_* of the visit (LLM-1547)
		(*string)(nil), // guest_session (LLM-1552)
	)
}

// expectLoadAllContinuityEmpty programs empty result sets for the three
// continuity child queries (relationship / narrative / acquaintance) so
// parent-focused LoadAll tests don't have to spell them out.
func expectLoadAllContinuityEmpty(mock pgxmock.PgxPoolIface) {
	mock.ExpectQuery(`FROM actor_relationship\b`).WillReturnRows(emptyRelRows())
	mock.ExpectQuery(`FROM actor_narrative_state\b`).WillReturnRows(emptyNarrRows())
	mock.ExpectQuery(`FROM npc_acquaintance\b`).WillReturnRows(emptyAcqRows())
}

// expectActorContinuityTailsEmpty programs the relationship + narrative +
// acquaintance nextval/delete tails with no UPSERTs (the standard suffix
// when the snapshot has no continuity rows). Mirrors
// expectActorSaveSnapshotChildTails for the Slice 2 tiers.
func expectActorContinuityTailsEmpty(mock pgxmock.PgxPoolIface, relGen, narrGen, acqGen int64) {
	mock.ExpectQuery(`SELECT nextval\('actor_relationship_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(relGen))
	mock.ExpectExec(`DELETE FROM actor_relationship .*WHERE snapshot_gen < \$1`).
		WithArgs(relGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectQuery(`SELECT nextval\('actor_narrative_state_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(narrGen))
	mock.ExpectExec(`DELETE FROM actor_narrative_state .*WHERE snapshot_gen < \$1`).
		WithArgs(narrGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectQuery(`SELECT nextval\('npc_acquaintance_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(acqGen))
	mock.ExpectExec(`DELETE FROM npc_acquaintance .*WHERE snapshot_gen < \$1`).
		WithArgs(acqGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
}

// expectActorSaveSnapshotPrelude programs advisory lock + parent
// nextval. Called once per SaveSnapshot test.
func expectActorSaveSnapshotPrelude(mock pgxmock.PgxPoolIface, actorGen int64) {
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(hashtext\('actor_snapshot'`).
		WillReturnResult(pgconn.NewCommandTag("SELECT 1"))
	mock.ExpectQuery(`SELECT nextval\('actor_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(actorGen))
}

// expectActorSaveSnapshotChildTails programs the need + inventory
// nextval/delete tails (the standard suffix once parent UPSERTs are
// declared). Need + inventory UPSERTs are programmed per-test.
func expectActorSaveSnapshotChildTails(mock pgxmock.PgxPoolIface, needGen, invGen int64) {
	mock.ExpectQuery(`SELECT nextval\('actor_need_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(needGen))
	// Need UPSERTs (if any) are programmed by the test before this.
	mock.ExpectExec(`DELETE FROM actor_need .*WHERE snapshot_gen < \$1`).
		WithArgs(needGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectQuery(`SELECT nextval\('actor_inventory_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(invGen))
	// Inventory UPSERTs (if any) are programmed by the test before this.
	mock.ExpectExec(`DELETE FROM actor_inventory .*WHERE snapshot_gen < \$1`).
		WithArgs(invGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
}

// --- Slice 3 final-tier column lists + empty-row / tail builders ----------

func dwellCreditColumns() []string {
	return []string{
		"actor_id", "object_id", "attribute", "source",
		"last_credited_at", "remaining_ticks", "dwell_delta", "dwell_period_minutes", "item_kind",
	}
}

func roomAccessColumns() []string {
	return []string{
		"actor_id", "room_id", "granted_via_ledger_id",
		"granted_at", "expires_at", "active",
	}
}

func attributeColumns() []string {
	return []string{"actor_id", "slug", "params"}
}

func emptyDwellRows() *pgxmock.Rows      { return pgxmock.NewRows(dwellCreditColumns()) }
func emptyRoomAccessRows() *pgxmock.Rows { return pgxmock.NewRows(roomAccessColumns()) }
func emptyAttrRows() *pgxmock.Rows       { return pgxmock.NewRows(attributeColumns()) }

func knownPlaceColumns() []string {
	return []string{"actor_id", "place_ref", "place_kind", "affordances", "first_learned_at", "last_experienced_at"}
}
func emptyKnownPlaceRows() *pgxmock.Rows { return pgxmock.NewRows(knownPlaceColumns()) }

// expectLoadAllSlice3Empty programs empty result sets for the Slice 3 child
// queries (dwell credit / room access / attribute), in LoadAll order. Pairs
// with expectLoadAllContinuityEmpty for the full post-inventory child suffix.
// (The actor_produce_state tier is retired with continuous auto-produce —
// LLM-319; the in-flight production cycle rides the actor row itself.)
func expectLoadAllSlice3Empty(mock pgxmock.PgxPoolIface) {
	mock.ExpectQuery(`FROM actor_dwell_credit\b`).WillReturnRows(emptyDwellRows())
	mock.ExpectQuery(`FROM room_access\b`).WillReturnRows(emptyRoomAccessRows())
	mock.ExpectQuery(`FROM actor_attribute\b`).WillReturnRows(emptyAttrRows())
	mock.ExpectQuery(`FROM actor_known_place\b`).WillReturnRows(emptyKnownPlaceRows())
	mock.ExpectQuery(`FROM actor_away_item\b`).WillReturnRows(emptyAwayItemRows())
	mock.ExpectQuery(`FROM actor_visit\b`).WillReturnRows(pgxmock.NewRows([]string{"actor_id", "trip", "village_id", "village", "began_at", "ended_at", "told", "met", "let_in_at"}))
	mock.ExpectQuery(`FROM actor_journey\b`).WillReturnRows(pgxmock.NewRows([]string{"actor_id", "trip", "village_id", "village", "nights", "carries", "heard_at"}))
}

func emptyAwayItemRows() *pgxmock.Rows {
	return pgxmock.NewRows([]string{"actor_id", "item_kind", "quantity", "worn", "bought_from", "bought_at"})
}

// expectActorSlice3TailsEmpty programs the dwell-credit + room-access +
// attribute nextval/delete tails with no UPSERTs (the standard suffix when
// the snapshot has no Slice 3 rows). Mirrors expectActorContinuityTailsEmpty
// for the Slice 3 tiers. (No produce-state tier — retired by LLM-319.)
func expectActorSlice3TailsEmpty(mock pgxmock.PgxPoolIface, dwellGen, roomGen, attrGen int64) {
	mock.ExpectQuery(`SELECT nextval\('actor_dwell_credit_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(dwellGen))
	mock.ExpectExec(`DELETE FROM actor_dwell_credit .*WHERE snapshot_gen < \$1`).
		WithArgs(dwellGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectQuery(`SELECT nextval\('room_access_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(roomGen))
	mock.ExpectExec(`DELETE FROM room_access .*WHERE snapshot_gen < \$1`).
		WithArgs(roomGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectQuery(`SELECT nextval\('actor_attribute_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(attrGen))
	mock.ExpectExec(`DELETE FROM actor_attribute .*WHERE snapshot_gen < \$1`).
		WithArgs(attrGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	// LLM-77 known-place tier — the last tier, no UPSERTs in the empty case.
	// Gen derived from attrGen so callers need not thread another argument.
	knownPlaceGen := attrGen + 1
	mock.ExpectQuery(`SELECT nextval\('actor_known_place_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(knownPlaceGen))
	mock.ExpectExec(`DELETE FROM actor_known_place .*WHERE snapshot_gen < \$1`).
		WithArgs(knownPlaceGen).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectExec(`DELETE FROM actor_away_item`).WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectExec(`DELETE FROM actor_journey`).WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectExec(`DELETE FROM actor_visit`).WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
}

// --- LoadAll happy path ---------------------------------------------------

// TestActorsRepo_LoadAll_HappyPath — full-shape actor with all nullable
// fields populated. Also covers the cross-aggregate carry-forward
// columns (Slice 11 current_huddle_id, Slice 12 home/work/inside
// structure refs + inside_room_id) — they arrive as `*string` /
// `*int64` scans and land on the v2 sim.Actor fields with the
// empty-string / zero-int sentinels.
func TestActorsRepo_LoadAll_HappyPath(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)

	insideStr := "00000000-0000-0000-0000-1111aaaaaaaa"
	huddleID := "00000000-0000-0000-0000-2222bbbbbbbb"
	homeStr := "00000000-0000-0000-0000-3333cccccccc"
	workStr := "00000000-0000-0000-0000-4444dddddddd"
	roomID := int64(42)
	startMin := int16(540) // 09:00
	endMin := int16(1020)  // 17:00

	mock.ExpectQuery(`FROM actor\b`).
		WillReturnRows(pgxmock.NewRows(actorParentColumns()).
			AddRow(
				actA, "Mira", 5, 10,
				&insideStr, &huddleID, &roomID,
				&homeStr, &workStr,
				20, ptrStr("mira-agent"), ptrStr("tavernkeeper"), (*string)(nil),
				&startMin, &endMin,
				&tsTickedAt, &tsBreak, &tsSleep,
				(*time.Time)(nil), // estate_rate_assessed_at — never assessed
				int64(7), "working",
				ptrStr("00000000-0000-0000-0000-5555eeeeeeee"), "east",
				true, []byte(`{"kind":"structure_enter","structure_id":"00000000-0000-0000-0000-3333cccccccc"}`),
				"horseshoe", 4, int64(900), // in-flight production cycle (LLM-319)
				"00000000-0000-0000-0000-6666ffffffff", 25, &tsBreak, &tsSleep, // in-flight town repair (LLM-737)
				[]byte(`{"gather_item":"milk","available_quantity":3,"max_quantity":4,"refresh_mode":"periodic","refresh_period_hours":12,"fed_bonus":4}`), // a milking animal's row (LLM-797)
				[]string{"duck_pendant"}, // wearing (LLM-800)
				&tsSleep,                 // closed_until — closed early (LLM-817)
				30, "sojourner",          // standing / standing_rank_seen (LLM-892)
				&tsSleep, 1200, // lantern_lit_until / lantern_candle_left_seconds (LLM-846)
				func() *int { v := 3; return &v }(), &tsSleep, // farm_tools_worn — 3 shovels worn (LLM-1005)
				func() *int { v := 38; return &v }(), func() *string { v := "Constable Gideon Marsh"; return &v }(), &tsSleep, // estate_rate_paid (LLM-1016)
				"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
				func() *int { v := 11; return &v }(), func() *int { v := 6; return &v }(), "hall", "sweep", insideStr, // a square in the hall of the building they are in, at a chore (LLM-1250)
				int64(1500),                         // production_total_seconds — the cycle opened at 1500 s of work (LLM-1256)
				[]byte(`[{"item":"iron","qty":2}]`), // production_inputs (LLM-1538)
				"here", (*time.Time)(nil), 0,        // presence, away_since, away_coins (LLM-1542)
				(*string)(nil), (*string)(nil), (*string)(nil), (*string)(nil), // guest_* (LLM-1544)
				(*time.Time)(nil), (*time.Time)(nil), (*string)(nil), (*int)(nil), // guest_* of the visit (LLM-1547)
				(*string)(nil), // guest_session (LLM-1552)
			).
			AddRow(
				actB, "Bare", 0, 0,
				(*string)(nil), (*string)(nil), (*int64)(nil),
				(*string)(nil), (*string)(nil),
				20, (*string)(nil), (*string)(nil), (*string)(nil),
				(*int16)(nil), (*int16)(nil),
				(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
				(*time.Time)(nil), // estate_rate_assessed_at — never assessed
				int64(0), "idle",
				(*string)(nil), "south",
				false, []byte(nil), "", 0, int64(0), // idle production sentinel (LLM-319)
				"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
				[]byte(nil),       // livestock_yield — not an animal (LLM-797)
				[]string{},        // wearing — nothing worn (LLM-800)
				(*time.Time)(nil), // closed_until — not closed early (LLM-817)
				0, "",             // standing / standing_rank_seen (LLM-892)
				(*time.Time)(nil), 0, // lantern never lit, no stub (LLM-846)
				(*int)(nil), (*time.Time)(nil), // farm_tools_worn — no upkeep loss (LLM-1005)
				(*int)(nil), (*string)(nil), (*time.Time)(nil), // estate_rate_paid — none (LLM-1016)
				"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
				nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
				int64(0),                     // production_total_seconds — no cycle (LLM-1256)
				[]byte(nil),                  // production_inputs — no cycle (LLM-1538)
				"here", (*time.Time)(nil), 0, // presence, away_since, away_coins (LLM-1542)
				(*string)(nil), (*string)(nil), (*string)(nil), (*string)(nil), // guest_* (LLM-1544)
				(*time.Time)(nil), (*time.Time)(nil), (*string)(nil), (*int)(nil), // guest_* of the visit (LLM-1547)
				(*string)(nil), // guest_session (LLM-1552)
			))

	mock.ExpectQuery(`FROM actor_need\b`).
		WillReturnRows(pgxmock.NewRows([]string{"actor_id", "key", "value"}).
			AddRow(actA, "hunger", 4).
			AddRow(actA, "tiredness", 18))

	usesLeft := 5
	wornLeft := 240
	boughtFrom := "Josiah Thorne"
	boughtAt := time.Date(2026, 12, 18, 13, 16, 0, 0, time.UTC)
	mock.ExpectQuery(`FROM actor_inventory\b`).
		WillReturnRows(pgxmock.NewRows([]string{"actor_id", "item_kind", "quantity", "uses_left", "worn_minutes_left", "worn_spares", "bought_from", "bought_at"}).
			AddRow(actA, "ale", 3, (*int)(nil), (*int)(nil), []int(nil), (*string)(nil), (*time.Time)(nil)).
			AddRow(actA, "coin_purse", 1, (*int)(nil), (*int)(nil), []int(nil), (*string)(nil), (*time.Time)(nil)).
			AddRow(actA, "skillet", 2, &usesLeft, (*int)(nil), []int(nil), (*string)(nil), (*time.Time)(nil)). // durable-tool wear (LLM-330)
			AddRow(actA, "coat", 2, (*int)(nil), &wornLeft, []int{90}, &boughtFrom, &boughtAt))                // garment wear (LLM-422)

	expectLoadAllContinuityEmpty(mock)
	expectLoadAllSlice3Empty(mock)

	got, err := repo.LoadAll(context.Background())
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}

	a := got[actA]
	if a == nil {
		t.Fatal("actA missing")
	}
	if a.Yield == nil || *a.Yield.Row.AvailableQuantity != 3 || a.Yield.FedBonus != 4 || a.Yield.Row.GatherItem != "milk" {
		t.Errorf("actA Yield = %+v, want 3 milk with a bonus of 4 (LLM-797)", a.Yield)
	}
	if a.DisplayName != "Mira" {
		t.Errorf("actA DisplayName = %q", a.DisplayName)
	}
	if a.Pos != (sim.TilePos{X: 5, Y: 10}) {
		t.Errorf("actA pos = (%d,%d)", a.Pos.X, a.Pos.Y)
	}
	if string(a.InsideStructureID) != insideStr {
		t.Errorf("InsideStructureID = %q want %q", a.InsideStructureID, insideStr)
	}
	if string(a.CurrentHuddleID) != huddleID {
		t.Errorf("CurrentHuddleID = %q want %q", a.CurrentHuddleID, huddleID)
	}
	if int64(a.InsideRoomID) != roomID {
		t.Errorf("InsideRoomID = %d want %d", a.InsideRoomID, roomID)
	}
	if string(a.HomeStructureID) != homeStr || string(a.WorkStructureID) != workStr {
		t.Errorf("Home/Work = %q/%q", a.HomeStructureID, a.WorkStructureID)
	}
	if a.Coins != 20 {
		t.Errorf("Coins = %d", a.Coins)
	}
	if a.LLMAgent != "mira-agent" || a.Role != "tavernkeeper" {
		t.Errorf("LLMAgent=%q Role=%q", a.LLMAgent, a.Role)
	}
	if a.Kind != sim.KindNPCStateful {
		t.Errorf("actA Kind = %d, want KindNPCStateful (own VA)", a.Kind)
	}
	if a.LoginUsername != "" {
		t.Errorf("LoginUsername = %q want empty", a.LoginUsername)
	}
	if a.ScheduleStartMin == nil || *a.ScheduleStartMin != int(startMin) {
		t.Errorf("ScheduleStartMin = %v", a.ScheduleStartMin)
	}
	if a.ScheduleEndMin == nil || *a.ScheduleEndMin != int(endMin) {
		t.Errorf("ScheduleEndMin = %v", a.ScheduleEndMin)
	}
	if a.LastTickedAt == nil || !a.LastTickedAt.Equal(tsTickedAt) {
		t.Errorf("LastTickedAt = %v", a.LastTickedAt)
	}
	if a.BreakUntil == nil || !a.BreakUntil.Equal(tsBreak) {
		t.Errorf("BreakUntil = %v", a.BreakUntil)
	}
	if a.ClosedUntil == nil || !a.ClosedUntil.Equal(tsSleep) {
		t.Errorf("ClosedUntil = %v", a.ClosedUntil)
	}
	if a.Standing != 30 || a.StandingRankSeen != "sojourner" {
		t.Errorf("Standing / StandingRankSeen = %d / %q, want 30 / sojourner", a.Standing, a.StandingRankSeen)
	}
	if !a.LanternLitUntil.Equal(tsSleep) || a.LanternCandleLeft != 20*time.Minute {
		t.Errorf("LanternLitUntil / LanternCandleLeft = %v / %v, want %v / 20m", a.LanternLitUntil, a.LanternCandleLeft, tsSleep)
	}
	if a.FarmToolsWorn == nil || a.FarmToolsWorn.Qty != 3 || !a.FarmToolsWorn.At.Equal(tsSleep) {
		t.Errorf("FarmToolsWorn = %+v, want 3 at %v", a.FarmToolsWorn, tsSleep)
	}
	if p := a.EstateRatePaid; p == nil || p.Coins != 38 || p.CollectedBy != "Constable Gideon Marsh" || !p.At.Equal(tsSleep) {
		t.Errorf("EstateRatePaid = %+v, want 38 by Constable Gideon Marsh at %v", p, tsSleep)
	}
	if a.SleepingUntil == nil || !a.SleepingUntil.Equal(tsSleep) {
		t.Errorf("SleepingUntil = %v", a.SleepingUntil)
	}
	if a.RoomSquare == nil || *a.RoomSquare != (roomlayout.Square{X: 11, Y: 6}) || a.RoomSquareRoom != "hall" || a.RoomChore != "sweep" {
		t.Errorf("RoomSquare / RoomSquareRoom / RoomChore = %v / %q / %q, want (11,6) / hall / sweep", a.RoomSquare, a.RoomSquareRoom, a.RoomChore)
	}
	if int64(a.MoveAttemptCounter) != 7 {
		t.Errorf("MoveAttemptCounter = %d", a.MoveAttemptCounter)
	}
	if string(a.State) != "working" {
		t.Errorf("State = %q", a.State)
	}
	if string(a.SpriteID) != "00000000-0000-0000-0000-5555eeeeeeee" {
		t.Errorf("SpriteID = %q", a.SpriteID)
	}
	if a.Facing != "east" {
		t.Errorf("Facing = %q want east", a.Facing)
	}
	if !a.IsAdmin {
		t.Errorf("IsAdmin = false, want true (admin column loaded)")
	}
	if a.ResumeDestination == nil ||
		a.ResumeDestination.Kind != sim.MoveDestinationStructureEnter ||
		a.ResumeDestination.StructureID == nil ||
		string(*a.ResumeDestination.StructureID) != homeStr {
		t.Errorf("ResumeDestination = %+v, want structure_enter %q (ZBBS-HOME-449)", a.ResumeDestination, homeStr)
	}
	// LLM-319: the in-flight production cycle rehydrates from the actor row's
	// three production columns; LastProgressAt is deliberately left ZERO so the
	// first post-restart produce tick stamps the anchor without crediting —
	// engine downtime never counts as work.
	if act := a.SourceActivity; !act.IsHandTownRepair() || act.ObjectID != "00000000-0000-0000-0000-6666ffffffff" ||
		act.Bounty != 25 || !act.StartedAt.Equal(tsBreak) || !act.Until.Equal(tsSleep) {
		t.Errorf("SourceActivity = %+v, want the hand's town repair at 25 until %v (LLM-737)", act, tsSleep)
	}
	if len(a.Wearing) != 1 || a.Wearing[0] != "duck_pendant" {
		t.Errorf("Wearing = %v, want [duck_pendant] (LLM-800)", a.Wearing)
	}
	if pa := a.ProductionActivity; pa == nil || pa.Item != "horseshoe" || pa.BatchQty != 4 || pa.RemainingSeconds != 900 || pa.TotalSeconds != 1500 {
		t.Errorf("ProductionActivity = %+v, want horseshoe/4/900 of 1500 (LLM-319, LLM-1256)", a.ProductionActivity)
	} else if !pa.LastProgressAt.IsZero() {
		t.Errorf("LastProgressAt = %v, want zero on load — downtime never counts as work (LLM-319)", pa.LastProgressAt)
	}
	if pa := a.ProductionActivity; pa == nil || !slices.Equal(pa.Inputs, []sim.ItemKindQty{{Kind: "iron", Qty: 2}}) {
		t.Errorf("ProductionActivity = %+v, want the 2 iron it took (LLM-1538)", pa)
	}
	if len(a.Needs) != 2 || a.Needs["hunger"] != 4 || a.Needs["tiredness"] != 18 {
		t.Errorf("Needs = %v", a.Needs)
	}
	if len(a.Inventory) != 4 || a.Inventory["ale"] != 3 || a.Inventory["skillet"] != 2 || a.Inventory["coat"] != 2 {
		t.Errorf("Inventory = %v", a.Inventory)
	}
	// LLM-330: a non-NULL uses_left restores the in-use tool's wear; NULL rows
	// leave no entry.
	if len(a.ToolWear) != 1 || a.ToolWear["skillet"] != 5 {
		t.Errorf("ToolWear = %v, want skillet:5", a.ToolWear)
	}
	// LLM-422: a non-NULL worn_minutes_left restores the in-use garment's wear;
	// NULL rows leave no entry. The coat's worn_minutes_left (240) lands, the
	// skillet's tool wear does not bleed into GarmentWear.
	if len(a.GarmentWear) != 1 || a.GarmentWear["coat"] != 240 {
		t.Errorf("GarmentWear = %v, want coat:240", a.GarmentWear)
	}
	if len(a.WornSpares) != 1 || !slices.Equal(a.WornSpares["coat"], []int{90}) {
		t.Errorf("WornSpares = %v, want coat:[90] (LLM-1192)", a.WornSpares)
	}
	if want := (sim.Purchase{Seller: boughtFrom, At: boughtAt}); len(a.BoughtFrom) != 1 || a.BoughtFrom["coat"] != want {
		t.Errorf("BoughtFrom = %v, want coat:%v only (LLM-1462)", a.BoughtFrom, want)
	}

	// Bare actor with all-NULL nullable fields.
	b := got[actB]
	if b == nil {
		t.Fatal("actB missing")
	}
	if b.InsideStructureID != "" || b.CurrentHuddleID != "" || b.HomeStructureID != "" || b.WorkStructureID != "" {
		t.Errorf("actB IDs not empty: in=%q hud=%q home=%q work=%q",
			b.InsideStructureID, b.CurrentHuddleID, b.HomeStructureID, b.WorkStructureID)
	}
	if int64(b.InsideRoomID) != 0 {
		t.Errorf("actB InsideRoomID = %d, want 0", b.InsideRoomID)
	}
	if b.RoomSquare != nil || b.RoomSquareRoom != "" || b.RoomChore != "" {
		t.Errorf("actB RoomSquare / RoomSquareRoom / RoomChore = %v / %q / %q, want none", b.RoomSquare, b.RoomSquareRoom, b.RoomChore)
	}
	if b.LLMAgent != "" || b.Role != "" || b.LoginUsername != "" {
		t.Errorf("actB strings not empty")
	}
	// Regression lock for ZBBS-HOME-317: a driver-less actor must classify as
	// KindDecorative. Before the fix LoadAll left Kind at its zero value
	// (KindNPCStateful), so this row would have come back as a stateful NPC.
	if b.Kind != sim.KindDecorative {
		t.Errorf("actB Kind = %d, want KindDecorative (no login, no agent)", b.Kind)
	}
	if b.ScheduleStartMin != nil || b.ScheduleEndMin != nil {
		t.Errorf("actB schedule not nil: %v/%v", b.ScheduleStartMin, b.ScheduleEndMin)
	}
	if b.LastTickedAt != nil || b.BreakUntil != nil || b.SleepingUntil != nil {
		t.Errorf("actB time ptrs not nil")
	}
	if b.ResumeDestination != nil {
		t.Errorf("actB ResumeDestination = %+v, want nil (NULL move_destination)", b.ResumeDestination)
	}
	if b.SpriteID != "" {
		t.Errorf("actB SpriteID = %q, want empty (NULL sprite_id)", b.SpriteID)
	}
	if b.Facing != "south" {
		t.Errorf("actB Facing = %q, want south", b.Facing)
	}
	if b.IsAdmin {
		t.Errorf("actB IsAdmin = true, want false")
	}
	if int64(b.MoveAttemptCounter) != 0 {
		t.Errorf("actB MoveAttemptCounter = %d", b.MoveAttemptCounter)
	}
	if b.ProductionActivity != nil {
		t.Errorf("actB ProductionActivity = %+v, want nil (idle ''/0/0 sentinel — LLM-319)", b.ProductionActivity)
	}
	if b.SourceActivity != nil {
		t.Errorf("actB SourceActivity = %+v, want nil (idle town-repair sentinel — LLM-737)", b.SourceActivity)
	}
	if len(b.Needs) != 0 || len(b.Inventory) != 0 {
		t.Errorf("actB Needs=%v Inventory=%v", b.Needs, b.Inventory)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_LoadAll_OrphanNeed — child need row whose parent actor
// isn't in the loaded set surfaces as a clean error (schema drift
// signal). FK CASCADE makes this unreachable from valid writes.
func TestActorsRepo_LoadAll_OrphanNeed(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)

	mock.ExpectQuery(`FROM actor\b`).
		WillReturnRows(pgxmock.NewRows(actorParentColumns())) // empty

	mock.ExpectQuery(`FROM actor_need\b`).
		WillReturnRows(pgxmock.NewRows([]string{"actor_id", "key", "value"}).
			AddRow(actA, "hunger", 4))

	// inventory not reached due to error.

	_, err := repo.LoadAll(context.Background())
	if err == nil {
		t.Fatal("LoadAll: want orphan-need error, got nil")
	}
	if !strings.Contains(err.Error(), "orphan need row") {
		t.Errorf("err = %v, want substring 'orphan need row'", err)
	}
}

// TestActorsRepo_LoadAll_OrphanInventory — same shape but on inventory.
func TestActorsRepo_LoadAll_OrphanInventory(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)

	mock.ExpectQuery(`FROM actor\b`).
		WillReturnRows(pgxmock.NewRows(actorParentColumns()))

	mock.ExpectQuery(`FROM actor_need\b`).
		WillReturnRows(emptyNeedRows())

	mock.ExpectQuery(`FROM actor_inventory\b`).
		WillReturnRows(pgxmock.NewRows([]string{"actor_id", "item_kind", "quantity", "uses_left", "worn_minutes_left", "worn_spares", "bought_from", "bought_at"}).
			AddRow(actA, "ale", 3, (*int)(nil), (*int)(nil), []int(nil), (*string)(nil), (*time.Time)(nil)))

	_, err := repo.LoadAll(context.Background())
	if err == nil {
		t.Fatal("LoadAll: want orphan-inventory error, got nil")
	}
	if !strings.Contains(err.Error(), "orphan inventory row") {
		t.Errorf("err = %v, want substring 'orphan inventory row'", err)
	}
}

// TestActorsRepo_LoadAll_ParentQueryError — top-level query error
// surfaces wrapped.
func TestActorsRepo_LoadAll_ParentQueryError(t *testing.T) {
	mock, repo := newMockPoolA(t)
	sentinel := errors.New("connection lost")
	mock.ExpectQuery(`FROM actor\b`).WillReturnError(sentinel)

	_, err := repo.LoadAll(context.Background())
	if !errors.Is(err, sentinel) {
		t.Errorf("err = %v, want wrapping %v", err, sentinel)
	}
}

// --- SaveSnapshot happy path ----------------------------------------------

// TestActorsRepo_SaveSnapshot_FullActor — single fully-populated actor
// with needs + inventory. Asserts the parent UPSERT carries all 20
// positional args correctly, including the nullable conversions
// (*string → SQL NULL when empty, *int → SQL NULL when nil,
// InsideRoomID 0 → SQL NULL).
func TestActorsRepo_SaveSnapshot_FullActor(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 101)

	startMin := 540
	endMin := 1020

	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actA, "Mira", 5, 10,
			"00000000-0000-0000-0000-1111aaaaaaaa",
			"00000000-0000-0000-0000-2222bbbbbbbb",
			int64(42),
			"00000000-0000-0000-0000-3333cccccccc",
			"00000000-0000-0000-0000-4444dddddddd",
			20, "mira-agent", "tavernkeeper", nil,
			int16(540), int16(1020),
			&tsTickedAt, &tsBreak, &tsSleep,
			int64(7), "working",
			"00000000-0000-0000-0000-5555eeeeeeee", "east",
			int64(101),
			nil,
			"", 0, int64(0), // production_item / batch_qty / remaining_seconds — idle sentinel (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,        // livestock_yield — not an animal (LLM-797)
			[]string{}, // wearing — nothing worn (LLM-800)
			&tsSleep,   // closed_until — closed early (LLM-817)
			0, "",      // standing / standing_rank_seen (LLM-892)
			tsSleep, 1200, // lantern_lit_until / lantern_candle_left_seconds (LLM-846)
			3, tsSleep, // farm_tools_worn — 3 shovels worn (LLM-1005)
			38, "Constable Gideon Marsh", tsSleep, // estate_rate_paid (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			2, 5, "", "wipe_bar", "00000000-0000-0000-0000-1111aaaaaaaa", // the keeper at work in the common room of the building they are in (LLM-1250)
			int64(0),       // production_total_seconds — no cycle (LLM-1256)
			nil,            // production_inputs — no cycle (LLM-1538)
			"here", nil, 0, // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))

	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(101)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	mock.ExpectQuery(`SELECT nextval\('actor_need_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(201)))
	mock.ExpectExec(`INSERT INTO actor_need `).
		WithArgs(actA, "hunger", 4, int64(201)).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_need .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(201)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	mock.ExpectQuery(`SELECT nextval\('actor_inventory_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(301)))
	mock.ExpectExec(`INSERT INTO actor_inventory `).
		WithArgs(actA, "ale", 3, nil, nil, []int(nil), int64(301), nil, nil).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_inventory .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(301)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	expectActorContinuityTailsEmpty(mock, 401, 501, 601)
	expectActorSlice3TailsEmpty(mock, 4001, 6001, 7001)

	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID:                 actA,
			DisplayName:        "Mira",
			Pos:                sim.TilePos{X: 5, Y: 10},
			InsideStructureID:  "00000000-0000-0000-0000-1111aaaaaaaa",
			CurrentHuddleID:    "00000000-0000-0000-0000-2222bbbbbbbb",
			InsideRoomID:       42,
			HomeStructureID:    "00000000-0000-0000-0000-3333cccccccc",
			WorkStructureID:    "00000000-0000-0000-0000-4444dddddddd",
			Coins:              20,
			LLMAgent:           "mira-agent",
			Role:               "tavernkeeper",
			LoginUsername:      "",
			ScheduleStartMin:   &startMin,
			ScheduleEndMin:     &endMin,
			LastTickedAt:       &tsTickedAt,
			BreakUntil:         &tsBreak,
			ClosedUntil:        &tsSleep,
			SleepingUntil:      &tsSleep,
			LanternLitUntil:    tsSleep,
			LanternCandleLeft:  20 * time.Minute,
			FarmToolsWorn:      &sim.FarmToolsWorn{Qty: 3, At: tsSleep},
			EstateRatePaid:     &sim.EstateRatePaid{Coins: 38, CollectedBy: "Constable Gideon Marsh", At: tsSleep},
			MoveAttemptCounter: 7,
			State:              "working",
			SpriteID:           "00000000-0000-0000-0000-5555eeeeeeee",
			Facing:             "east",
			Needs:              map[sim.NeedKey]int{"hunger": 4},
			Inventory:          map[sim.ItemKind]int{"ale": 3},
			RoomSquare:         &roomlayout.Square{X: 2, Y: 5},
			RoomChore:          "wipe_bar",
		},
	}

	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_BareActor — empty-string / nil-pointer /
// zero-RoomID fields all round-trip through nil → SQL NULL. Crucial
// for the empty-string ↔ NULL convention this slice establishes.
func TestActorsRepo_SaveSnapshot_BareActor(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 102)

	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actB, "Bare", 0, 0,
			nil, nil, nil, // InsideStructureID, CurrentHuddleID, InsideRoomID
			nil, nil, // Home/Work StructureID
			20, nil, nil, nil, // Coins, LLMAgent, Role, LoginUsername
			nil, nil, // schedule
			(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil), // LastTickedAt, BreakUntil, SleepingUntil
			int64(0), "idle", // counter, state
			nil, "south", // sprite_id (empty→NULL), facing (empty→default 'south')
			int64(102),
			nil,
			"", 0, int64(0), // production_item / batch_qty / remaining_seconds — idle sentinel (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,               // livestock_yield — not an animal (LLM-797)
			[]string{},        // wearing — nothing worn (LLM-800)
			(*time.Time)(nil), // closed_until — not closed early (LLM-817)
			0, "",             // standing / standing_rank_seen (LLM-892)
			nil, 0, // lantern never lit, no stub (LLM-846)
			nil, nil, // farm_tools_worn — no upkeep loss (LLM-1005)
			nil, nil, nil, // estate_rate_paid — none (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
			int64(0),       // production_total_seconds — no cycle (LLM-1256)
			nil,            // production_inputs — no cycle (LLM-1538)
			"here", nil, 0, // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(102)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	expectActorSaveSnapshotChildTails(mock, 202, 302)
	expectActorContinuityTailsEmpty(mock, 402, 502, 602)
	expectActorSlice3TailsEmpty(mock, 4002, 6002, 7002)

	actors := map[sim.ActorID]*sim.Actor{
		actB: {
			ID:          actB,
			DisplayName: "Bare",
			Coins:       20,
			State:       "idle",
			// All other fields are zero values — empty strings, nil pointers,
			// zero RoomID, zero MoveAttemptCounter.
		},
	}

	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_WokenKeeperIsSavedAsleep — LLM-18: a keeper whom a knock has
// out of bed is written down as the sleeper he was.
func TestActorsRepo_SaveSnapshot_WokenKeeperIsSavedAsleep(t *testing.T) {
	mock, repo := newMockPoolA(t)

	until := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	const inn = "00000000-0000-0000-0000-1111aaaaaaaa"

	expectActorSaveSnapshotPrelude(mock, 102)

	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actB, "Bare", 0, 0,
			inn, nil, int64(7), // InsideStructureID, CurrentHuddleID, InsideRoomID: back in the staff room
			nil, nil, // Home/Work StructureID
			20, nil, nil, nil, // Coins, LLMAgent, Role, LoginUsername
			nil, nil, // schedule
			(*time.Time)(nil), (*time.Time)(nil), &until, // LastTickedAt, BreakUntil, SleepingUntil
			int64(0), "sleeping", // counter, state
			nil, "south", // sprite_id (empty→NULL), facing (empty→default 'south')
			int64(102),
			nil,
			"", 0, int64(0), // production_item / batch_qty / remaining_seconds — idle sentinel (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,               // livestock_yield — not an animal (LLM-797)
			[]string{},        // wearing — nothing worn (LLM-800)
			(*time.Time)(nil), // closed_until — not closed early (LLM-817)
			0, "",             // standing / standing_rank_seen (LLM-892)
			nil, 0, // lantern never lit, no stub (LLM-846)
			nil, nil, // farm_tools_worn — no upkeep loss (LLM-1005)
			nil, nil, nil, // estate_rate_paid — none (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
			int64(0),       // production_total_seconds — no cycle (LLM-1256)
			nil,            // production_inputs — no cycle (LLM-1538)
			"here", nil, 0, // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(102)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	expectActorSaveSnapshotChildTails(mock, 202, 302)
	expectActorContinuityTailsEmpty(mock, 402, 502, 602)
	expectActorSlice3TailsEmpty(mock, 4002, 6002, 7002)

	actors := map[sim.ActorID]*sim.Actor{
		actB: {
			ID:          actB,
			DisplayName: "Bare",
			Coins:       20,
			State:       "idle",
			// Up in the common room for a knock (sim.Actor.SavedRest).
			InsideStructureID: inn,
			KnockWake:         &sim.KnockWake{Structure: inn, Room: 7, Until: until},
			BreakUntil:        &until, // a break taken meanwhile does not go with a sleep
		},
	}

	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_VisitorFiltered — actors with non-nil
// VisitorState are filtered out of SaveSnapshot entirely (no UPSERT
// fires for them). Per visitor codebase note "No durable visitor row
// persistence." All three gen-marker tiers still bump + DELETE-stale
// run to prune absent rows.
func TestActorsRepo_SaveSnapshot_VisitorFiltered(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 103)
	// Note: ZERO actor UPSERTs expected — the visitor is filtered,
	// no non-visitor actors in the snapshot.
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(103)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 1"))
	expectActorSaveSnapshotChildTails(mock, 203, 303)
	expectActorContinuityTailsEmpty(mock, 403, 503, 603)
	expectActorSlice3TailsEmpty(mock, 4003, 6003, 7003)

	actors := map[sim.ActorID]*sim.Actor{
		actV: {
			ID:           actV,
			DisplayName:  "Visitor Vince",
			State:        "idle",
			VisitorState: &sim.VisitorState{Archetype: "scholar"},
		},
	}

	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_FamiliarFiltered — a familiar (LLM-800) is
// never stored: it is rebuilt beside its owner after a restart. ZERO actor
// UPSERTs, as for a visitor.
func TestActorsRepo_SaveSnapshot_FamiliarFiltered(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 103)
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(103)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSaveSnapshotChildTails(mock, 203, 303)
	expectActorContinuityTailsEmpty(mock, 403, 503, 603)
	expectActorSlice3TailsEmpty(mock, 4003, 6003, 7003)

	actors := map[sim.ActorID]*sim.Actor{
		"fam-0a1b2c3d": {
			ID:          "fam-0a1b2c3d",
			DisplayName: "Jeff's duck",
			Kind:        sim.KindDecorative,
			State:       "idle",
			FamiliarOf:  actA,
		},
	}

	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_EmptyMap — empty actors map. All three
// gens bump, no UPSERTs run, all three deletes sweep the tables.
func TestActorsRepo_SaveSnapshot_EmptyMap(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 104)
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(104)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSaveSnapshotChildTails(mock, 204, 304)
	expectActorContinuityTailsEmpty(mock, 404, 504, 604)
	expectActorSlice3TailsEmpty(mock, 4004, 6004, 7004)

	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, map[sim.ActorID]*sim.Actor{}); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_ZeroQtyInventoryDropped — inventory
// entries with quantity <= 0 are NOT UPSERTed. The trailing DELETE
// sweep eventually prunes the row from the table; in this test we
// just confirm no INSERT into actor_inventory fires for the zero
// entry.
func TestActorsRepo_SaveSnapshot_ZeroQtyInventoryDropped(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 105)

	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actA, "Mira", 0, 0,
			nil, nil, nil,
			nil, nil,
			20, nil, nil, nil,
			nil, nil,
			(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
			int64(0), "idle",
			nil, "south",
			int64(105),
			nil,
			"", 0, int64(0), // production_item / batch_qty / remaining_seconds — idle sentinel (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,               // livestock_yield — not an animal (LLM-797)
			[]string{},        // wearing — nothing worn (LLM-800)
			(*time.Time)(nil), // closed_until — not closed early (LLM-817)
			0, "",             // standing / standing_rank_seen (LLM-892)
			nil, 0, // lantern never lit, no stub (LLM-846)
			nil, nil, // farm_tools_worn — no upkeep loss (LLM-1005)
			nil, nil, nil, // estate_rate_paid — none (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
			int64(0),       // production_total_seconds — no cycle (LLM-1256)
			nil,            // production_inputs — no cycle (LLM-1538)
			"here", nil, 0, // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(105)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	mock.ExpectQuery(`SELECT nextval\('actor_need_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(205)))
	mock.ExpectExec(`DELETE FROM actor_need .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(205)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	// Inventory tier: ale gets UPSERTed (qty=3), bread is SKIPPED (qty=0).
	mock.ExpectQuery(`SELECT nextval\('actor_inventory_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(305)))
	mock.ExpectExec(`INSERT INTO actor_inventory `).
		WithArgs(actA, "ale", 3, nil, nil, []int(nil), int64(305), nil, nil).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_inventory .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(305)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 1")) // bread row swept

	expectActorContinuityTailsEmpty(mock, 405, 505, 605)
	expectActorSlice3TailsEmpty(mock, 4005, 6005, 7005)

	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID:          actA,
			DisplayName: "Mira",
			Coins:       20,
			State:       "idle",
			Inventory: map[sim.ItemKind]int{
				"ale":   3,
				"bread": 0, // zero qty → skip UPSERT, swept by DELETE
			},
		},
	}
	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_ToolWearUsesLeft — LLM-330: a ToolWear entry
// rides the kind's inventory row as uses_left; a wear entry whose kind has no
// inventory row (the sold-every-unit corner) is dropped, not written.
func TestActorsRepo_SaveSnapshot_ToolWearUsesLeft(t *testing.T) {
	mock, repo := newMockPoolA(t)
	boughtAt := time.Date(2026, 12, 18, 13, 16, 0, 0, time.UTC)

	expectActorSaveSnapshotPrelude(mock, 106)

	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actA, "Mira", 0, 0,
			nil, nil, nil,
			nil, nil,
			20, nil, nil, nil,
			nil, nil,
			(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
			int64(0), "idle",
			nil, "south",
			int64(106),
			nil,
			"", 0, int64(0), // production_item / batch_qty / remaining_seconds — idle sentinel (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,               // livestock_yield — not an animal (LLM-797)
			[]string{},        // wearing — nothing worn (LLM-800)
			(*time.Time)(nil), // closed_until — not closed early (LLM-817)
			0, "",             // standing / standing_rank_seen (LLM-892)
			nil, 0, // lantern never lit, no stub (LLM-846)
			nil, nil, // farm_tools_worn — no upkeep loss (LLM-1005)
			nil, nil, nil, // estate_rate_paid — none (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
			int64(0),       // production_total_seconds — no cycle (LLM-1256)
			nil,            // production_inputs — no cycle (LLM-1538)
			"here", nil, 0, // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(106)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	mock.ExpectQuery(`SELECT nextval\('actor_need_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(206)))
	mock.ExpectExec(`DELETE FROM actor_need .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(206)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	mock.ExpectQuery(`SELECT nextval\('actor_inventory_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(306)))
	mock.ExpectExec(`INSERT INTO actor_inventory `).
		WithArgs(actA, "skillet", 2, 5, nil, []int(nil), int64(306), "Ezekiel Crane", boughtAt).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_inventory .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(306)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	expectActorContinuityTailsEmpty(mock, 406, 506, 606)
	expectActorSlice3TailsEmpty(mock, 4006, 6006, 7006)

	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID:          actA,
			DisplayName: "Mira",
			Coins:       20,
			State:       "idle",
			Inventory:   map[sim.ItemKind]int{"skillet": 2},
			// LLM-1462: who it was bought of rides the same row.
			BoughtFrom: map[sim.ItemKind]sim.Purchase{"skillet": {Seller: "Ezekiel Crane", At: boughtAt}},
			ToolWear: map[sim.ItemKind]int{
				"skillet": 5,
				"mallet":  2, // no mallet inventory row — wear rides nothing, dropped
			},
		},
	}
	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// --- SaveSnapshot validation ----------------------------------------------

// All validation errors abort BEFORE any SQL fires (advisory lock
// included — Slice 1 R1 moved validation in front of the lock). We
// assert that by programming NO expectations on the mock and confirming
// ExpectationsWereMet after the error returns.

func assertValidationOnly(t *testing.T, mock pgxmock.PgxPoolIface, err error, wantSubstr string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), wantSubstr) {
		t.Fatalf("err = %v, want substring %q", err, wantSubstr)
	}
	if exErr := mock.ExpectationsWereMet(); exErr != nil {
		t.Errorf("validation path fired unexpected SQL: %v", exErr)
	}
}

func TestActorsRepo_SaveSnapshot_NilEntry(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{actA: nil}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "nil entry")
}

func TestActorsRepo_SaveSnapshot_EmptyID(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		"   ": {ID: "   ", DisplayName: "X", State: "idle"},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "empty ActorID")
}

func TestActorsRepo_SaveSnapshot_KeyMismatch(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {ID: actB, DisplayName: "X", State: "idle"},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "does not match a.ID")
}

func TestActorsRepo_SaveSnapshot_EmptyDisplayName(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {ID: actA, DisplayName: "  ", State: "idle"},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "empty DisplayName")
}

func TestActorsRepo_SaveSnapshot_EmptyState(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {ID: actA, DisplayName: "X", State: ""},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "empty State")
}

func TestActorsRepo_SaveSnapshot_HalfSetSchedule(t *testing.T) {
	mock, repo := newMockPoolA(t)
	start := 540
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			ScheduleStartMin: &start, // ScheduleEndMin: nil
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "half-set schedule")
}

// TestActorsRepo_SaveSnapshot_ScheduleOutOfRange — guards intPtrToSQL's
// int16 narrowing. A 40000 value would wrap silently if validation
// didn't catch it.
func TestActorsRepo_SaveSnapshot_ScheduleOutOfRange(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*sim.Actor)
		want string
	}{
		{
			name: "start_above",
			mut: func(a *sim.Actor) {
				v := 40000
				e := 100
				a.ScheduleStartMin, a.ScheduleEndMin = &v, &e
			},
			want: "ScheduleStartMin=40000",
		},
		{
			name: "start_below",
			mut: func(a *sim.Actor) {
				v := -1
				e := 100
				a.ScheduleStartMin, a.ScheduleEndMin = &v, &e
			},
			want: "ScheduleStartMin=-1",
		},
		{
			name: "end_above",
			mut: func(a *sim.Actor) {
				s := 100
				v := 1440
				a.ScheduleStartMin, a.ScheduleEndMin = &s, &v
			},
			want: "ScheduleEndMin=1440",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock, repo := newMockPoolA(t)
			a := &sim.Actor{ID: actA, DisplayName: "X", State: "idle"}
			tc.mut(a)
			err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, map[sim.ActorID]*sim.Actor{actA: a})
			assertValidationOnly(t, mock, err, tc.want)
		})
	}
}

func TestActorsRepo_SaveSnapshot_NeedOutOfRange(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Needs: map[sim.NeedKey]int{"hunger": 99}, // > 24
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "out of range")
}

// TestActorsRepo_SaveSnapshot_EmptyNeedKey — guards against whitespace
// or empty need keys (would trip btrim CHECK mid-Tx otherwise).
func TestActorsRepo_SaveSnapshot_EmptyNeedKey(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Needs: map[sim.NeedKey]int{"  ": 4},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "empty need key")
}

// TestActorsRepo_SaveSnapshot_NegativeInventoryQuantity — negative
// quantities are almost certainly command-handler bugs; reject rather
// than silently treat as deletion.
func TestActorsRepo_SaveSnapshot_NegativeInventoryQuantity(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Inventory: map[sim.ItemKind]int{"ale": -1},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "quantity=-1")
}

// TestActorsRepo_SaveSnapshot_NonPositiveToolWear — LLM-330: applyToolWear
// deletes a wear entry at zero, so a non-positive value is a mechanics bug;
// reject rather than persist a broken counter.
func TestActorsRepo_SaveSnapshot_NonPositiveToolWear(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Inventory: map[sim.ItemKind]int{"skillet": 1},
			ToolWear:  map[sim.ItemKind]int{"skillet": 0},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "uses_left=0")
}

// TestActorsRepo_SaveSnapshot_EmptyInventoryKind — guards whitespace /
// empty item_kind keys.
func TestActorsRepo_SaveSnapshot_EmptyInventoryKind(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Inventory: map[sim.ItemKind]int{"   ": 3},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "empty inventory item kind")
}

// TestActorsRepo_SaveSnapshot_NilTx — defensive guard.
func TestActorsRepo_SaveSnapshot_NilTx(t *testing.T) {
	_, repo := newMockPoolA(t)
	err := repo.SaveSnapshot(context.Background(), nil, map[sim.ActorID]*sim.Actor{})
	if err == nil || !strings.Contains(err.Error(), "nil tx") {
		t.Fatalf("err = %v", err)
	}
}

// --- Slice 2: salient-fact JSONB marshal/unmarshal ------------------------

// TestSalientFacts_MarshalRoundTrip pins the lowercase {at, kind, text}
// key shape (matches v1's stored JSONB) and the empty-slice ↔ `[]` ↔ nil
// round-trip.
func TestSalientFacts_MarshalRoundTrip(t *testing.T) {
	facts := []sim.SalientFact{
		{At: time.Date(2026, 5, 19, 14, 30, 0, 0, time.UTC), Kind: "spoke", Text: "Good morrow"},
		{At: time.Date(2026, 5, 19, 15, 0, 0, 0, time.UTC), Kind: "paid", Text: "bought ale"},
	}

	got, err := marshalSalientFacts(facts)
	if err != nil {
		t.Fatalf("marshalSalientFacts: %v", err)
	}
	want := `[{"at":"2026-05-19T14:30:00Z","kind":"spoke","text":"Good morrow"},` +
		`{"at":"2026-05-19T15:00:00Z","kind":"paid","text":"bought ale"}]`
	if got != want {
		t.Errorf("marshal =\n %s\nwant\n %s", got, want)
	}

	back, err := unmarshalSalientFacts([]byte(got))
	if err != nil {
		t.Fatalf("unmarshalSalientFacts: %v", err)
	}
	if len(back) != len(facts) {
		t.Fatalf("round-trip len = %d, want %d", len(back), len(facts))
	}
	for i := range facts {
		if !back[i].At.Equal(facts[i].At) || back[i].Kind != facts[i].Kind || back[i].Text != facts[i].Text {
			t.Errorf("fact[%d] = %+v, want %+v", i, back[i], facts[i])
		}
	}
}

func TestSalientFacts_EmptyAndNil(t *testing.T) {
	got, err := marshalSalientFacts(nil)
	if err != nil {
		t.Fatalf("marshal nil: %v", err)
	}
	if got != "[]" {
		t.Errorf("marshal(nil) = %q, want %q", got, "[]")
	}
	if f, err := unmarshalSalientFacts(nil); err != nil || f != nil {
		t.Errorf("unmarshal(nil) = %v, %v; want nil, nil", f, err)
	}
	if f, err := unmarshalSalientFacts([]byte("[]")); err != nil || f != nil {
		t.Errorf("unmarshal([]) = %v, %v; want nil, nil", f, err)
	}
}

// --- Slice 2: LoadAll continuity tiers ------------------------------------

// TestActorsRepo_LoadAll_Continuity — relationships (multi-fact JSONB +
// nil-time variant + lenient peer-not-in-world), narrative, and
// acquaintance all attach to the owning actor.
func TestActorsRepo_LoadAll_Continuity(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)

	actZ := "00000000-0000-0000-0000-zzzz00000009" // peer NOT loaded as an actor

	// One parent actor.
	mock.ExpectQuery(`FROM actor\b`).
		WillReturnRows(pgxmock.NewRows(actorParentColumns()).
			AddRow(
				actA, "Hannah", 0, 0,
				(*string)(nil), (*string)(nil), (*int64)(nil),
				(*string)(nil), (*string)(nil),
				20, (*string)(nil), (*string)(nil), (*string)(nil),
				(*int16)(nil), (*int16)(nil),
				(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
				(*time.Time)(nil), // estate_rate_assessed_at — never assessed
				int64(0), "idle",
				(*string)(nil), "south",
				false, []byte(nil), "", 0, int64(0), // idle production sentinel (LLM-319)
				"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
				[]byte(nil),       // livestock_yield — not an animal (LLM-797)
				[]string{},        // wearing — nothing worn (LLM-800)
				(*time.Time)(nil), // closed_until — not closed early (LLM-817)
				0, "",             // standing / standing_rank_seen (LLM-892)
				(*time.Time)(nil), 0, // lantern never lit, no stub (LLM-846)
				(*int)(nil), (*time.Time)(nil), // farm_tools_worn — no upkeep loss (LLM-1005)
				(*int)(nil), (*string)(nil), (*time.Time)(nil), // estate_rate_paid — none (LLM-1016)
				"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
				nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
				int64(0),                     // production_total_seconds — no cycle (LLM-1256)
				[]byte(nil),                  // production_inputs — no cycle (LLM-1538)
				"here", (*time.Time)(nil), 0, // presence, away_since, away_coins (LLM-1542)
				(*string)(nil), (*string)(nil), (*string)(nil), (*string)(nil), // guest_* (LLM-1544)
				(*time.Time)(nil), (*time.Time)(nil), (*string)(nil), (*int)(nil), // guest_* of the visit (LLM-1547)
				(*string)(nil), // guest_session (LLM-1552)
			))
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())

	factsJSON := []byte(`[{"at":"2026-05-19T14:30:00Z","kind":"spoke","text":"Good morrow"},` +
		`{"at":"2026-05-19T15:00:00Z","kind":"paid","text":"bought ale"}]`)
	mock.ExpectQuery(`FROM actor_relationship\b`).
		WillReturnRows(pgxmock.NewRows(relationshipColumns()).
			// Full relationship with facts + both timestamps set.
			AddRow(actA, actB, "John runs the tavern", factsJSON, 5, &tsTickedAt, &tsBreak, tsEntered, tsTickedAt, 2).
			// Bare relationship: empty facts, nil timestamps. Peer (actZ)
			// is NOT a loaded actor — must still load (lenient).
			AddRow(actA, actZ, "", []byte("[]"), 0, (*time.Time)(nil), (*time.Time)(nil), tsEntered, tsEntered, 0))

	mock.ExpectQuery(`FROM actor_narrative_state\b`).
		WillReturnRows(pgxmock.NewRows(narrativeColumns()).
			AddRow(actA, "seed frame", "evolving impression", "about frame", &tsBreak, tsEntered, tsTickedAt))

	mock.ExpectQuery(`FROM npc_acquaintance\b`).
		WillReturnRows(pgxmock.NewRows(acquaintanceColumns()).
			AddRow(actA, "Goodwife Smith", tsTickedAt))
	expectLoadAllSlice3Empty(mock)

	got, err := repo.LoadAll(context.Background())
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	a := got[actA]
	if a == nil {
		t.Fatal("actA missing")
	}

	rel := a.Relationships[actB]
	if rel == nil {
		t.Fatal("relationship actA→actB missing")
	}
	if rel.SummaryText != "John runs the tavern" {
		t.Errorf("SummaryText = %q", rel.SummaryText)
	}
	if len(rel.SalientFacts) != 2 {
		t.Fatalf("SalientFacts len = %d, want 2", len(rel.SalientFacts))
	}
	if rel.SalientFacts[0].Kind != "spoke" || rel.SalientFacts[0].Text != "Good morrow" {
		t.Errorf("fact[0] = %+v", rel.SalientFacts[0])
	}
	if rel.SalientFacts[1].Kind != "paid" {
		t.Errorf("fact[1].Kind = %q", rel.SalientFacts[1].Kind)
	}
	if rel.InteractionCount != 5 || rel.DroppedFactCount != 2 {
		t.Errorf("counts = %d/%d", rel.InteractionCount, rel.DroppedFactCount)
	}
	if rel.LastInteractionAt == nil || !rel.LastInteractionAt.Equal(tsTickedAt) {
		t.Errorf("LastInteractionAt = %v", rel.LastInteractionAt)
	}
	if rel.LastConsolidatedAt == nil || !rel.LastConsolidatedAt.Equal(tsBreak) {
		t.Errorf("LastConsolidatedAt = %v", rel.LastConsolidatedAt)
	}

	bare := a.Relationships[sim.ActorID(actZ)]
	if bare == nil {
		t.Fatal("lenient relationship actA→actZ (peer not loaded) should still load")
	}
	if len(bare.SalientFacts) != 0 {
		t.Errorf("bare SalientFacts = %v, want empty", bare.SalientFacts)
	}
	if bare.LastInteractionAt != nil || bare.LastConsolidatedAt != nil {
		t.Errorf("bare timestamps not nil: %v/%v", bare.LastInteractionAt, bare.LastConsolidatedAt)
	}

	if a.Narrative == nil {
		t.Fatal("narrative missing")
	}
	if a.Narrative.SeedText != "seed frame" || a.Narrative.EvolvingSummary != "evolving impression" || a.Narrative.AboutMe != "about frame" {
		t.Errorf("narrative = %+v", a.Narrative)
	}
	if a.Narrative.LastConsolidatedAt == nil || !a.Narrative.LastConsolidatedAt.Equal(tsBreak) {
		t.Errorf("narrative LastConsolidatedAt = %v", a.Narrative.LastConsolidatedAt)
	}

	acq, ok := a.Acquaintances["Goodwife Smith"]
	if !ok {
		t.Fatal("acquaintance 'Goodwife Smith' missing")
	}
	if !acq.FirstInteractedAt.Equal(tsTickedAt) {
		t.Errorf("acquaintance FirstInteractedAt = %v", acq.FirstInteractedAt)
	}
}

func TestActorsRepo_LoadAll_OrphanRelationship(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(pgxmock.NewRows(actorParentColumns()))
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	mock.ExpectQuery(`FROM actor_relationship\b`).
		WillReturnRows(pgxmock.NewRows(relationshipColumns()).
			AddRow(actA, actB, "", []byte("[]"), 0, (*time.Time)(nil), (*time.Time)(nil), tsEntered, tsEntered, 0))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "orphan relationship row") {
		t.Fatalf("err = %v, want 'orphan relationship row'", err)
	}
}

func TestActorsRepo_LoadAll_OrphanNarrative(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(pgxmock.NewRows(actorParentColumns()))
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	mock.ExpectQuery(`FROM actor_relationship\b`).WillReturnRows(emptyRelRows())
	mock.ExpectQuery(`FROM actor_narrative_state\b`).
		WillReturnRows(pgxmock.NewRows(narrativeColumns()).
			AddRow(actA, "seed", "", "", (*time.Time)(nil), tsEntered, tsEntered))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "orphan narrative row") {
		t.Fatalf("err = %v, want 'orphan narrative row'", err)
	}
}

func TestActorsRepo_LoadAll_OrphanAcquaintance(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(pgxmock.NewRows(actorParentColumns()))
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	mock.ExpectQuery(`FROM actor_relationship\b`).WillReturnRows(emptyRelRows())
	mock.ExpectQuery(`FROM actor_narrative_state\b`).WillReturnRows(emptyNarrRows())
	mock.ExpectQuery(`FROM npc_acquaintance\b`).
		WillReturnRows(pgxmock.NewRows(acquaintanceColumns()).
			AddRow(actA, "Goodwife Smith", tsTickedAt))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "orphan acquaintance row") {
		t.Fatalf("err = %v, want 'orphan acquaintance row'", err)
	}
}

// TestActorsRepo_LoadAll_RelationshipSelfRejected — Load enforces the
// same shape invariants as Save (Go owns the invariants; the schema
// deliberately omits some CHECKs). A self-relationship row from
// out-of-band data / legacy state hard-errors at load.
func TestActorsRepo_LoadAll_RelationshipSelfRejected(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(oneBareActorRows())
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	mock.ExpectQuery(`FROM actor_relationship\b`).
		WillReturnRows(pgxmock.NewRows(relationshipColumns()).
			AddRow(actA, actA, "", []byte("[]"), 0, (*time.Time)(nil), (*time.Time)(nil), tsEntered, tsEntered, 0))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "self-relationship") {
		t.Fatalf("err = %v, want 'self-relationship'", err)
	}
}

// TestActorsRepo_LoadAll_RelationshipNegativeCount — negative
// interaction_count (no DB CHECK in v1) hard-errors at load.
func TestActorsRepo_LoadAll_RelationshipNegativeCount(t *testing.T) {
	mock, repo := newMockPoolA(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(oneBareActorRows())
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	mock.ExpectQuery(`FROM actor_relationship\b`).
		WillReturnRows(pgxmock.NewRows(relationshipColumns()).
			AddRow(actA, actB, "", []byte("[]"), -1, (*time.Time)(nil), (*time.Time)(nil), tsEntered, tsEntered, 0))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "interaction_count=-1") {
		t.Fatalf("err = %v, want 'interaction_count=-1'", err)
	}
}

// --- Slice 2: SaveSnapshot continuity tiers -------------------------------

// TestActorsRepo_SaveSnapshot_Continuity — one actor with a relationship
// (incl. salient-fact JSONB), narrative, and acquaintance. Asserts the
// UPSERT args for each new tier, including the marshalled JSON string.
func TestActorsRepo_SaveSnapshot_Continuity(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 701)
	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actA, "Hannah", 0, 0,
			nil, nil, nil,
			nil, nil,
			20, nil, nil, nil,
			nil, nil,
			(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
			int64(0), "idle",
			nil, "south",
			int64(701),
			nil,
			"", 0, int64(0), // production_item / batch_qty / remaining_seconds — idle sentinel (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,               // livestock_yield — not an animal (LLM-797)
			[]string{},        // wearing — nothing worn (LLM-800)
			(*time.Time)(nil), // closed_until — not closed early (LLM-817)
			0, "",             // standing / standing_rank_seen (LLM-892)
			nil, 0, // lantern never lit, no stub (LLM-846)
			nil, nil, // farm_tools_worn — no upkeep loss (LLM-1005)
			nil, nil, nil, // estate_rate_paid — none (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
			int64(0),       // production_total_seconds — no cycle (LLM-1256)
			nil,            // production_inputs — no cycle (LLM-1538)
			"here", nil, 0, // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(701)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSaveSnapshotChildTails(mock, 801, 901)

	// Relationship tier.
	wantFacts := []sim.SalientFact{{At: tsTickedAt, Kind: "spoke", Text: "Good morrow"}}
	wantFactsJSON, err := marshalSalientFacts(wantFacts)
	if err != nil {
		t.Fatalf("marshalSalientFacts: %v", err)
	}
	mock.ExpectQuery(`SELECT nextval\('actor_relationship_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1001)))
	mock.ExpectExec(`INSERT INTO actor_relationship `).
		WithArgs(
			actA, actB, "John runs the tavern", wantFactsJSON,
			5, &tsTickedAt, &tsBreak,
			tsEntered, tsTickedAt, 2, int64(1001),
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_relationship .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1001)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	// Narrative tier.
	mock.ExpectQuery(`SELECT nextval\('actor_narrative_state_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1101)))
	mock.ExpectExec(`INSERT INTO actor_narrative_state `).
		WithArgs(actA, "seed frame", "evolving impression", "about frame", &tsBreak, tsEntered, tsTickedAt, int64(1101)).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_narrative_state .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1101)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	// Acquaintance tier.
	mock.ExpectQuery(`SELECT nextval\('npc_acquaintance_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1201)))
	mock.ExpectExec(`INSERT INTO npc_acquaintance `).
		WithArgs(actA, "Goodwife Smith", tsTickedAt, int64(1201)).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM npc_acquaintance .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1201)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSlice3TailsEmpty(mock, 1301, 1501, 1601)

	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "Hannah", Coins: 20, State: "idle",
			Relationships: map[sim.ActorID]*sim.Relationship{
				actB: {
					SummaryText:        "John runs the tavern",
					SalientFacts:       wantFacts,
					InteractionCount:   5,
					LastInteractionAt:  &tsTickedAt,
					LastConsolidatedAt: &tsBreak,
					CreatedAt:          tsEntered,
					UpdatedAt:          tsTickedAt,
					DroppedFactCount:   2,
				},
			},
			Narrative: &sim.NarrativeState{
				SeedText:           "seed frame",
				EvolvingSummary:    "evolving impression",
				AboutMe:            "about frame",
				LastConsolidatedAt: &tsBreak,
				CreatedAt:          tsEntered,
				UpdatedAt:          tsTickedAt,
			},
			Acquaintances: map[string]sim.Acquaintance{
				"Goodwife Smith": {FirstInteractedAt: tsTickedAt},
			},
		},
	}

	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_EmptySalientFacts — a relationship with no
// facts is persisted with salient_facts = `[]` (not NULL), matching the
// column DEFAULT and v1's stored shape.
func TestActorsRepo_SaveSnapshot_EmptySalientFacts(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 702)
	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actA, "Hannah", 0, 0,
			nil, nil, nil, nil, nil,
			20, nil, nil, nil,
			nil, nil,
			(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
			int64(0), "idle",
			nil, "south",
			int64(702),
			nil,
			"", 0, int64(0), // production_item / batch_qty / remaining_seconds — idle sentinel (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,               // livestock_yield — not an animal (LLM-797)
			[]string{},        // wearing — nothing worn (LLM-800)
			(*time.Time)(nil), // closed_until — not closed early (LLM-817)
			0, "",             // standing / standing_rank_seen (LLM-892)
			nil, 0, // lantern never lit, no stub (LLM-846)
			nil, nil, // farm_tools_worn — no upkeep loss (LLM-1005)
			nil, nil, nil, // estate_rate_paid — none (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
			int64(0),       // production_total_seconds — no cycle (LLM-1256)
			nil,            // production_inputs — no cycle (LLM-1538)
			"here", nil, 0, // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(702)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSaveSnapshotChildTails(mock, 802, 902)

	mock.ExpectQuery(`SELECT nextval\('actor_relationship_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1002)))
	mock.ExpectExec(`INSERT INTO actor_relationship `).
		WithArgs(
			actA, actB, "", "[]",
			0, (*time.Time)(nil), (*time.Time)(nil),
			tsEntered, tsEntered, 0, int64(1002),
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_relationship .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1002)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	// Narrative + acquaintance tiers empty (this actor has neither).
	mock.ExpectQuery(`SELECT nextval\('actor_narrative_state_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1102)))
	mock.ExpectExec(`DELETE FROM actor_narrative_state .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1102)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectQuery(`SELECT nextval\('npc_acquaintance_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1202)))
	mock.ExpectExec(`DELETE FROM npc_acquaintance .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1202)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSlice3TailsEmpty(mock, 1302, 1502, 1602)

	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "Hannah", Coins: 20, State: "idle",
			Relationships: map[sim.ActorID]*sim.Relationship{
				actB: {CreatedAt: tsEntered, UpdatedAt: tsEntered}, // no facts
			},
		},
	}
	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// --- Slice 2: SaveSnapshot continuity validation --------------------------

func TestActorsRepo_SaveSnapshot_SelfRelationship(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Relationships: map[sim.ActorID]*sim.Relationship{actA: {}},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "self-relationship")
}

func TestActorsRepo_SaveSnapshot_EmptyRelationshipPeer(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Relationships: map[sim.ActorID]*sim.Relationship{"  ": {}},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "empty relationship peer key")
}

// LLM-77: a known-place whose kp.Ref disagrees with its map key is malformed —
// the map key is the authoritative place_ref. Rejected before any SQL.
func TestActorsRepo_SaveSnapshot_KnownPlaceRefMismatch(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			KnownPlaces: map[sim.PlaceRef]*sim.KnownPlace{
				objX: {Ref: "a-different-ref", Kind: sim.PlaceKindObject},
			},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "mismatched Ref")
}

// LLM-77: place_kind has no DB CHECK (Go owns the allowlist), so the pre-pass
// rejects an unknown kind before it can wedge the checkpoint Tx.
func TestActorsRepo_SaveSnapshot_KnownPlaceInvalidKind(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			KnownPlaces: map[sim.PlaceRef]*sim.KnownPlace{
				objX: {Ref: objX, Kind: "bogus"},
			},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "unknown place_kind")
}

func TestActorsRepo_SaveSnapshot_NegativeRelationshipCounts(t *testing.T) {
	cases := []struct {
		name string
		rel  *sim.Relationship
		want string
	}{
		{"interaction", &sim.Relationship{InteractionCount: -1}, "InteractionCount=-1"},
		{"dropped", &sim.Relationship{DroppedFactCount: -1}, "DroppedFactCount=-1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock, repo := newMockPoolA(t)
			actors := map[sim.ActorID]*sim.Actor{
				actA: {
					ID: actA, DisplayName: "X", State: "idle",
					Relationships: map[sim.ActorID]*sim.Relationship{actB: tc.rel},
				},
			}
			err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
			assertValidationOnly(t, mock, err, tc.want)
		})
	}
}

func TestActorsRepo_SaveSnapshot_EmptyAcquaintanceName(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Acquaintances: map[string]sim.Acquaintance{"   ": {FirstInteractedAt: tsEntered}},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "empty acquaintance name")
}

func TestActorsRepo_SaveSnapshot_OverLongAcquaintanceName(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Acquaintances: map[string]sim.Acquaintance{strings.Repeat("x", 101): {FirstInteractedAt: tsEntered}},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "exceeds 100 chars")
}

// TestActorsRepo_SaveSnapshot_AcquaintanceMultibyteWithinLimit — a name
// of 100 multibyte runes (200 bytes) is WITHIN VARCHAR(100) and must be
// accepted. Regression for the byte-vs-rune length bug (round 1).
func TestActorsRepo_SaveSnapshot_AcquaintanceMultibyteWithinLimit(t *testing.T) {
	mock, repo := newMockPoolA(t)
	name := strings.Repeat("é", 100) // 100 runes, 200 bytes

	expectActorSaveSnapshotPrelude(mock, 706)
	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actA, "Hannah", 0, 0,
			nil, nil, nil, nil, nil,
			20, nil, nil, nil,
			nil, nil,
			(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
			int64(0), "idle",
			nil, "south",
			int64(706),
			nil,
			"", 0, int64(0), // production_item / batch_qty / remaining_seconds — idle sentinel (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,               // livestock_yield — not an animal (LLM-797)
			[]string{},        // wearing — nothing worn (LLM-800)
			(*time.Time)(nil), // closed_until — not closed early (LLM-817)
			0, "",             // standing / standing_rank_seen (LLM-892)
			nil, 0, // lantern never lit, no stub (LLM-846)
			nil, nil, // farm_tools_worn — no upkeep loss (LLM-1005)
			nil, nil, nil, // estate_rate_paid — none (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
			int64(0),       // production_total_seconds — no cycle (LLM-1256)
			nil,            // production_inputs — no cycle (LLM-1538)
			"here", nil, 0, // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(706)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSaveSnapshotChildTails(mock, 806, 906)

	// Relationship + narrative tiers empty.
	mock.ExpectQuery(`SELECT nextval\('actor_relationship_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1006)))
	mock.ExpectExec(`DELETE FROM actor_relationship .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1006)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectQuery(`SELECT nextval\('actor_narrative_state_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1106)))
	mock.ExpectExec(`DELETE FROM actor_narrative_state .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1106)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	// Acquaintance tier with the multibyte name.
	mock.ExpectQuery(`SELECT nextval\('npc_acquaintance_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1206)))
	mock.ExpectExec(`INSERT INTO npc_acquaintance `).
		WithArgs(actA, name, tsTickedAt, int64(1206)).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM npc_acquaintance .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1206)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSlice3TailsEmpty(mock, 1306, 1506, 1606)

	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "Hannah", Coins: 20, State: "idle",
			Acquaintances: map[string]sim.Acquaintance{name: {FirstInteractedAt: tsTickedAt}},
		},
	}
	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_AcquaintanceOverLongRunes — 101 multibyte
// runes exceeds VARCHAR(100) and is rejected (rune-counted, not byte).
func TestActorsRepo_SaveSnapshot_AcquaintanceOverLongRunes(t *testing.T) {
	mock, repo := newMockPoolA(t)
	name := strings.Repeat("é", 101) // 101 runes
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Acquaintances: map[string]sim.Acquaintance{name: {FirstInteractedAt: tsEntered}},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "exceeds 100 chars")
}

// --- Slice 3 (ZBBS-WORK-245): dwell / room_access / attribute ---
// (The produce-state tier was retired by LLM-319 — the in-flight production
// cycle rides the actor row itself; see the LoadAll happy path + the
// SaveSnapshot production-activity tests.)

// TestActorsRepo_LoadAll_Slice3 — round-trips one of each Slice 3 child
// onto a bare actor: an object-source and an item-source dwell credit
// (covering the remaining_ticks NULL/non-NULL pairing and the food), a ledger room-access grant and a staff one (covering the
// Source derivation from granted_via_ledger_id), and a raw attribute blob.
func TestActorsRepo_LoadAll_Slice3(t *testing.T) {
	mock, repo := newMockPoolA(t)

	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(oneBareActorRows())
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	expectLoadAllContinuityEmpty(mock)

	rem := 3
	mock.ExpectQuery(`FROM actor_dwell_credit\b`).
		WillReturnRows(pgxmock.NewRows(dwellCreditColumns()).
			AddRow(actA, objX, "tiredness", "object", tsTickedAt, (*int)(nil), -2, 10, "").
			AddRow(actA, objX, "hunger", "item", tsBreak, &rem, -1, 5, "stew"))
	mock.ExpectQuery(`FROM room_access\b`).
		WillReturnRows(pgxmock.NewRows(roomAccessColumns()).
			AddRow(actA, int64(42), ptrInt64(77), tsEntered, &tsSleep, true).
			AddRow(actA, int64(7), (*int64)(nil), tsEntered, (*time.Time)(nil), true))
	mock.ExpectQuery(`FROM actor_attribute\b`).
		WillReturnRows(pgxmock.NewRows(attributeColumns()).
			AddRow(actA, "businessowner", []byte(`{"flavor":"flamboyant"}`)))
	mock.ExpectQuery(`FROM actor_known_place\b`).WillReturnRows(emptyKnownPlaceRows())

	mock.ExpectQuery(`FROM actor_away_item\b`).WillReturnRows(emptyAwayItemRows())
	mock.ExpectQuery(`FROM actor_visit\b`).WillReturnRows(pgxmock.NewRows([]string{"actor_id", "trip", "village_id", "village", "began_at", "ended_at", "told", "met", "let_in_at"}))
	mock.ExpectQuery(`FROM actor_journey\b`).WillReturnRows(pgxmock.NewRows([]string{"actor_id", "trip", "village_id", "village", "nights", "carries", "heard_at"}))

	actors, err := repo.LoadAll(context.Background())
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	a := actors[actA]
	if a == nil {
		t.Fatal("actA missing")
	}

	// Dwell credits.
	objKey := sim.DwellCreditKey{ObjectID: objX, Attribute: "tiredness", Source: sim.DwellSourceObject}
	itemKey := sim.DwellCreditKey{ObjectID: objX, Attribute: "hunger", Source: sim.DwellSourceItem}
	if dc := a.DwellCredits[objKey]; dc == nil {
		t.Fatal("object-source dwell credit missing")
	} else if dc.RemainingTicks != nil || dc.DwellDelta != -2 || dc.DwellPeriodMinutes != 10 {
		t.Errorf("object dwell = %+v", dc)
	}
	if dc := a.DwellCredits[itemKey]; dc == nil {
		t.Fatal("item-source dwell credit missing")
	} else {
		if dc.RemainingTicks == nil || *dc.RemainingTicks != 3 {
			t.Errorf("item dwell remaining = %v, want 3", dc.RemainingTicks)
		}
		if dc.Kind != "stew" {
			t.Errorf("item dwell Kind = %q, want stew", dc.Kind)
		}
	}

	// Room access — ledger Source derived from non-NULL ledger id, staff
	// from NULL.
	ledgerKey := sim.RoomAccessKey{RoomID: 42, Source: sim.AccessSourceLedger}
	staffKey := sim.RoomAccessKey{RoomID: 7, Source: sim.AccessSourceStaff}
	if ra := a.RoomAccess[ledgerKey]; ra == nil || ra.LedgerID != 77 || !ra.Active {
		t.Errorf("ledger room access = %+v", ra)
	}
	if ra := a.RoomAccess[staffKey]; ra == nil || ra.LedgerID != 0 {
		t.Errorf("staff room access = %+v", ra)
	}

	// Attribute raw bytes carried verbatim.
	if got := string(a.Attributes["businessowner"]); got != `{"flavor":"flamboyant"}` {
		t.Errorf("attribute params = %q", got)
	}
}

// TestActorsRepo_LoadAll_OrphanDwellCredit — a dwell credit whose actor is
// absent from the parent set is a hard error (schema drift / out-of-band).
func TestActorsRepo_LoadAll_OrphanDwellCredit(t *testing.T) {
	mock, repo := newMockPoolA(t)

	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(pgxmock.NewRows(actorParentColumns()))
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	expectLoadAllContinuityEmpty(mock)
	mock.ExpectQuery(`FROM actor_dwell_credit\b`).
		WillReturnRows(pgxmock.NewRows(dwellCreditColumns()).
			AddRow(actA, objX, "hunger", "object", tsTickedAt, (*int)(nil), -1, 5, ""))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "orphan dwell credit") {
		t.Fatalf("err = %v, want orphan dwell credit", err)
	}
}

// TestActorsRepo_LoadAll_DwellCreditShapeRejected — load enforces the same
// remaining↔source pairing the baseline CHECK does: an object-source row
// with a non-NULL remaining_ticks is rejected.
func TestActorsRepo_LoadAll_DwellCreditShapeRejected(t *testing.T) {
	mock, repo := newMockPoolA(t)

	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(oneBareActorRows())
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	expectLoadAllContinuityEmpty(mock)
	bad := 4
	mock.ExpectQuery(`FROM actor_dwell_credit\b`).
		WillReturnRows(pgxmock.NewRows(dwellCreditColumns()).
			AddRow(actA, objX, "hunger", "object", tsTickedAt, &bad, -1, 5, ""))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "non-nil remaining_ticks") {
		t.Fatalf("err = %v, want non-nil remaining_ticks", err)
	}
}

// TestActorsRepo_LoadAll_RoomAccessNonPositiveLedger — a row with a
// non-NULL but non-positive granted_via_ledger_id derives source=ledger
// yet stores an invalid LedgerID; load rejects it symmetrically with Save
// (R1 finding 1).
func TestActorsRepo_LoadAll_RoomAccessNonPositiveLedger(t *testing.T) {
	mock, repo := newMockPoolA(t)

	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(oneBareActorRows())
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	expectLoadAllContinuityEmpty(mock)
	mock.ExpectQuery(`FROM actor_dwell_credit\b`).WillReturnRows(emptyDwellRows())
	mock.ExpectQuery(`FROM room_access\b`).
		WillReturnRows(pgxmock.NewRows(roomAccessColumns()).
			AddRow(actA, int64(42), ptrInt64(0), tsEntered, (*time.Time)(nil), true))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "non-positive ledger id") {
		t.Fatalf("err = %v, want non-positive ledger id", err)
	}
}

// TestActorsRepo_LoadAll_AttributeInvalidJSON — load enforces JSON validity
// on params symmetrically with Save (R1 finding 2).
func TestActorsRepo_LoadAll_AttributeInvalidJSON(t *testing.T) {
	mock, repo := newMockPoolA(t)

	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(oneBareActorRows())
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	expectLoadAllContinuityEmpty(mock)
	mock.ExpectQuery(`FROM actor_dwell_credit\b`).WillReturnRows(emptyDwellRows())
	mock.ExpectQuery(`FROM room_access\b`).WillReturnRows(emptyRoomAccessRows())
	mock.ExpectQuery(`FROM actor_attribute\b`).
		WillReturnRows(pgxmock.NewRows(attributeColumns()).
			AddRow(actA, "businessowner", []byte("{not json")))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "invalid JSON params") {
		t.Fatalf("err = %v, want invalid JSON params", err)
	}
}

// TestActorsRepo_LoadAll_OrphanAttribute — an attribute row whose actor is
// absent is a hard error. attribute is the last child loader, so all prior
// child queries are programmed empty first.
func TestActorsRepo_LoadAll_OrphanAttribute(t *testing.T) {
	mock, repo := newMockPoolA(t)

	mock.ExpectQuery(`FROM actor\b`).WillReturnRows(pgxmock.NewRows(actorParentColumns()))
	mock.ExpectQuery(`FROM actor_need\b`).WillReturnRows(emptyNeedRows())
	mock.ExpectQuery(`FROM actor_inventory\b`).WillReturnRows(emptyInvRows())
	expectLoadAllContinuityEmpty(mock)
	mock.ExpectQuery(`FROM actor_dwell_credit\b`).WillReturnRows(emptyDwellRows())
	mock.ExpectQuery(`FROM room_access\b`).WillReturnRows(emptyRoomAccessRows())
	mock.ExpectQuery(`FROM actor_attribute\b`).
		WillReturnRows(pgxmock.NewRows(attributeColumns()).
			AddRow(actA, "businessowner", []byte(`{}`)))

	_, err := repo.LoadAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "orphan attribute") {
		t.Fatalf("err = %v, want orphan attribute", err)
	}
}

// TestActorsRepo_SaveSnapshot_Slice3 — full write path for one of each
// Slice 3 child (single-entry maps keep the UPSERT order deterministic
// under pgxmock's ordered matching) plus an in-flight production cycle
// (LLM-319: rides the actor row itself — Item/BatchQty/RemainingSeconds are
// checkpointed, LastProgressAt deliberately is NOT). Asserts SQL shape +
// arg bindings including kind synthesis (ledger→private) and the jsonb
// params cast.
func TestActorsRepo_SaveSnapshot_Slice3(t *testing.T) {
	mock, repo := newMockPoolA(t)

	expectActorSaveSnapshotPrelude(mock, 710)
	mock.ExpectExec(`INSERT INTO actor `).
		WithArgs(
			actA, "Hannah", 0, 0,
			nil, nil, nil,
			nil, nil,
			20, nil, nil, nil,
			nil, nil,
			(*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
			int64(0), "idle",
			nil, "south",
			int64(710),
			nil,
			"stew", 5, int64(1800), // production_item / batch_qty / remaining_seconds — live cycle (LLM-319)
			(*time.Time)(nil),                           // estate_rate_assessed_at — never assessed
			"", 0, (*time.Time)(nil), (*time.Time)(nil), // town_repair_* — idle sentinel (LLM-737)
			nil,               // livestock_yield — not an animal (LLM-797)
			[]string{},        // wearing — nothing worn (LLM-800)
			(*time.Time)(nil), // closed_until — not closed early (LLM-817)
			0, "",             // standing / standing_rank_seen (LLM-892)
			nil, 0, // lantern never lit, no stub (LLM-846)
			nil, nil, // farm_tools_worn — no upkeep loss (LLM-1005)
			nil, nil, nil, // estate_rate_paid — none (LLM-1016)
			"", int64(0), // wright_job_kind / wright_job_order_id — no job (LLM-1092)
			nil, nil, "", "", "", // room_square_x / _y / _room / room_chore / room_square_structure_id — no square (LLM-1250)
			int64(2400),                         // production_total_seconds — the live cycle opened at 2400 s (LLM-1256)
			[]byte(`[{"item":"meat","qty":2}]`), // production_inputs (LLM-1538)
			"here", nil, 0,                      // presence, away_since, away_coins (LLM-1542)
			nil, nil, nil, nil, // guest_* (LLM-1544)
			nil, nil, nil, nil, // guest_* of the visit (LLM-1547)
			nil, // guest_session (LLM-1552)
		).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(710)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	expectActorSaveSnapshotChildTails(mock, 810, 910)
	expectActorContinuityTailsEmpty(mock, 410, 510, 610)

	// Dwell credit tier (one item-source credit).
	rem := 3
	mock.ExpectQuery(`SELECT nextval\('actor_dwell_credit_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1110)))
	mock.ExpectExec(`INSERT INTO actor_dwell_credit `).
		WithArgs(actA, objX, "hunger", "item", tsTickedAt, &rem, -1, 5, int64(1110), "stew").
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_dwell_credit .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1110)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	// Room access tier (ledger grant → kind synthesized as private).
	mock.ExpectQuery(`SELECT nextval\('room_access_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1310)))
	mock.ExpectExec(`INSERT INTO room_access `).
		WithArgs(int64(42), actA, int64(77), tsEntered, &tsSleep, "private", true, int64(1310)).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM room_access .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1310)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	// Attribute tier (raw params written verbatim with the ::jsonb cast).
	mock.ExpectQuery(`SELECT nextval\('actor_attribute_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1410)))
	mock.ExpectExec(`INSERT INTO actor_attribute `).
		WithArgs(actA, "businessowner", `{"flavor":"flamboyant"}`, int64(1410)).
		WillReturnResult(pgconn.NewCommandTag("INSERT 0 1"))
	mock.ExpectExec(`DELETE FROM actor_attribute .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1410)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	// Known-place tier (LLM-77) — this actor has no known places, nextval + delete only.
	mock.ExpectQuery(`SELECT nextval\('actor_known_place_snapshot_gen_seq`).
		WillReturnRows(pgxmock.NewRows([]string{"nextval"}).AddRow(int64(1510)))
	mock.ExpectExec(`DELETE FROM actor_known_place .*WHERE snapshot_gen < \$1`).
		WithArgs(int64(1510)).
		WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "Hannah", Coins: 20, State: "idle",
			DwellCredits: map[sim.DwellCreditKey]*sim.DwellCredit{
				{ObjectID: objX, Attribute: "hunger", Source: sim.DwellSourceItem}: {
					ObjectID: objX, Attribute: "hunger", Source: sim.DwellSourceItem,
					LastCreditedAt: tsTickedAt, RemainingTicks: &rem, DwellDelta: -1, DwellPeriodMinutes: 5, Kind: "stew",
				},
			},
			// LastProgressAt rides along in memory but has no column — the load
			// side re-anchors from zero so downtime never counts as work.
			ProductionActivity: &sim.ProductionActivity{
				Item: "stew", BatchQty: 5, RemainingSeconds: 1800, TotalSeconds: 2400, LastProgressAt: tsTickedAt,
				Inputs: []sim.ItemKindQty{{Kind: "meat", Qty: 2}},
			},
			RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
				{RoomID: 42, Source: sim.AccessSourceLedger}: {
					RoomID: 42, Source: sim.AccessSourceLedger, LedgerID: 77,
					ExpiresAt: &tsSleep, Active: true, CreatedAt: tsEntered,
				},
			},
			Attributes: map[string][]byte{
				"businessowner": []byte(`{"flavor":"flamboyant"}`),
			},
		},
	}

	mock.ExpectExec(`DELETE FROM actor_away_item`).WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectExec(`DELETE FROM actor_journey`).WillReturnResult(pgconn.NewCommandTag("DELETE 0"))
	mock.ExpectExec(`DELETE FROM actor_visit`).WillReturnResult(pgconn.NewCommandTag("DELETE 0"))

	if err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// TestActorsRepo_SaveSnapshot_DwellCreditItemNilRemaining — an item-source
// credit must carry a remaining_ticks countdown (pre-pass rejection,
// mirrors the baseline pairing CHECK).
func TestActorsRepo_SaveSnapshot_DwellCreditItemNilRemaining(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			DwellCredits: map[sim.DwellCreditKey]*sim.DwellCredit{
				{ObjectID: objX, Attribute: "hunger", Source: sim.DwellSourceItem}: {
					ObjectID: objX, Attribute: "hunger", Source: sim.DwellSourceItem,
					LastCreditedAt: tsTickedAt, RemainingTicks: nil, DwellDelta: -1, DwellPeriodMinutes: 5,
				},
			},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "nil remaining_ticks")
}

// TestActorsRepo_SaveSnapshot_ProductionActivityEmptyItem — LLM-319 pre-pass:
// a non-nil production activity must carry a non-empty item. An empty item
// would collide with the idle sentinel (” / 0 / 0) and read back as "no
// cycle" while the consumed inputs stay spent — clean substrate rejection
// before any SQL fires.
func TestActorsRepo_SaveSnapshot_ProductionActivityEmptyItem(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			ProductionActivity: &sim.ProductionActivity{Item: "", BatchQty: 5, RemainingSeconds: 1800},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "production activity with empty item")
}

// TestActorsRepo_SaveSnapshot_ProductionActivityNonPositive — LLM-319
// pre-pass: a live cycle must carry a positive batch_qty AND positive
// remaining_seconds (a landed cycle clears the whole window to nil, never to
// zeros; zeros here are corruption).
func TestActorsRepo_SaveSnapshot_ProductionActivityNonPositive(t *testing.T) {
	cases := []struct {
		name string
		pa   *sim.ProductionActivity
	}{
		{"zero batch_qty", &sim.ProductionActivity{Item: "stew", BatchQty: 0, RemainingSeconds: 1800}},
		{"zero remaining_seconds", &sim.ProductionActivity{Item: "stew", BatchQty: 5, RemainingSeconds: 0}},
		{"negative remaining_seconds", &sim.ProductionActivity{Item: "stew", BatchQty: 5, RemainingSeconds: -1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock, repo := newMockPoolA(t)
			actors := map[sim.ActorID]*sim.Actor{
				actA: {ID: actA, DisplayName: "X", State: "idle", ProductionActivity: tc.pa},
			}
			err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
			assertValidationOnly(t, mock, err, "non-positive batch_qty")
		})
	}
}

// TestActorsRepo_SaveSnapshot_RoomAccessNonPositiveRoom — a room-access
// key with room_id <= 0 is rejected (RoomID 0 is the "not in a room"
// sentinel; a grant for it is corruption).
func TestActorsRepo_SaveSnapshot_RoomAccessNonPositiveRoom(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
				{RoomID: 0, Source: sim.AccessSourceLedger}: {
					RoomID: 0, Source: sim.AccessSourceLedger, LedgerID: 1, CreatedAt: tsEntered,
				},
			},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "non-positive room_id")
}

// TestActorsRepo_SaveSnapshot_RoomAccessLedgerMissingLedgerID — a ledger
// grant must carry a positive LedgerID so the load-side Source derivation
// (non-NULL ledger id ⇒ ledger) round-trips.
func TestActorsRepo_SaveSnapshot_RoomAccessLedgerMissingLedgerID(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
				{RoomID: 42, Source: sim.AccessSourceLedger}: {
					RoomID: 42, Source: sim.AccessSourceLedger, LedgerID: 0, CreatedAt: tsEntered,
				},
			},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "non-positive ledger id")
}

// TestActorsRepo_SaveSnapshot_RoomAccessDuplicateActivePrivate — two actors
// each holding an active ledger (private) grant for the same room violates
// ux_room_access_one_private_active; the cross-actor pre-pass guard rejects
// it before any UPSERT (R1 finding 5).
func TestActorsRepo_SaveSnapshot_RoomAccessDuplicateActivePrivate(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "A", State: "idle",
			RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
				{RoomID: 42, Source: sim.AccessSourceLedger}: {
					RoomID: 42, Source: sim.AccessSourceLedger, LedgerID: 77, Active: true, CreatedAt: tsEntered,
				},
			},
		},
		actB: {
			ID: actB, DisplayName: "B", State: "idle",
			RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
				{RoomID: 42, Source: sim.AccessSourceLedger}: {
					RoomID: 42, Source: sim.AccessSourceLedger, LedgerID: 88, Active: true, CreatedAt: tsEntered,
				},
			},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "active ledger (private) grant for room")
}

// TestActorsRepo_SaveSnapshot_RoomAccessDuplicateRoom — two in-memory
// grants for the same room under different sources would collide on the
// (room_id, actor_id) PK; the pre-pass rejects it.
func TestActorsRepo_SaveSnapshot_RoomAccessDuplicateRoom(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			RoomAccess: map[sim.RoomAccessKey]*sim.RoomAccess{
				{RoomID: 42, Source: sim.AccessSourceLedger}: {
					RoomID: 42, Source: sim.AccessSourceLedger, LedgerID: 77, CreatedAt: tsEntered,
				},
				{RoomID: 42, Source: sim.AccessSourceStaff}: {
					RoomID: 42, Source: sim.AccessSourceStaff, LedgerID: 0, CreatedAt: tsEntered,
				},
			},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "two room-access entries for room")
}

// TestActorsRepo_SaveSnapshot_AttributeInvalidJSON — a params blob that
// isn't valid JSON would trip the ::jsonb cast mid-Tx; reject in the
// pre-pass for a clean error.
func TestActorsRepo_SaveSnapshot_AttributeInvalidJSON(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Attributes: map[string][]byte{"businessowner": []byte("{not json")},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "invalid JSON params")
}

// TestActorsRepo_SaveSnapshot_AttributeOverLongSlug — slug exceeds
// VARCHAR(64).
func TestActorsRepo_SaveSnapshot_AttributeOverLongSlug(t *testing.T) {
	mock, repo := newMockPoolA(t)
	actors := map[sim.ActorID]*sim.Actor{
		actA: {
			ID: actA, DisplayName: "X", State: "idle",
			Attributes: map[string][]byte{strings.Repeat("a", 65): []byte(`{}`)},
		},
	}
	err := repo.SaveSnapshot(context.Background(), fakeTx{mock: mock}, actors)
	assertValidationOnly(t, mock, err, "exceeds 64 chars")
}

// --- helpers --------------------------------------------------------------

// ptrStr returns &s as *string for AddRow nullable-column fixtures.
func ptrStr(s string) *string { return &s }

// ptrInt64 returns &v as *int64 for AddRow nullable-column fixtures.
func ptrInt64(v int64) *int64 { return &v }

// TestMoveDestinationCodec round-trips every MoveDestination kind through
// the actor.move_destination jsonb codec (ZBBS-HOME-449), plus the
// nil/garbage edges: a non-moving actor encodes to SQL NULL, a NULL blob
// decodes to no destination, and malformed/incomplete blobs error rather
// than producing a half-built destination.
func TestMoveDestinationCodec(t *testing.T) {
	if got := encodeMoveDestination(nil); got != nil {
		t.Errorf("encode(nil intent) = %v, want nil (SQL NULL)", got)
	}
	if dest, err := decodeMoveDestination(nil); err != nil || dest != nil {
		t.Errorf("decode(NULL) = %+v, %v; want nil, nil", dest, err)
	}

	for _, want := range []sim.MoveDestination{
		sim.NewStructureEnterDestination("struct-1"),
		sim.NewStructureVisitDestination("struct-2"),
		sim.NewObjectVisitDestination("obj-1"),
		sim.NewPositionDestination(sim.Position{X: -13, Y: 9}),
	} {
		blob := encodeMoveDestination(&sim.MoveIntent{Destination: want})
		raw, ok := blob.([]byte)
		if !ok {
			t.Fatalf("kind %s: encode returned %T, want []byte", want.Kind, blob)
		}
		got, err := decodeMoveDestination(raw)
		if err != nil {
			t.Fatalf("kind %s: decode: %v", want.Kind, err)
		}
		if got.Kind != want.Kind || got.Knock != want.Knock {
			t.Errorf("kind %s: round-trip = %+v", want.Kind, got)
		}
		switch {
		case want.StructureID != nil && (got.StructureID == nil || *got.StructureID != *want.StructureID):
			t.Errorf("kind %s: StructureID = %v", want.Kind, got.StructureID)
		case want.ObjectID != nil && (got.ObjectID == nil || *got.ObjectID != *want.ObjectID):
			t.Errorf("kind %s: ObjectID = %v", want.Kind, got.ObjectID)
		case want.Position != nil && (got.Position == nil || *got.Position != *want.Position):
			t.Errorf("kind %s: Position = %v", want.Kind, got.Position)
		}
	}

	// Knock survives the trip (it rides a structure_visit).
	knock := sim.NewStructureVisitDestination("shop")
	knock.Knock = true
	blob := encodeMoveDestination(&sim.MoveIntent{Destination: knock}).([]byte)
	if got, err := decodeMoveDestination(blob); err != nil || !got.Knock {
		t.Errorf("knock round-trip = %+v, %v; want Knock=true", got, err)
	}

	for name, bad := range map[string][]byte{
		"garbage":            []byte(`{not json`),
		"unknown kind":       []byte(`{"kind":"warp"}`),
		"enter no structure": []byte(`{"kind":"structure_enter"}`),
		"object no id":       []byte(`{"kind":"object_visit"}`),
		"position no coords": []byte(`{"kind":"position","x":3}`),
	} {
		if dest, err := decodeMoveDestination(bad); err == nil {
			t.Errorf("%s: decode = %+v, want error", name, dest)
		}
	}
}

// TestSalientFacts_PlaceAndAudienceRoundTrip — what a returner heard a player say keeps
// its place and audience across a save and a load (LLM-1518).
func TestSalientFacts_PlaceAndAudienceRoundTrip(t *testing.T) {
	want := sim.SalientFact{
		At: time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC), Kind: sim.InteractionHeard, Text: "stew",
		Place: "Tavern", Audience: "to John Ellis",
	}
	raw, err := marshalSalientFacts([]sim.SalientFact{want})
	if err != nil {
		t.Fatalf("marshalSalientFacts: %v", err)
	}
	got, err := unmarshalSalientFacts([]byte(raw))
	if err != nil {
		t.Fatalf("unmarshalSalientFacts: %v", err)
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
}
