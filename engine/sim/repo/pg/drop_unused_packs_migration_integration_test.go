package pg

import (
	"slices"
	"testing"
)

// LLM-1559: the unused packs leave the list of packs, but not while an asset or a
// sprite still points at one (asset.pack_id has no foreign key to stop the delete).
func TestDropUnusedPacksMigration_Integration(t *testing.T) {
	f := newFixture(t)
	packs := func(when string, want ...string) {
		t.Helper()
		if got := column(t, f, `SELECT id FROM tileset_pack WHERE id IN ('tiny-swords', 'mystic-woods', 'rgs-cc0') ORDER BY id`); !slices.Equal(got, want) {
			t.Errorf("%s: packs = %v, want %v", when, got, want)
		}
	}
	up, down := readMigrationsFile(t, "LLM-1559-drop-unused-packs_up.sql"), readMigrationsFile(t, "LLM-1559-drop-unused-packs_down.sql")
	packs("after all migrations")

	execAll(t, f, down, down)
	packs("down, twice", "mystic-woods", "rgs-cc0", "tiny-swords")

	const asset, sprite = "15590000-0000-4000-8000-000000000001", "15590000-0000-4000-8000-000000000002"
	execAll(t, f, `INSERT INTO asset (id, name, category, pack_id) VALUES ('`+asset+`', 'Old House', 'structure', 'tiny-swords')`,
		`INSERT INTO npc_sprite (id, name, sheet, frame_width, frame_height, pack_id) VALUES ('`+sprite+`', 'Old Player', 'x.png', 32, 32, 'mystic-woods')`, up)
	packs("up with an asset and a sprite of two packs", "mystic-woods", "tiny-swords")

	execAll(t, f, `DELETE FROM asset WHERE id = '`+asset+`'`, `DELETE FROM npc_sprite WHERE id = '`+sprite+`'`, up, up)
	packs("up with nothing left, twice")
}
