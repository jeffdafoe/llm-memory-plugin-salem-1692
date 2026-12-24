-- LLM-1561: a cider mill where the Mansion stood.
--
-- Jeff (2026-12-24): the empty Mansion, the Tiny Swords Blue Barracks and bought art,
-- becomes a cider mill. This is the building and its yard; the goods and the people
-- come in their own migrations.
--
-- THE CATALOG, on every database, our own art made by
-- tools/structure-art/cider_mill.py (its --check compares the numbers here with the
-- art): the Cider Mill, an open barn, so whoever is inside is seen at the bay
-- (visible_when_inside, as the Bloomery); and three things of its yard, the Cider
-- Press, the Cider Grinder and the Apple Heap. They are things of their own, not a
-- part of the barn's picture: people pass before and behind them, and the client
-- plays the press and the grinder (cider_work.gd). The heap has a state for how many
-- apples lie on it. The three have no display_name on purpose: a named thing is a
-- place to the villagers.
--
-- THE PLACE, only where the Mansion stands.
--   * The Mansion's placement keeps its id, so what points at the place still does,
--     and becomes the Cider Mill at the centre of tile (72, 2). Its door, the open bay,
--     is at (-1, 1) of that; visitors wait at (3, 3), in the yard.
--   * The press stands before the bay at tile (73, 3), the grinder at (79, 5), the heap
--     at (69, 4). The street from the bridge, rows 5 and 6, stays free.
--
-- THE GROUND: 50 tiles beside the street become cobbles (terrain 4), the yard. The
-- old ground is kept in llm1561_ground. Tiles are counted from world (0, 0), and their
-- place in the grid is worked out from its size: 220x180 has (0, 0) at tile (60, 112),
-- 260x204 at (100, 136).
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. An older
-- engine and client run with it too: the mill then stands still. Convergent: a rerun
-- writes the catalog back as authored and leaves the place alone.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

-- The column of LLM-1572, which a new install runs after this file.
ALTER TABLE asset ADD COLUMN IF NOT EXISTS category_group character varying(30)
    CONSTRAINT asset_category_group_slug CHECK (category_group ~ '^[a-z0-9]+(-[a-z0-9]+)*$');

DO $$
DECLARE
    mansion  CONSTANT uuid := '019d98b1-5e4d-73fa-9fd3-21b119c37965';
    barracks CONSTANT uuid := '1bcf0dbe-72e8-4b7a-8a0d-6b90d68f816e';
    mill     CONSTANT uuid := '2e739404-6b32-573a-b431-b9bc4314ca06';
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
    CREATE TEMP TABLE llm1561_asset (id uuid PRIMARY KEY, name text UNIQUE, category text, anchor_px integer, anchor_py integer, w integer, h integer,
                                     f_left integer, f_right integer, f_top integer, f_bottom integer, door_x integer, door_y integer,
                                     open_front boolean, first_state text) ON COMMIT DROP;
    INSERT INTO llm1561_asset VALUES
        ('2e739404-6b32-573a-b431-b9bc4314ca06', 'Cider Mill', 'structure', 149, 228, 332, 244, 4, 4, 5, 0, -1, 1, true, 'default'),
        ('5a5b85b4-1303-5925-a48a-4cff52b5f264', 'Cider Press', 'cider-mill', 90, 93, 179, 121, 1, 1, 0, 0, NULL, NULL, false, 'default'),
        ('616534d9-2b36-59e3-ba01-8665d098de0c', 'Cider Grinder', 'cider-mill', 95, 86, 190, 145, 1, 1, 0, 0, NULL, NULL, false, 'default'),
        ('4a10a8f7-bc02-5dba-ae9f-2c4a814f5fa5', 'Apple Heap', 'cider-mill', 42, 44, 92, 58, 1, 1, 0, 0, NULL, NULL, false, 'empty');
    CREATE TEMP TABLE llm1561_state (name text, state text, sheet text, x integer, tag text, PRIMARY KEY (name, state)) ON COMMIT DROP;
    INSERT INTO llm1561_state VALUES
        ('Cider Mill', 'default', 'cider-mill', 0, 'day-active'), ('Cider Mill', 'lit', 'cider-mill', 332, 'night-active'),
        ('Cider Press', 'default', 'cider-press', 0, NULL), ('Cider Grinder', 'default', 'cider-grinder', 0, NULL),
        ('Apple Heap', 'full', 'cider-heap', 0, NULL), ('Apple Heap', 'half', 'cider-heap', 92, NULL),
        ('Apple Heap', 'low', 'cider-heap', 184, NULL), ('Apple Heap', 'empty', 'cider-heap', 276, NULL);

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT id, name, category, first_state, anchor_px::double precision / w, anchor_py::double precision / h, 'objects', NULL, false, NULL,
           NULL, 'random_per_object', 0, true, false, 10,
           f_left, f_right, f_top, f_bottom, door_x, door_y,
           open_front, NULL, NULL, 1, false, 1
      FROM llm1561_asset
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
           anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle,
           footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
           footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom,
           door_offset_x = EXCLUDED.door_offset_x, door_offset_y = EXCLUDED.door_offset_y,
           visible_when_inside = EXCLUDED.visible_when_inside, render_scale = EXCLUDED.render_scale;
    -- The press, the grinder and the heap are under SCENES in the editor.
    UPDATE asset SET category_group = 'scenes'
     WHERE id IN (SELECT id FROM llm1561_asset WHERE category = 'cider-mill') AND category_group IS NULL;
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT a.id, s.state, 'res://assets/structures/' || s.sheet || '.png', s.x, 0, a.w, a.h, 1, 0
      FROM llm1561_state s JOIN llm1561_asset a ON a.name = s.name
     ORDER BY a.name, s.x
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    -- Day and night: the day/night switch flips the barn's two looks (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s, llm1561_asset a WHERE s.id = t.state_id AND s.asset_id = a.id;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, d.tag FROM asset_state s JOIN llm1561_asset a ON a.id = s.asset_id JOIN llm1561_state d ON d.name = a.name AND d.state = s.state
     WHERE d.tag IS NOT NULL;
    -- The lantern in the bay.
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 130, 1, 5, -60, 0.1, 1500, 0 FROM asset_state s WHERE s.asset_id = mill AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy, offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms, pair_offset_x = EXCLUDED.pair_offset_x;

    SELECT count(*) INTO bad FROM asset_state s JOIN llm1561_asset a ON a.id = s.asset_id;
    IF bad <> 8 THEN
        RAISE EXCEPTION 'LLM-1561: % states on the new assets, want 8', bad;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mansion AND asset_id <> mill) THEN
        RETURN;     -- a village without the Mansion, or a rerun: the catalog is all
    END IF;

    -- The Mansion as it was when this was written.
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mansion AND asset_id = barracks AND floor(x / 32) = 72 AND floor(y / 32) = 2
                    AND COALESCE(owner_actor_id, '') = '' AND cardinality(tags) = 0) THEN
        RAISE EXCEPTION 'LLM-1561: the Mansion is not where it stood, not in the Blue Barracks, or somebody''s';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = barracks AND id <> mansion)
       OR EXISTS (SELECT 1 FROM asset_refresh_default WHERE asset_id = barracks)
       OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = barracks)
       OR (SELECT count(*) FROM asset_state WHERE asset_id = barracks) <> 1
       OR EXISTS (SELECT 1 FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = barracks)
       OR EXISTS (SELECT 1 FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = barracks) THEN
        RAISE EXCEPTION 'LLM-1561: the Blue Barracks has more on it than one state and one placement';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE attached_to = mansion)
       OR EXISTS (SELECT 1 FROM structure_room WHERE structure_id::text = mansion::text)
       OR EXISTS (SELECT 1 FROM actor WHERE mansion::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
        RAISE EXCEPTION 'LLM-1561: something is attached to the Mansion, or someone lives, works or is in it';
    END IF;

    CREATE TEMP TABLE llm1561_place (id uuid PRIMARY KEY, name text, x double precision, y double precision) ON COMMIT DROP;
    INSERT INTO llm1561_place VALUES
        ('315091ed-275c-5fe1-9fe5-9b015b35efa6', 'Cider Press', 2352, 112),
        ('c94b6517-c8a1-52c9-8f70-0a21a8a9e5d7', 'Cider Grinder', 2544, 176),
        ('3e3d1586-d0e1-5840-bc8a-094b3f185355', 'Apple Heap', 2224, 144);

    -- The barn, its yard and the way round the grinder must be clear, of a thing's
    -- whole footprint.
    SELECT count(*) INTO bad FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL AND o.id <> mansion
       AND floor(o.x / 32) - a.footprint_left <= 82 AND floor(o.x / 32) + a.footprint_right >= 67
       AND floor(o.y / 32) - a.footprint_top <= 7 AND floor(o.y / 32) + a.footprint_bottom >= -3;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1561: % other thing(s) stand on the site', bad;
    END IF;

    SELECT max(snapshot_gen) INTO object_gen FROM village_object;
    SELECT COALESCE(max(snapshot_gen), 0) INTO structure_gen FROM structure;

    CREATE TABLE llm1561_removed (what text NOT NULL, row_data jsonb NOT NULL);
    INSERT INTO llm1561_removed SELECT 'village_object', to_jsonb(o) FROM village_object o WHERE o.id = mansion;
    INSERT INTO llm1561_removed SELECT 'structure', to_jsonb(s) FROM structure s WHERE s.id::text = mansion::text;
    INSERT INTO llm1561_removed SELECT 'asset', to_jsonb(a) FROM asset a WHERE a.id = barracks;
    INSERT INTO llm1561_removed SELECT 'asset_state', to_jsonb(s) FROM asset_state s WHERE s.asset_id = barracks;

    -- snapshot_gen rides the newest, so the first checkpoint keeps the rows. An unnamed
    -- thing has an empty name, never NULL: the engine will not start on one.
    UPDATE village_object
       SET asset_id = mill, x = 2320, y = 80, current_state = 'default', display_name = 'Cider Mill', loiter_offset_x = 3, loiter_offset_y = 3, snapshot_gen = object_gen
     WHERE id = mansion;
    UPDATE structure SET display_name = 'Cider Mill', snapshot_gen = structure_gen WHERE id::text = mansion::text;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'LLM-1561: the Mansion has no structure row';
    END IF;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, entry_policy, snapshot_gen)
    SELECT p.id, p.x, p.y, 'home', a.first_state, '', a.id, 'closed', object_gen
      FROM llm1561_place p JOIN llm1561_asset a ON a.name = p.name;
    DELETE FROM asset_state WHERE asset_id = barracks;
    DELETE FROM asset WHERE id = barracks;

    -- The ground.
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1561: the land is % by %, not one this knows', wide, high;
    END IF;
    CREATE TABLE llm1561_ground (x integer NOT NULL, y integer NOT NULL, was integer NOT NULL, PRIMARY KEY (x, y));
    FOR tile IN SELECT r.y, x FROM (VALUES      -- (row, first tile, last tile)
        (3, 67, 70),
        (3, 74, 81),
        (4, 65, 67),
        (4, 74, 82),
        (5, 74, 83),
        (6, 74, 83),
        (7, 77, 82)
    ) r (y, first, last), generate_series(r.first, r.last) x LOOP
        spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
        old := get_byte(land, spot);
        IF old NOT IN (1, 2, 3) THEN
            RAISE EXCEPTION 'LLM-1561: tile (%, %) is %, not bare earth or grass', tile.x, tile.y, old;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object o JOIN asset a ON a.id = o.asset_id
                    WHERE o.attached_to IS NULL AND o.id <> mansion AND o.id NOT IN (SELECT id FROM llm1561_place)
                      AND tile.x BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
                      AND tile.y BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom) THEN
            RAISE EXCEPTION 'LLM-1561: another thing stands on the yard''s tile (%, %)', tile.x, tile.y;
        END IF;
        INSERT INTO llm1561_ground VALUES (tile.x, tile.y, old);
        land := set_byte(land, spot, 4);
    END LOOP;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1561', updated_at = now() WHERE id = 1;

    -- Nobody is left in the press, the grinder or the heap: they step to the street, two
    -- rows south at the most. An actor's saved tile counts from world (0, 0).
    UPDATE actor a SET current_y = 6
     WHERE a.inside_structure_id IS NULL
       AND ((floor(a.current_x) BETWEEN 72 AND 74 AND floor(a.current_y) = 3) OR (floor(a.current_x) BETWEEN 78 AND 80 AND floor(a.current_y) = 5)
            OR (floor(a.current_x) BETWEEN 68 AND 70 AND floor(a.current_y) = 4));
END $$;

COMMIT;
