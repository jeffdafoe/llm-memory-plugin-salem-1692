package pg

import "testing"

// LLM-1559: the bought pack leaves the list of packs, but not while an asset or a
// sprite still points at it (asset.pack_id has no foreign key to stop the delete).
func TestDropTinySwordsPackMigration_Integration(t *testing.T) {
	f := newFixture(t)
	packs := func(when string, want int) {
		t.Helper()
		if got := column(t, f, `SELECT id FROM tileset_pack WHERE id = 'tiny-swords'`); len(got) != want {
			t.Errorf("%s: %d Tiny Swords rows, want %d", when, len(got), want)
		}
	}
	up, down := readMigrationsFile(t, "LLM-1559-drop-tiny-swords-pack_up.sql"), readMigrationsFile(t, "LLM-1559-drop-tiny-swords-pack_down.sql")
	packs("after all migrations", 0)

	execAll(t, f, down, down)
	packs("down, twice", 1)

	const asset, sprite = "15590000-0000-4000-8000-000000000001", "15590000-0000-4000-8000-000000000002"
	execAll(t, f, `INSERT INTO asset (id, name, category, pack_id) VALUES ('`+asset+`', 'Old House', 'structure', 'tiny-swords')`, up)
	packs("up with an asset of the pack", 1)

	execAll(t, f, `DELETE FROM asset WHERE id = '`+asset+`'`,
		`INSERT INTO npc_sprite (id, name, sheet, frame_width, frame_height, pack_id) VALUES ('`+sprite+`', 'Old Sheep', 'x.png', 32, 32, 'tiny-swords')`, up)
	packs("up with a sprite of the pack", 1)

	execAll(t, f, `DELETE FROM npc_sprite WHERE id = '`+sprite+`'`, up, up)
	packs("up with nothing left, twice", 0)
}
