-- LLM-1528: a sawmill on a new stream, where the Archery Range was.
--
-- Jeff (2026-12-24, look and plan approved 2026-12-25): the Archery Range, the last
-- but one of the bought Tiny Swords buildings, goes. A stream joins the two ponds, a
-- sawmill's wheel stands in it, and a lumberyard takes the ground before it down to the
-- road. This is the building, the yard and the ground; the goods and the people come in
-- their own migrations.
--
-- THE CATALOG, on every database, our own art made by tools/structure-art/sawmill.py
-- (its --check compares the numbers here with the art): the Sawmill, open in front, so
-- whoever is inside is seen (visible_when_inside, as the Bloomery and the Cider Mill);
-- its picture is empty, and the client draws the wheel, the saw and the log over it
-- (saw_work.gd). And three stacks of its yard: logs, boards and firewood. They have no
-- display_name on purpose: a named thing is a place to the villagers.
--
-- THE PLACE, only where the Archery Range stands.
--   * The Range's placement keeps its id, so what points at the place still does, and
--     becomes the Sawmill, at the centre of tile (-27, -16). Its door, the steps at the
--     open front, is at (-2, 2) of that; visitors wait at (-2, 4), in the yard.
--   * The logs lie at tile (-36, -15), the boards at (-33, -10), the firewood at
--     (-39, -11). Six tiles by three between the mill and the road stay free for a cart
--     to load (LLM-1578), and everything on the way there is two tiles wide.
--   * A bridge, as our other three, where the road crosses the stream, tile (-23, -8).
--
-- THE GROUND: 125 tiles. 47 become water, the stream, three wide from pond to pond; 78
-- become bare earth, the yard. The old ground is kept in llm1528_ground. Tiles are
-- counted from world (0, 0), and their place in the grid is worked out from its size:
-- 260x204 has (0, 0) at tile (100, 136).
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. An older
-- engine and client run with it too: the mill is then an empty shed. Convergent: a rerun
-- writes the catalog back as authored and leaves the place alone.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

-- The column of LLM-1572, which a new install runs after this file.
ALTER TABLE asset ADD COLUMN IF NOT EXISTS category_group character varying(30)
    CONSTRAINT asset_category_group_slug CHECK (category_group ~ '^[a-z0-9]+(-[a-z0-9]+)*$');

DO $$
DECLARE
    range_   CONSTANT uuid := '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
    archery  CONSTANT uuid := '84a2e5af-59c7-4484-b272-2c577afb2c76';
    mill     CONSTANT uuid := '7d0e4b52-1528-5a11-9c01-5a3711d00001';
    bridge   CONSTANT uuid := '35c7f051-266c-42a9-8650-f4f7ad4dc6a6';
    land bytea;
    wide integer;
    high integer;
    spot integer;
    old integer;
    object_gen bigint;
    structure_gen bigint;
    bad integer;
    tile record;
BEGIN
    CREATE TEMP TABLE llm1528_asset (id uuid PRIMARY KEY, name text UNIQUE, category text, sheet text, anchor_px integer, anchor_py integer, w integer, h integer,
                                     f_left integer, f_right integer, f_top integer, f_bottom integer, door_x integer, door_y integer, open_front boolean) ON COMMIT DROP;
    INSERT INTO llm1528_asset VALUES
        ('7d0e4b52-1528-5a11-9c01-5a3711d00001', 'Sawmill', 'structure', 'sawmill', 176, 200, 400, 300, 5, 5, 2, 2, -2, 2, true),
        ('7d0e4b52-1528-5a11-9c01-5a3711d00002', 'Log Stack', 'sawmill', 'sawmill-logs', 82, 98, 178, 124, 2, 2, 1, 0, NULL, NULL, false),
        ('7d0e4b52-1528-5a11-9c01-5a3711d00003', 'Board Stack', 'sawmill', 'sawmill-boards', 80, 100, 174, 123, 2, 2, 1, 0, NULL, NULL, false),
        ('7d0e4b52-1528-5a11-9c01-5a3711d00004', 'Firewood Rick', 'sawmill', 'sawmill-firewood', 77, 84, 168, 112, 2, 2, 1, 0, NULL, NULL, false);

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT id, name, category, 'default', anchor_px::double precision / w, anchor_py::double precision / h, 'objects', NULL, false, NULL,
           NULL, 'random_per_object', 0, true, false, 10,
           f_left, f_right, f_top, f_bottom, door_x, door_y,
           open_front, NULL, NULL, 1, false, 1
      FROM llm1528_asset
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
           anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle,
           footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
           footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom,
           door_offset_x = EXCLUDED.door_offset_x, door_offset_y = EXCLUDED.door_offset_y,
           visible_when_inside = EXCLUDED.visible_when_inside, render_scale = EXCLUDED.render_scale;
    -- The stacks are under SCENES in the editor.
    UPDATE asset SET category_group = 'scenes'
     WHERE id IN (SELECT id FROM llm1528_asset WHERE category = 'sawmill') AND category_group IS NULL;
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT a.id, s.state, 'res://assets/structures/' || a.sheet || '.png', s.k * a.w, 0, a.w, a.h, 1, 0
      FROM llm1528_asset a JOIN (VALUES ('default', 0), ('lit', 1)) s (state, k) ON s.k = 0 OR a.id = mill
     ORDER BY a.name, s.k
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    -- Day and night: the day/night switch flips the mill's two looks (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = mill AND s.state IN ('default', 'lit');
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT id, CASE state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END FROM asset_state WHERE asset_id = mill AND state IN ('default', 'lit');
    -- The lantern by the saw.
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT id, '#FFB872', 130, 1, 44, -68, 0.1, 1500, 0 FROM asset_state WHERE asset_id = mill AND state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy, offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms, pair_offset_x = EXCLUDED.pair_offset_x;

    -- Not all of them: a later file gives the stacks more looks (LLM-1528b).
    SELECT count(*) INTO bad FROM asset_state s JOIN llm1528_asset a ON a.id = s.asset_id WHERE s.state IN ('default', 'lit');
    IF bad <> 5 THEN
        RAISE EXCEPTION 'LLM-1528: % states on the new assets, want 5', bad;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = range_ AND asset_id <> mill) THEN
        RETURN;     -- a village without the Archery Range, or a rerun: the catalog is all
    END IF;

    -- The Archery Range as it was when this was written.
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = range_ AND asset_id = archery AND floor(x / 32) = -44 AND floor(y / 32) = -6
                    AND COALESCE(owner_actor_id, '') = '' AND cardinality(tags) = 0) THEN
        RAISE EXCEPTION 'LLM-1528: the Archery Range is not where it stood, not the Blue Archery Range, or somebody''s';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = archery AND id <> range_)
       OR EXISTS (SELECT 1 FROM asset_refresh_default WHERE asset_id = archery)
       OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = archery)
       OR (SELECT count(*) FROM asset_state WHERE asset_id = archery) <> 1
       OR EXISTS (SELECT 1 FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = archery)
       OR EXISTS (SELECT 1 FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = archery) THEN
        RAISE EXCEPTION 'LLM-1528: the Blue Archery Range has more on it than one state and one placement';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE attached_to = range_)
       OR EXISTS (SELECT 1 FROM structure_room WHERE structure_id::text = range_::text)
       OR EXISTS (SELECT 1 FROM actor WHERE range_::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
        RAISE EXCEPTION 'LLM-1528: something is attached to the Archery Range, or someone lives, works or is in it';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = bridge AND is_passage) THEN
        RAISE EXCEPTION 'LLM-1528: there is no Bridge to lay over the stream';
    END IF;

    CREATE TEMP TABLE llm1528_place (id uuid PRIMARY KEY, asset_id uuid NOT NULL, x integer NOT NULL, y integer NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1528_place VALUES        -- tiles
        ('7d0e4b52-1528-5b22-9c01-5a3711d00001', '7d0e4b52-1528-5a11-9c01-5a3711d00002', -36, -15),
        ('7d0e4b52-1528-5b22-9c01-5a3711d00002', '7d0e4b52-1528-5a11-9c01-5a3711d00003', -33, -10),
        ('7d0e4b52-1528-5b22-9c01-5a3711d00003', '7d0e4b52-1528-5a11-9c01-5a3711d00004', -39, -11),
        ('7d0e4b52-1528-5b22-9c01-5a3711d00004', bridge, -23, -8);

    -- The mill, the yard and the stream must be clear, of a thing's whole footprint.
    SELECT count(*) INTO bad FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL AND o.id <> range_
       AND floor(o.x / 32) - a.footprint_left <= -20 AND floor(o.x / 32) + a.footprint_right >= -41
       AND floor(o.y / 32) - a.footprint_top <= -4 AND floor(o.y / 32) + a.footprint_bottom >= -19;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1528: % other thing(s) stand on the site', bad;
    END IF;

    SELECT max(snapshot_gen) INTO object_gen FROM village_object;
    SELECT COALESCE(max(snapshot_gen), 0) INTO structure_gen FROM structure;

    CREATE TABLE llm1528_removed (what text NOT NULL, row_data jsonb NOT NULL);
    INSERT INTO llm1528_removed SELECT 'village_object', to_jsonb(o) FROM village_object o WHERE o.id = range_;
    INSERT INTO llm1528_removed SELECT 'structure', to_jsonb(s) FROM structure s WHERE s.id::text = range_::text;
    INSERT INTO llm1528_removed SELECT 'asset', to_jsonb(a) FROM asset a WHERE a.id = archery;
    INSERT INTO llm1528_removed SELECT 'asset_state', to_jsonb(s) FROM asset_state s WHERE s.asset_id = archery;

    -- snapshot_gen rides the newest, so the first checkpoint keeps the rows. An unnamed
    -- thing has an empty name, never NULL: the engine will not start on one.
    UPDATE village_object
       SET asset_id = mill, x = -27 * 32 + 16, y = -16 * 32 + 16, current_state = 'default', display_name = 'Sawmill',
           loiter_offset_x = -2, loiter_offset_y = 4, snapshot_gen = object_gen
     WHERE id = range_;
    UPDATE structure SET display_name = 'Sawmill', snapshot_gen = structure_gen WHERE id::text = range_::text;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'LLM-1528: the Archery Range has no structure row';
    END IF;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, entry_policy, snapshot_gen)
    SELECT id, x * 32 + 16, y * 32 + 16, 'home', 'default', '', asset_id, 'closed', object_gen FROM llm1528_place;
    DELETE FROM asset_state WHERE asset_id = archery;
    DELETE FROM asset WHERE id = archery;

    -- The ground.
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) <> (260, 204) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1528: the land is % by %, not one this knows', wide, high;
    END IF;
    CREATE TABLE llm1528_ground (x integer NOT NULL, y integer NOT NULL, was integer NOT NULL, now integer NOT NULL, PRIMARY KEY (x, y));
    -- (row, first tile, last tile, the ground now: 5 water, 1 bare earth)
    FOR tile IN SELECT r.y, x, r.ground FROM (VALUES
        (-19, -20, -20, 5), (-18, -22, -20, 5), (-17, -22, -20, 5), (-16, -22, -20, 5), (-15, -37, -29, 1), (-15, -23, -21, 5), (-14, -38, -29, 1),
        (-14, -24, -22, 5), (-13, -39, -25, 1), (-13, -24, -22, 5), (-12, -40, -29, 1), (-12, -27, -25, 1), (-12, -24, -22, 5), (-11, -40, -30, 1),
        (-11, -26, -25, 1), (-11, -24, -22, 5), (-10, -40, -31, 1), (-10, -26, -25, 1), (-10, -24, -22, 5), (-9, -40, -38, 1), (-9, -25, -25, 1),
        (-9, -24, -22, 5), (-8, -24, -22, 5), (-7, -24, -22, 5), (-6, -23, -21, 5), (-5, -23, -21, 5), (-4, -22, -20, 5), (-3, -22, -22, 5)
    ) r (y, first, last, ground), generate_series(r.first, r.last) x LOOP
        spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
        old := get_byte(land, spot);
        IF old NOT IN (1, 2, 3) THEN
            RAISE EXCEPTION 'LLM-1528: tile (%, %) is %, not bare earth or grass', tile.x, tile.y, old;
        END IF;
        INSERT INTO llm1528_ground VALUES (tile.x, tile.y, old, tile.ground);
        land := set_byte(land, spot, tile.ground);
    END LOOP;
    IF (SELECT count(*) FROM llm1528_ground) <> 125 THEN
        RAISE EXCEPTION 'LLM-1528: not 125 tiles of ground';
    END IF;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1528', updated_at = now() WHERE id = 1;

    -- Nobody is left in the stream, the mill or a stack: they step to the road before the
    -- yard. An actor's saved tile counts from world (0, 0).
    UPDATE actor a SET current_x = -30, current_y = -8
     WHERE a.inside_structure_id IS NULL
       AND (EXISTS (SELECT 1 FROM llm1528_ground g WHERE g.now = 5 AND g.x = floor(a.current_x) AND g.y = floor(a.current_y))
            OR (floor(a.current_x) BETWEEN -32 AND -22 AND floor(a.current_y) BETWEEN -18 AND -14)
            OR EXISTS (SELECT 1 FROM llm1528_place p WHERE p.asset_id <> bridge
                        AND floor(a.current_x) BETWEEN p.x - 2 AND p.x + 2 AND floor(a.current_y) BETWEEN p.y - 1 AND p.y));
END $$;

COMMIT;
