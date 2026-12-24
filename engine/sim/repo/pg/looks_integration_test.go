package pg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1563: the migration, on a village that has the burying ground, and the repo.
func TestLooks_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	run := func(way string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "LLM-1563-look-closely_"+way+".sql"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Pool.Exec(ctx, string(b)); err != nil {
			t.Fatalf("%s: %v", way, err)
		}
	}
	// The template ran it where no yard is: two tables, no rows.
	if n := buryingCount(t, f, `SELECT (SELECT count(*) FROM object_look) + (SELECT count(*) FROM game_text)`); n != 0 {
		t.Fatalf("a village without the yard: %d rows", n)
	}
	seedChurch(t, f)
	if _, err := f.Pool.Exec(ctx, buryingSQL(t, "up")); err != nil {
		t.Fatal(err)
	}
	const (
		tall   = "dc12fc3b-7cd2-5de3-b174-2311001b44a1"
		rail   = "0e6ee418-7277-5609-99ee-b02161fe971d"
		broke  = "dded07ec-5635-5443-a1c3-3c5990eb4918"
		chosen = "b1466f60-7df1-57ce-90f5-c252ebe25afd"
	)
	// Two graves have a standing place that somebody chose, one of them the very
	// place the migration would give it.
	for id, at := range map[string]int{broke: 2, chosen: 1} {
		if _, err := f.Pool.Exec(ctx, `UPDATE village_object SET loiter_offset_x = 2 * ($2::integer - 1), loiter_offset_y = $2::integer WHERE id = $1`, id, at); err != nil {
			t.Fatal(err)
		}
	}
	run("down")
	run("up")

	r := NewLooksRepo(f.Pool)
	looks, err := r.LoadLooks(ctx)
	if err != nil || len(looks) != 14 || looks[tall] != (sim.ObjectLook{Picture: "grave-1", TextGroup: "burying-ground", TextIndex: 1}) {
		t.Fatalf("looks: %v, %v", looks, err)
	}
	seen := map[int]bool{}
	for id, l := range looks {
		if err := l.Validate(); err != nil || seen[l.TextIndex] {
			t.Errorf("%s: %+v, %v", id, l, err)
		}
		seen[l.TextIndex] = true
	}
	// Every grave has a look, and nothing else of the yard has.
	const graves = `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id LEFT JOIN object_look l ON l.object_id = o.id
	                WHERE ((a.name LIKE 'Headstone%' OR a.name LIKE 'Grave%') AND a.category = 'burying-ground') <> (l.object_id IS NOT NULL)`
	if n := buryingCount(t, f, graves); n != 0 {
		t.Errorf("%d objects of the yard are wrong", n)
	}
	stand := func(id string) (x, y *int) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, `SELECT loiter_offset_x, loiter_offset_y FROM village_object WHERE id = $1`, id).Scan(&x, &y); err != nil {
			t.Fatal(err)
		}
		return x, y
	}
	for id, want := range map[string][2]int{tall: {0, 1}, rail: {0, -1}, broke: {2, 2}} {
		if x, y := stand(id); x == nil || y == nil || *x != want[0] || *y != want[1] {
			t.Errorf("standing place of %s: %v, %v, want %v", id, x, y, want)
		}
	}

	// The repo's writes, and a rerun that keeps them.
	key := sim.TextKey{Group: "burying-ground", Index: 1, Language: "en"}
	for _, body := range []string{"first", "# A NAME\na line under it"} {
		if err := r.SaveText(ctx, key, body); err != nil {
			t.Fatal(err)
		}
	}
	other := sim.ObjectLook{Picture: "tree-1", TextGroup: "wood", TextIndex: 3}
	if err := r.SaveLook(ctx, rail, &other); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveLook(ctx, broke, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveLook(ctx, "00000000-0000-4000-8000-000000000001", &other); err == nil {
		t.Error("a look for an object that is not in the database was saved")
	}
	looks, err = r.LoadLooks(ctx)
	if err != nil || len(looks) != 13 || looks[rail] != other {
		t.Errorf("after the writes: %v, %v", looks, err)
	}
	texts, err := r.LoadTexts(ctx)
	if err != nil || len(texts) != 1 || texts[key] != "# A NAME\na line under it" {
		t.Errorf("texts: %v, %v", texts, err)
	}
	run("up")
	if looks, err = r.LoadLooks(ctx); err != nil || len(looks) != 13 || looks[rail] != other {
		t.Errorf("the rerun changed the looks: %v, %v", looks, err)
	}
	if err := r.SaveText(ctx, key, ""); err != nil {
		t.Fatal(err)
	}
	if texts, err = r.LoadTexts(ctx); err != nil || len(texts) != 0 {
		t.Errorf("an empty text stays: %v, %v", texts, err)
	}
	// A grave deleted in the editor takes its look along.
	if _, err := f.Pool.Exec(ctx, `DELETE FROM village_object WHERE id = $1`, rail); err != nil {
		t.Fatal(err)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM object_look WHERE object_id = '`+rail+`'`); n != 0 {
		t.Error("a look without its object")
	}

	// The down goes by what the up set, whatever became of the look since.
	if err := r.SaveLook(ctx, tall, nil); err != nil {
		t.Fatal(err)
	}
	run("down")
	run("down")
	if x, y := stand(tall); x != nil || y != nil {
		t.Errorf("the down left the standing place at %v, %v", *x, *y)
	}
	for _, id := range []string{broke, chosen} {
		if x, _ := stand(id); x == nil {
			t.Errorf("the down took away the standing place that somebody chose for %s", id)
		}
	}
	run("up")
}
