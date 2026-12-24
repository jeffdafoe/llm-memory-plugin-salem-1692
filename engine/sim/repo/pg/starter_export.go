package pg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// starter_export.go — makes the starter village of a new install from a live one
// (LLM-1489): its map, buildings, catalogs and villagers, with their coins and
// stock, and no players, memories or history. starter_tables.go says what goes in.

// StarterVillage is the copy, ready to be written to files.
type StarterVillage struct {
	// SQL loads the village into a new database whose schema has had Migrations.
	SQL []byte
	// Migrations are the names of the migrations the source database has had, in
	// name order. What they do to the catalogs is in the copy already, and what
	// later ones do is not.
	Migrations []string
	// Rows counts each table, in the order of the file.
	Rows []StarterRows
	// Notes are for the person who makes the copy to read.
	Notes []string
	// Names are the places in SQL where the name of a player or an account, or of
	// someone who placed things, is a word. The copy must not be published before
	// a person has looked at each.
	Names map[string][]string
}

// StarterRows is how many rows of a table are in the copy.
type StarterRows struct {
	Table string
	Rows  int
}

// ourArt is a sheet that is in this repository. The others are bought tilesets,
// which may not be given away.
const ourArt = `LIKE 'res://%'`

// boughtGround is ground that was shaped for a building in bought art, by asset name
// and as tiles from its anchor. It goes when the building goes: the water becomes
// grass, and the fence pieces and the beasts on the water are left out.
var boughtGround = map[string]struct{ left, top, right, bottom int }{
	"Blue Castle": {-9, -14, 13, 5}, // the moat of the Large Mansion
}

// ExportStarterVillage makes a starter village from the village in the database. It
// only reads.
func ExportStarterVillage(ctx context.Context, pool Pool) (*StarterVillage, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("starter village: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY`); err != nil {
		return nil, fmt.Errorf("starter village: %w", err)
	}
	// A cast to text must not depend on the server's settings.
	if _, err := tx.Exec(ctx, `SET LOCAL extra_float_digits = 1; SET LOCAL bytea_output = 'hex'; SET LOCAL standard_conforming_strings = on`); err != nil {
		return nil, fmt.Errorf("starter village: %w", err)
	}
	if err := checkStarterColumns(ctx, tx); err != nil {
		return nil, err
	}
	terrain, scope, err := starterScope(ctx, tx)
	if err != nil {
		return nil, err
	}

	// A villager must not lose his look without a word.
	bought, err := texts(ctx, tx, scope.fill(`SELECT t.display_name FROM public.actor t
		WHERE t.id IN {actors} AND t.sprite_id IS NOT NULL AND t.sprite_id NOT IN {sprites} ORDER BY t.display_name, t.id`))
	if err != nil {
		return nil, fmt.Errorf("starter village: sprites: %w", err)
	}
	if len(bought) > 0 {
		return nil, fmt.Errorf("starter village: drawn with a bought sprite, give them one of ours first: %s", strings.Join(bought, ", "))
	}

	v := &StarterVillage{}
	var out bytes.Buffer
	out.WriteString(starterHead)
	for i := len(starterTables) - 1; i >= 0; i-- {
		fmt.Fprintf(&out, "DELETE FROM public.%s;\n", starterTables[i].name)
	}
	for _, table := range starterTables {
		rows, err := table.rows(ctx, tx, scope)
		if err != nil {
			return nil, err
		}
		if table.name == "village_terrain" && len(rows) == 1 {
			rows[0] = strings.Replace(rows[0], "NULL", starterTerrain(terrain), 1)
		}
		v.Rows = append(v.Rows, StarterRows{table.name, len(rows)})
		if len(rows) == 0 {
			continue
		}
		// OVERRIDING lets the copied ids into columns that number themselves.
		fmt.Fprintf(&out, "\nINSERT INTO public.%s (%s) OVERRIDING SYSTEM VALUE VALUES\n(%s);\n",
			table.name, strings.Join(table.columns(), ", "), strings.Join(rows, "),\n("))
	}
	if err := writeSequences(ctx, tx, &out); err != nil {
		return nil, err
	}
	fmt.Fprintf(&out, "\nINSERT INTO public.setting (key, value) VALUES ('%s', '%s');\n", villageLayoutSetting, villageLayoutStarter)
	v.SQL = out.Bytes()

	if v.Migrations, err = texts(ctx, tx, `SELECT migration_name FROM public.migrations_applied ORDER BY migration_name COLLATE "C"`); err != nil {
		return nil, err
	}
	if v.Notes, err = starterNotes(ctx, tx, scope); err != nil {
		return nil, err
	}
	if v.Names, err = starterNames(ctx, tx, v.SQL); err != nil {
		return nil, err
	}
	return v, nil
}

const starterHead = `-- The starter village of a new install (LLM-1489). Made by engine/sim/cmd/starter-export:
-- do not edit it by hand. Load it once, into a new database, in one transaction.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.actor) OR EXISTS (SELECT 1 FROM public.village_object)
       OR EXISTS (SELECT 1 FROM public.agent_action_log) THEN
        RAISE EXCEPTION 'this database already has a village';
    END IF;
END $$;

`

// columns are the table's columns in the file, those copied first.
func (t starterTable) columns() []string {
	return append(strings.Fields(t.copy), slices.Sorted(maps.Keys(t.set))...)
}

// rows reads the table's rows as SQL value lists.
func (t starterTable) rows(ctx context.Context, tx pgx.Tx, scope starterWords) ([]string, error) {
	var values []string
	for _, c := range t.columns() {
		expr, ok := t.set[c]
		if !ok {
			expr = "t." + c
		}
		values = append(values, "quote_nullable(("+expr+")::text)")
	}
	where := t.where
	if where == "" {
		where = "true"
	}
	rows, err := texts(ctx, tx, scope.fill("SELECT concat_ws(', ', "+strings.Join(values, ", ")+") FROM public."+t.name+
		" t WHERE "+where+" ORDER BY "+t.order))
	if err != nil {
		return nil, fmt.Errorf("starter village: %s: %w", t.name, err)
	}
	return rows, nil
}

func texts(ctx context.Context, tx pgx.Tx, q string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

var errStarterColumns = errors.New("starter_tables.go does not fit this database")

// checkStarterColumns refuses a database with a table or column that
// starter_tables.go does not name, or without one that it does.
func checkStarterColumns(ctx context.Context, tx pgx.Tx) error {
	have, err := texts(ctx, tx, `
SELECT c.table_name || '.' || c.column_name
  FROM information_schema.columns c
  JOIN information_schema.tables t USING (table_schema, table_name)
 WHERE c.table_schema = 'public' AND t.table_type = 'BASE TABLE'`)
	if err != nil {
		return fmt.Errorf("starter village: read the columns: %w", err)
	}
	leftOut := map[string]bool{}
	for _, t := range strings.Fields(starterLeftOut) {
		leftOut[t] = true
	}
	named := map[string]bool{}
	var wrong []string
	for _, t := range starterTables {
		for _, c := range append(t.columns(), strings.Fields(t.leave)...) {
			if named[t.name+"."+c] {
				wrong = append(wrong, t.name+"."+c+" is named twice")
			}
			named[t.name+"."+c] = true
		}
	}
	for _, c := range have {
		table, _, _ := strings.Cut(c, ".")
		if !named[c] && !leftOut[table] {
			wrong = append(wrong, c+" is not named")
		}
		delete(named, c)
	}
	for c := range named {
		wrong = append(wrong, c+" is not in the database")
	}
	if len(wrong) > 0 {
		slices.Sort(wrong)
		return fmt.Errorf("starter village: %w: %s", errStarterColumns, strings.Join(wrong, "; "))
	}
	return nil
}

// starterScope works out which rows are in the copy, and gives the ground it stands
// on. The result fills in the words in braces of starter_tables.go.
func starterScope(ctx context.Context, tx pgx.Tx) (*sim.Terrain, starterWords, error) {
	terrain, err := NewTerrainRepo(tx).Load(ctx)
	if err != nil {
		return nil, starterWords{}, err
	}
	if terrain == nil {
		return nil, starterWords{}, errors.New("starter village: the village has no terrain")
	}
	assets, err := NewAssetsRepo(tx).LoadAll(ctx)
	if err != nil {
		return nil, starterWords{}, err
	}
	objects, err := NewVillageObjectsRepo(tx).LoadAll(ctx)
	if err != nil {
		return nil, starterWords{}, err
	}
	actors, err := NewActorsRepo(tx).LoadAll(ctx)
	if err != nil {
		return nil, starterWords{}, err
	}
	noObjects, noActors := clearBoughtGround(terrain, assets, objects, actors)

	var settings []string
	for _, key := range sim.SettingKeys() {
		if !starterSettingsLeftOut[key] {
			settings = append(settings, key)
		}
	}
	const boughtTree = `(SELECT a.id FROM public.asset a WHERE a.category = 'tree' AND a.id NOT IN {assets})`
	const treeAssets = `SELECT a.id FROM public.asset a WHERE a.category = 'tree' AND a.id IN {assets}`
	return terrain, starterWords{strings.NewReplacer(
		"{settings}", sqlList(settings),
		// Drawn with art of our own in every state.
		"{assets}", `(SELECT a.id FROM public.asset a WHERE NOT EXISTS (
			SELECT 1 FROM public.asset_state s WHERE s.asset_id = a.id AND s.sheet NOT `+ourArt+`))`,
		// A look that was made for one actor has his name, so it goes only with a
		// villager who wears it. Its id is a UUID of version 5 (sim.OutfitSpriteID); those
		// of the looks that came with the game are of version 4.
		"{sprites}", `(SELECT n.id FROM public.npc_sprite n WHERE n.sheet `+ourArt+`
			AND (substr(n.id::text, 15, 1) <> '5' OR n.id IN (SELECT w.sprite_id FROM public.actor w WHERE w.id IN {actors})))`,
		// The villagers and their beasts, not the players. Travelers have no actor row.
		"{actors}", `(SELECT v.id FROM public.actor v WHERE COALESCE(v.login_username, '') = ''
			AND v.id::text NOT IN `+sqlList(noActors)+`)`,
		// The lasting things. What belongs to someone who is not in the copy is not in
		// it either, nor a storm's wreckage, a building in bought art, or anything
		// attached to what is left out.
		"{objects}", `(WITH RECURSIVE fit AS (
				SELECT o.id, o.attached_to FROM public.village_object o JOIN public.asset oa ON oa.id = o.asset_id
				 WHERE (o.asset_id IN {assets} OR o.asset_id IN `+boughtTree+`)
				   AND o.expires_at IS NULL AND oa.category <> 'debris' AND NOT 'road_obstacle' = ANY (o.tags)
				   AND (COALESCE(o.owner_actor_id, '') = '' OR o.owner_actor_id IN (SELECT id::text FROM public.actor WHERE id IN {actors}))
				   AND o.id::text NOT IN `+sqlList(noObjects)+`
			), kept AS (
				SELECT id FROM fit WHERE attached_to IS NULL
				UNION SELECT fit.id FROM fit JOIN kept ON fit.attached_to = kept.id
			) SELECT id FROM kept)`,
		"{structures}", `(SELECT s.id FROM public.structure s WHERE s.id IN (SELECT b.id::text FROM public.village_object b WHERE b.id IN {objects}))`,
		// A bought tree becomes one of ours, always the same one for the same place.
		"{asset}", `(CASE WHEN t.asset_id IN {assets} THEN t.asset_id ELSE (
			SELECT x.id FROM (`+treeAssets+`) x ORDER BY md5(x.id::text || t.id::text) LIMIT 1) END)`,
		// The whole state that a broken one names, or an asset's first whole state.
		"{mended}", `(SELECT COALESCE(
			(SELECT substr(g.tag, length('minor-of-') + 1) FROM public.asset_state_tag g WHERE g.state_id = c.id AND g.tag LIKE 'minor-of-%' ORDER BY g.tag LIMIT 1),
			(SELECT w.state FROM public.asset_state w
			  WHERE w.asset_id = c.asset_id
			    AND EXISTS (SELECT 1 FROM public.asset_state_tag g WHERE g.state_id = c.id AND g.tag = '`+sim.TagDamaged+`')
			    AND NOT EXISTS (SELECT 1 FROM public.asset_state_tag g WHERE g.state_id = w.id AND g.tag IN ('`+sim.TagDamaged+`', '`+sim.TagBackLayer+`'))
			  ORDER BY w.id LIMIT 1))
			FROM public.asset_state c WHERE c.asset_id = t.asset_id AND c.state = t.current_state)`,
		"{start}", `(CASE WHEN t.home_structure_id IN {structures} THEN t.home_structure_id
			WHEN t.work_structure_id IN {structures} THEN t.work_structure_id END)`,
	)}, nil
}

// starterWords puts SQL in the place of the words in braces.
type starterWords struct{ words *strings.Replacer }

// fill fills q in. What stands for a word may hold other words.
func (s starterWords) fill(q string) string {
	for {
		next := s.words.Replace(q)
		if next == q {
			return q
		}
		q = next
	}
}

// clearBoughtGround takes up the ground that was shaped for a building in bought
// art, and names what stood on it and must go too.
func clearBoughtGround(terrain *sim.Terrain, assets map[sim.AssetID]*sim.Asset, objects map[sim.VillageObjectID]*sim.VillageObject,
	actors map[sim.ActorID]*sim.Actor) (noObjects, noActors []string) {
	for _, building := range objects {
		a := assets[building.AssetID]
		if a == nil {
			continue
		}
		ground, ok := boughtGround[a.Name]
		if !ok {
			continue
		}
		at := building.Pos.Tile()
		on := func(t sim.TilePos) bool {
			return t.X >= at.X+ground.left && t.X <= at.X+ground.right && t.Y >= at.Y+ground.top && t.Y <= at.Y+ground.bottom
		}
		for id, o := range objects {
			if fence := assets[o.AssetID]; fence != nil && fence.Category == "fence" && on(o.Pos.Tile()) {
				noObjects = append(noObjects, string(id))
			}
		}
		for i, b := range terrain.Data {
			t := sim.TilePos{X: i % sim.MapW, Y: i / sim.MapW}
			if !on(t) || b != sim.TerrainShallowWater && b != sim.TerrainDeepWater {
				continue
			}
			terrain.Data[i] = sim.TerrainLightGrass
			for id, beast := range actors {
				if beast.Pos == t && beast.HomeStructureID == "" && beast.WorkStructureID == "" {
					noActors = append(noActors, string(id))
				}
			}
		}
	}
	return noObjects, noActors
}

// sqlList is a SQL list of strings. NULL stands for an empty one; the lists here are
// only used with IN and NOT IN over text that is never NULL, so it must be a value
// that matches nothing.
func sqlList(values []string) string {
	quoted := []string{"''"}
	for _, v := range values {
		quoted = append(quoted, "'"+strings.ReplaceAll(v, "'", "''")+"'")
	}
	return "(" + strings.Join(quoted, ", ") + ")"
}

// starterTerrain is the land as SQL, one row of the map to a line, each tile its type.
func starterTerrain(t *sim.Terrain) string {
	var b strings.Builder
	b.WriteString("decode(")
	for y := 0; y < sim.MapH; y++ {
		b.WriteString("\n'")
		for _, tile := range t.Data[y*sim.MapW : (y+1)*sim.MapW] {
			fmt.Fprintf(&b, "%02x", tile)
		}
		b.WriteString("'")
	}
	b.WriteString(", 'hex')")
	return b.String()
}

// writeSequences sets each id counter of the copied tables past the copied ids. Not
// by setval, which stays when the load is rolled back.
func writeSequences(ctx context.Context, tx pgx.Tx, out *bytes.Buffer) error {
	out.WriteString("\n")
	for _, t := range starterTables {
		if !slices.Contains(t.columns(), "id") {
			continue
		}
		var sequence *string
		if err := tx.QueryRow(ctx, `SELECT pg_get_serial_sequence($1, 'id')`, "public."+t.name).Scan(&sequence); err != nil {
			return fmt.Errorf("starter village: id counter of %s: %w", t.name, err)
		}
		if sequence == nil {
			continue
		}
		var next int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(id), 0) + 1 FROM public.`+t.name).Scan(&next); err != nil {
			return fmt.Errorf("starter village: last id of %s: %w", t.name, err)
		}
		fmt.Fprintf(out, "ALTER SEQUENCE %s RESTART WITH %d;\n", *sequence, next)
	}
	return nil
}

// starterNotes tells what is left out: the placed things and the settings, by name.
func starterNotes(ctx context.Context, tx pgx.Tx, scope starterWords) ([]string, error) {
	keys, err := texts(ctx, tx, scope.fill(`SELECT key FROM public.setting WHERE key NOT IN {settings} ORDER BY key COLLATE "C"`))
	if err != nil {
		return nil, fmt.Errorf("starter village: settings: %w", err)
	}
	notes, err := texts(ctx, tx, scope.fill(`
SELECT format('left out: %s x %s%s', count(*), a.name, CASE WHEN t.owner_actor_id IS NULL THEN '' ELSE ' (owned)' END)
  FROM public.village_object t JOIN public.asset a ON a.id = t.asset_id
 WHERE t.id NOT IN {objects}
 GROUP BY a.name, t.owner_actor_id IS NULL ORDER BY a.name, t.owner_actor_id IS NULL`))
	if err != nil {
		return nil, fmt.Errorf("starter village: what is left out: %w", err)
	}
	if len(keys) > 0 {
		notes = append(notes, "settings left out: "+strings.Join(keys, ", "))
	}
	return notes, nil
}

// starterNames finds the names of people and accounts in the file, each with the text
// around it.
func starterNames(ctx context.Context, tx pgx.Tx, file []byte) (map[string][]string, error) {
	sources := []string{
		`SELECT login_username AS n FROM public.actor WHERE COALESCE(login_username, '') <> ''`,
		`SELECT display_name FROM public.actor WHERE COALESCE(login_username, '') <> ''`,
		`SELECT placed_by FROM public.village_object`,
		`SELECT owner FROM public.village_object`,
	}
	// The logins of the first version, which nothing uses any more (LLM-1475).
	for table, q := range map[string]string{
		`public."user"`:       `SELECT username FROM public."user" UNION SELECT email FROM public."user"`,
		`public.user_profile`: `SELECT alias FROM public.user_profile`,
	} {
		var there bool
		if err := tx.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&there); err != nil {
			return nil, fmt.Errorf("starter village: names: %w", err)
		}
		if there {
			sources = append(sources, q)
		}
	}
	names, err := texts(ctx, tx, `SELECT DISTINCT lower(n) FROM (`+strings.Join(sources, " UNION ")+`) q WHERE btrim(COALESCE(n, '')) <> ''`)
	if err != nil {
		return nil, fmt.Errorf("starter village: names: %w", err)
	}
	found := map[string][]string{}
	// Only the data: the statements around it are full of words like "home".
	var data []string
	for line := range strings.Lines(string(file)) {
		if !strings.HasPrefix(line, "INSERT INTO public.") && !strings.HasPrefix(line, "DELETE FROM public.") {
			data = append(data, line)
		}
	}
	text := strings.Join(data, "")
	for _, name := range names {
		for _, i := range wordsIn(text, name) {
			around := text[max(0, i-40):min(len(text), i+len(name)+40)]
			found[name] = append(found[name], strings.ToValidUTF8(strings.ReplaceAll(around, "\n", " "), ""))
		}
	}
	return found, nil
}

// wordsIn is where word stands in text with no letter or digit on either side. It
// does not tell capital letters from small ones.
func wordsIn(text, word string) []int {
	letter := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	var at []int
	for _, m := range regexp.MustCompile(`(?i)`+regexp.QuoteMeta(word)).FindAllStringIndex(text, -1) {
		// At either end of the text these give RuneError, which is not a letter.
		before, _ := utf8.DecodeLastRuneInString(text[:m[0]])
		after, _ := utf8.DecodeRuneInString(text[m[1]:])
		if !letter(before) && !letter(after) {
			at = append(at, m[0])
		}
	}
	return at
}
