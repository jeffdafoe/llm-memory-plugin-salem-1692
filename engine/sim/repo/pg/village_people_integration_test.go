package pg

import (
	"bytes"
	"errors"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagepeople"
)

func drawPeople(t *testing.T, seed uint64) *villagepeople.Village {
	t.Helper()
	v, err := villagepeople.Draw(seed)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func queryStrings(t *testing.T, f *integrationFixture, sql string, args ...any) []string {
	t.Helper()
	rows, err := f.Pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// everythingBut is one number for all that MoveIn must not change: who has which
// trade, home, hours, coins and stock, and every building's place and tags.
func everythingBut(t *testing.T, f *integrationFixture) string {
	t.Helper()
	return strings.Join(queryStrings(t, f, `
SELECT md5(string_agg((to_jsonb(a) - 'display_name' - 'sprite_id' - 'llm_memory_agent')::text, ';' ORDER BY a.id)) FROM actor a
UNION ALL SELECT md5(string_agg(to_jsonb(x)::text, ';' ORDER BY x.actor_id, x.slug)) FROM actor_attribute x
UNION ALL SELECT md5(string_agg(to_jsonb(x)::text, ';' ORDER BY x.actor_id, x.item_kind)) FROM actor_inventory x
UNION ALL SELECT md5(string_agg((to_jsonb(x) - 'display_name')::text, ';' ORDER BY x.id)) FROM structure x
UNION ALL SELECT md5(string_agg((to_jsonb(o) - 'display_name')::text, ';' ORDER BY o.id)) FROM village_object o`), " ")
}

func namesAndLooks(t *testing.T, f *integrationFixture) string {
	t.Helper()
	return strings.Join(queryStrings(t, f, `
SELECT md5(string_agg(a.id || a.display_name || a.sprite_id || coalesce(a.llm_memory_agent, ''), ';' ORDER BY a.id)) FROM actor a
UNION ALL SELECT md5(string_agg(to_jsonb(s)::text, ';' ORDER BY s.id)) FROM npc_sprite s
UNION ALL SELECT md5(string_agg(s.id || s.display_name, ';' ORDER BY s.id)) FROM structure s
UNION ALL SELECT md5(string_agg(o.id || coalesce(o.display_name, '-'), ';' ORDER BY o.id)) FROM village_object o`), " ")
}

func TestIntegration_MoveIn(t *testing.T) {
	f := newInstall(t)
	ours := queryStrings(t, f, `
SELECT a.display_name FROM actor a JOIN npc_sprite s ON s.id = a.sprite_id WHERE s.rig IS NOT NULL`)
	v := drawPeople(t, 3)
	if len(ours) != len(v.People) {
		t.Fatalf("the starter village has %d people, and %d are drawn", len(ours), len(v.People))
	}
	before := everythingBut(t, f)
	if err := MoveIn(t.Context(), f.Pool, v, "Beverly"); err != nil {
		t.Fatal(err)
	}
	if everythingBut(t, f) != before {
		t.Error("something else than names, looks and accounts has changed")
	}
	after := namesAndLooks(t, f)

	// An install whose layout failed does it again at the next run.
	if err := MoveIn(t.Context(), f.Pool, v, "Beverly"); err != nil {
		t.Fatalf("a second time: %v", err)
	}
	if namesAndLooks(t, f) != after {
		t.Error("the second time changed something")
	}

	checkNothingIsCalled(t, f, ours)

	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
	if err != nil {
		t.Fatal(err)
	}
	if logged.Len() > 0 {
		t.Errorf("the engine finds faults:\n%s", logged.String())
	}
	for _, p := range v.People {
		a := w.Actors[p.Actor]
		if a == nil || a.DisplayName != p.Name || a.SpriteID != sim.OutfitSpriteID(p.Actor) || w.Sprites[a.SpriteID] == nil {
			t.Errorf("%s has not moved in: %+v", p.Name, a)
			continue
		}
		if p.Mind != nil && (a.LLMAgent != p.Mind.Agent || a.Kind != sim.KindNPCStateful) {
			t.Errorf("%s has the account %q and is of kind %v", p.Name, a.LLMAgent, a.Kind)
		}
	}
	if w.Settings.VillageName != "Beverly" {
		t.Errorf("the village is called %q", w.Settings.VillageName)
	}
	for _, b := range v.Buildings {
		if s := w.Structures[b.Structure]; s == nil || s.DisplayName != b.Name {
			t.Errorf("%s is %+v", b.Name, s)
		}
	}

	// The layout comes after them, and then nobody moves in any more.
	if _, err := LayVillageOut(t.Context(), f.Pool, 21); err != nil {
		t.Fatal(err)
	}
	if err := MoveIn(t.Context(), f.Pool, drawPeople(t, 4), "Beverly"); !errors.Is(err, ErrNotStarterVillage) {
		t.Errorf("after the layout: err = %v, want ErrNotStarterVillage", err)
	}
	if namesAndLooks(t, f) == "" || !strings.HasPrefix(namesAndLooks(t, f), strings.Fields(after)[0]) {
		t.Error("the refused people changed the village")
	}
}

// checkNothingIsCalled searches every text in the database for a name of our villagers,
// first names and surnames too.
func checkNothingIsCalled(t *testing.T, f *integrationFixture, names []string) {
	t.Helper()
	var words []string
	for _, name := range names {
		for _, word := range strings.Fields(strings.TrimPrefix(name, "Constable ")) {
			words = append(words, word)
		}
	}
	pattern := `\y(` + strings.Join(words, "|") + `)\y`
	columns := queryStrings(t, f, `
SELECT format('%I.%I', c.table_name, c.column_name)
  FROM information_schema.columns c JOIN information_schema.tables t USING (table_schema, table_name)
 WHERE c.table_schema = 'public' AND t.table_type = 'BASE TABLE' AND c.table_name <> 'migrations_applied'
   AND c.data_type IN ('text', 'character varying', 'jsonb', 'json', 'ARRAY')`)
	if len(columns) < 50 {
		t.Fatalf("only %d columns of text", len(columns))
	}
	for _, column := range columns {
		table, name, _ := strings.Cut(column, ".")
		for _, hit := range queryStrings(t, f, `SELECT left(`+name+`::text, 120) FROM `+table+` WHERE `+name+`::text ~ $1`, pattern) {
			t.Errorf("%s still has one of our villagers: %q", column, hit)
		}
	}
}

// A village that people live in keeps its people, ours included.
func TestIntegration_MoveInRefusesALivedInVillage(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T) *integrationFixture{
		"no mark, as ours": livingVillage,
		"an engine has started on it": func(t *testing.T) *integrationFixture {
			f := newInstall(t)
			if err := SettleVillage(t.Context(), f.Pool); err != nil {
				t.Fatal(err)
			}
			return f
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := prepare(t)
			before := namesAndLooks(t, f)
			if err := MoveIn(t.Context(), f.Pool, drawPeople(t, 3), "Beverly"); !errors.Is(err, ErrNotStarterVillage) {
				t.Errorf("err = %v, want ErrNotStarterVillage", err)
			}
			if namesAndLooks(t, f) != before {
				t.Error("the refused people changed the village")
			}
		})
	}
}

// One place that is not there stops the whole move.
func TestIntegration_MoveInIsAllOrNothing(t *testing.T) {
	f := newInstall(t)
	before := namesAndLooks(t, f)
	v := drawPeople(t, 3)
	v.Buildings[len(v.Buildings)-1].Structure = "00000000-0000-0000-0000-000000000000"
	if err := MoveIn(t.Context(), f.Pool, v, "Beverly"); err == nil {
		t.Fatal("no error for a building that is not there")
	}
	if namesAndLooks(t, f) != before {
		t.Error("half of the people moved in")
	}
}
