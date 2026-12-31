package pg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// infrastructure/delete-player.sql deletes a player, and the privacy policy promises that it does
// (LLM-1036). The test puts him everywhere first. A new column that can hold a person has to be
// planted here, and TestDeletePlayer_Integration says which one is missing.

const (
	goneID    = "11111111-aaaa-4bbb-8ccc-222222222222"
	goneLogin = "zebulon-login"
	goneName  = "Zebulon Testwick"
)

func deletePlayerSQL(t *testing.T, login string) string {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir, "..", "infrastructure", "delete-player.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "'"+string(sim.TentAssetID)+"'") {
		t.Error("the script has another tent than sim.TentAssetID")
	}
	return strings.ReplaceAll(string(text), ":'login'", "'"+login+"'")
}

// whereIs lists the columns that have a text in them, as table.column.
func whereIs(t *testing.T, f *integrationFixture, text string) []string {
	t.Helper()
	rows, err := f.Pool.Query(t.Context(), `SELECT k.table_name, k.column_name FROM information_schema.columns k
		JOIN information_schema.tables b USING (table_schema, table_name)
		WHERE k.table_schema = 'public' AND b.table_type = 'BASE TABLE' ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	var parts, found []string
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, fmt.Sprintf(`SELECT '%s.%s' WHERE EXISTS (SELECT FROM public.%q WHERE position($1 IN %q::text) > 0)`, table, column, table, column))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for part := range slices.Chunk(parts, 100) {
		rows, err := f.Pool.Query(t.Context(), strings.Join(part, " UNION ALL "), text)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var place string
			if err := rows.Scan(&place); err != nil {
				t.Fatal(err)
			}
			found = append(found, place)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	return found
}

// plantPlayer puts him into the starter village, and into every table that can have a person.
func plantPlayer(t *testing.T, f *integrationFixture) (villager string) {
	t.Helper()
	if err := f.Pool.QueryRow(t.Context(), `SELECT id::text FROM actor WHERE llm_memory_agent IS NOT NULL AND login_username IS NULL ORDER BY id LIMIT 1`).Scan(&villager); err != nil {
		t.Fatal(err)
	}
	fill := strings.NewReplacer("{him}", goneID, "{npc}", villager, "{login}", goneLogin, "{name}", goneName, "{tent}", string(sim.TentAssetID))
	for _, sql := range []string{
		`INSERT INTO actor (id, display_name, current_x, current_y, login_username, admin) VALUES ('{him}', '{name}', 10, 8, '{login}', true)`,
		`INSERT INTO actor_attribute (actor_id, slug) SELECT '{him}', slug FROM attribute_definition LIMIT 1`,
		`INSERT INTO actor_contact (actor_id, peer_id, contact_at) VALUES ('{him}', '{npc}', ARRAY[now()]), ('{npc}', '{him}', ARRAY[now()])`,
		`INSERT INTO actor_interaction_cooldown (speaker_id, listener_id, trigger, last_fired_at) VALUES ('{him}', '{npc}', 'x', now()), ('{npc}', '{him}', 'x', now())`,
		`INSERT INTO thing (id, actor_id, kind, qty) SELECT 900001, '{him}', name, 1 FROM item_kind LIMIT 1`,
		`INSERT INTO actor_journey (actor_id) VALUES ('{him}')`,
		`INSERT INTO actor_narrative_state (actor_id, seed_text) VALUES ('{him}', 'x')`,
		`INSERT INTO actor_narrative_state (actor_id, seed_text, evolving_summary) VALUES ('{npc}', 'x', 'I like {name}.') ON CONFLICT (actor_id) DO UPDATE SET evolving_summary = EXCLUDED.evolving_summary`,
		`INSERT INTO actor_need (actor_id, key, value) VALUES ('{him}', 'hunger', 1)`,
		`INSERT INTO actor_relationship (actor_id, other_actor_id, summary_text) VALUES ('{him}', '{npc}', 'x'), ('{npc}', '{him}', '{name} is kind.')`,
		`INSERT INTO actor_sighting (actor_id, seen_id, seen_at) VALUES ('{him}', '{npc}', now()), ('{npc}', '{him}', now())`,
		`INSERT INTO actor_visit (actor_id, trip, village_id, village, began_at, met) VALUES ('{npc}', gen_random_uuid(), gen_random_uuid(), 'Lynn', now(), ARRAY['{him}', '{npc}']::uuid[]), ('{him}', gen_random_uuid(), gen_random_uuid(), 'Lynn', now(), '{}')`,
		`INSERT INTO agent_action_log (actor_id, source, action_type, payload, result, speaker_name) VALUES
			('{him}', 'player', 'speak', '{"text":"my secret"}', 'ok', '{name}'),
			('{npc}', 'agent', 'speak', '{"text":"Good day, {name}.","to":"{him}"}', 'ok', 'A villager')`,
		`INSERT INTO attention_seen (actor_id, kind, item, seen_at) VALUES ('{him}', 'x', 'x', now())`,
		`INSERT INTO change_notice (position, actor_id, kind, occurred_at, asleep, data) VALUES (9001, '{him}', 'x', now(), false, '{}'), (9002, '{npc}', 'x', now(), false, '{"who":"{him}"}')`,
		`INSERT INTO client_event (at, username, actor_id, kind) VALUES (now(), '{login}', '{him}', 'slow'), (now(), '{login}', NULL, 'slow')`,
		`INSERT INTO court_case (id, filed_at, filed_by_actor_id, filed_by_name, parties, complaint, status) VALUES
			('case-0000000a', now(), '{npc}', 'A villager', '[{"id":"{him}","name":"{name}"}]', 'He owes me.', 'pending')`,
		`INSERT INTO court_case (id, filed_at, filed_by_actor_id, filed_by_name, parties, complaint, status, result, ruled_at, found_for_actor_id, payer_actor_id, payee_actor_id) VALUES
			('case-0000000b', now(), '{him}', '{name}', '[]', 'x', 'ruled', 'no_case', now(), '{him}', '{him}', '{him}'),
			('case-0000000c', now(), '{npc}', 'A villager', '[]', 'Another matter.', 'ruled', 'no_case', now(), NULL, NULL, NULL)`,
		`INSERT INTO court_visibility_request (case_id, want, asked_at) VALUES ('case-0000000a', 'x', now())`,
		`INSERT INTO door_note (id, structure_id, recipient_actor_id, author_actor_id, author_name, body, left_at) SELECT 'note-0000000a', id, '{npc}', '{him}', '{name}', 'x', now() FROM structure LIMIT 1`,
		`INSERT INTO door_note (id, structure_id, recipient_actor_id, author_actor_id, author_name, body, left_at) SELECT 'note-0000000b', id, '{him}', '{npc}', 'A villager', 'x', now() FROM structure LIMIT 1`,
		`INSERT INTO npc_acquaintance (actor_id, other_name) VALUES ('{npc}', '{name}'), ('{him}', 'A villager')`,
		`INSERT INTO pc_story_mission (actor_id, mission_id, offered_at, snapshot_gen) SELECT '{him}', id, now(), 1 FROM story_mission LIMIT 1`,
		`INSERT INTO player_letter (actor_id, id, position, kind, title, body, sent_at) VALUES ('{him}', 'l1', 1, 'x', 'x', 'Dear {name}', now())`,
		`INSERT INTO village_object (id, asset_id, x, y, owner_actor_id, placed_by) VALUES ('33333333-aaaa-4bbb-8ccc-222222222222', '{tent}', 320, 320, '{him}', '{login}')`,
		`UPDATE village_object SET placed_by = '{login}', owner_actor_id = '{him}', owner = '{login}' WHERE id = (SELECT id FROM village_object WHERE id::text NOT IN (SELECT id FROM structure) AND owner_actor_id IS NULL AND id <> '33333333-aaaa-4bbb-8ccc-222222222222' ORDER BY id LIMIT 1)`,
		`UPDATE village_terrain SET updated_by = '{login}'`,
		`UPDATE actor SET estate_rate_paid_by = '{him}' WHERE id = '{npc}'`,
		`INSERT INTO village_terrain_growth (grown_by, corner_x, corner_y, width, height, data) VALUES ('{login}', 0, 0, 1, 1, '\x00')`,
		`INSERT INTO kept_good (actor_id, on_journey, n, good) VALUES ('{him}', false, 0, '{}')`,
		`INSERT INTO actor_seen_ground (actor_id, corner_x, corner_y, width, height, seen) VALUES ('{him}', 0, 0, 1, 1, '\x01')`,
		`INSERT INTO thing (id, actor_id, kind, qty, place) SELECT 900002, '{him}', name, 1, 'journey' FROM item_kind LIMIT 1`,
		`INSERT INTO actor_dwell_credit (actor_id, object_id, attribute, source, last_credited_at, dwell_delta, dwell_period_minutes) SELECT '{him}', id, (SELECT name FROM refresh_attribute LIMIT 1), 'object', now(), -1, 10 FROM village_object LIMIT 1`,
		`INSERT INTO actor_known_place (actor_id, place_ref, place_kind) SELECT '{him}', id::uuid, 'structure' FROM structure LIMIT 1`,
		`INSERT INTO room_access (room_id, actor_id, kind) SELECT id, '{him}', kind FROM structure_room LIMIT 1`,
		`INSERT INTO scene_huddle (id) VALUES ('hud-' || repeat('a', 32))`,
		`INSERT INTO huddle_member (huddle_id, actor_id) VALUES ('hud-' || repeat('a', 32), '{him}')`,
		`INSERT INTO scene_quote (huddle_id, from_actor_id, item_kind, unit_price) SELECT 'hud-' || repeat('a', 32), '{him}', name, 1 FROM item_kind LIMIT 1`,
		`INSERT INTO labor_contract (labor_id, worker_id, employer_id, state, reward, duration_min, created_at) VALUES (9001, '{him}', '{npc}', 'completed', 1, 10, now()), (9002, '{npc}', '{him}', 'completed', 1, 10, now())`,
		`INSERT INTO wage_debt (labor_id, employer_id, worker_id, coins, since) VALUES (9001, '{him}', '{npc}', 1, now()), (9002, '{npc}', '{him}', 1, now())`,
		`INSERT INTO recurring_visitor (id, name, archetype, origin, disposition, first_seen_at, last_seen_at) VALUES ('rvis-0000000a', 'A peddler', 'peddler', 'Boston', 'calm', now(), now())`,
		`INSERT INTO recurring_visitor_acquaintance (recurring_visitor_id, pc_actor_id, pc_display_name, first_met_at, last_met_at) VALUES ('rvis-0000000a', '{him}', '{name}', now(), now())`,
		// He buys, he sells, he only eats, and one trade that is not his.
		`INSERT INTO pay_ledger (id, buyer_id, seller_id, consumer_actor_ids, offered_amount, state, resolved_at, ready_by, fulfillment_status) VALUES
			(9001, '{him}', '{npc}', '{}', 1, 'accepted', now(), now(), 'delivered'), (9002, '{npc}', '{him}', '{}', 1, 'accepted', now(), now(), 'delivered'),
			(9003, '{npc}', '{npc}', ARRAY['{him}'], 1, 'accepted', now(), now(), 'delivered'), (9004, '{npc}', '{npc}', '{}', 1, 'accepted', now(), now(), 'delivered')`,
		`UPDATE actor SET wright_job_kind = 'x', wright_job_order_id = 9001 WHERE id = '{npc}'`,
	} {
		if _, err := f.Pool.Exec(t.Context(), fill.Replace(sql)); err != nil {
			t.Errorf("%v\n%s", err, fill.Replace(sql))
		}
	}
	return villager
}

// canHoldAPerson are the names of columns that have somebody's id or login.
var canHoldAPerson = regexp.MustCompile(`(^|_)(actor_ids?|by|peer_id|seen_id|met|worker_id|employer_id|buyer_id|seller_id|listener_id|speaker_id|username)$`)

// noPlayer has other things in it: a village, a model, a day, a stranger whom the engine made.
var noPlayer = []string{"item_kind.told_by", "narration_pool_expansion.generated_by", "pay_ledger.ready_by", "visitor.actor_id"}

func TestDeletePlayer_Integration(t *testing.T) {
	f := newInstall(t)
	villager := plantPlayer(t, f)
	if t.Failed() {
		t.FailNow()
	}
	planted := append(whereIs(t, f, goneID), whereIs(t, f, goneLogin)...)
	rows, err := f.Pool.Query(t.Context(), `SELECT table_name || '.' || column_name, column_name FROM information_schema.columns WHERE table_schema = 'public' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var place, column string
		if err := rows.Scan(&place, &column); err != nil {
			t.Fatal(err)
		}
		if canHoldAPerson.MatchString(column) && !slices.Contains(noPlayer, place) && !slices.Contains(planted, place) {
			t.Errorf("nobody has put him into %s", place)
		}
	}

	if _, err := f.Pool.Exec(t.Context(), deletePlayerSQL(t, goneLogin)); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{goneID, goneLogin, "my secret"} {
		if left := whereIs(t, f, text); len(left) != 0 {
			t.Errorf("%q is still in %v", text, left)
		}
	}
	// What a villager has said and thinks stays, as the policy says.
	if left := strings.Join(whereIs(t, f, goneName), " "); left != "actor_narrative_state.evolving_summary agent_action_log.payload" {
		t.Errorf("his character's name is in %s", left)
	}
	for what, sql := range map[string]string{
		"the villager is there":    `SELECT EXISTS (SELECT FROM actor WHERE id = '` + villager + `')`,
		"another court case":       `SELECT EXISTS (SELECT FROM court_case WHERE id = 'case-0000000c')`,
		"whom he met on his visit": `SELECT met = ARRAY['` + villager + `']::uuid[] FROM actor_visit`,
		"a trade of others":        `SELECT array_agg(id) = ARRAY[9004]::bigint[] FROM pay_ledger WHERE id > 9000`,
		"the wright has no job":    `SELECT coalesce(wright_job_order_id, 0) = 0 FROM actor WHERE id = '` + villager + `'`,
		"the tent is gone":         `SELECT NOT EXISTS (SELECT FROM village_object WHERE asset_id = '` + string(sim.TentAssetID) + `')`,
	} {
		var ok bool
		if err := f.Pool.QueryRow(t.Context(), sql).Scan(&ok); err != nil || !ok {
			t.Errorf("%s: %v, %v", what, ok, err)
		}
	}
	if _, err := LoadWorld(context.Background(), NewRepository(f.Pool), true); err != nil {
		t.Errorf("the village does not start: %v", err)
	}
}

// All or nothing: it refuses, and then he is as he was.
func TestDeletePlayerRefuses_Integration(t *testing.T) {
	f := newInstall(t)
	plantPlayer(t, f)
	before := len(whereIs(t, f, goneID))
	for _, tc := range []struct{ setup, login, want string }{
		{``, "nobody", "No player logs in"},
		{`UPDATE actor SET presence = 'away', away_since = now() WHERE id = '` + goneID + `'`, goneLogin, "on a journey"},
		{`UPDATE actor SET presence = 'here', away_since = NULL WHERE id = '` + goneID + `'; CREATE TABLE a_new_one (somebody text); INSERT INTO a_new_one VALUES ('` + goneID + `')`, goneLogin, "He is still in a_new_one.somebody"},
	} {
		if tc.setup != "" {
			if _, err := f.Pool.Exec(t.Context(), tc.setup); err != nil {
				t.Fatal(err)
			}
		}
		conn, err := f.Pool.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		_, err = conn.Exec(t.Context(), deletePlayerSQL(t, tc.login))
		_, _ = conn.Exec(t.Context(), "ROLLBACK")
		conn.Release()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v, want %q", err, tc.want)
		}
	}
	if after := len(whereIs(t, f, goneID)); after != before+1 { // and the new table
		t.Errorf("he was in %d places, and is in %d now", before, after)
	}
}
