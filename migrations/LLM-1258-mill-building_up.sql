-- LLM-1258: Joseph's Mill gets a building of its own, on a mill race.
--
-- The Mill stood in a Tiny Swords tower ("Yellow Tower", 50d047fe-…) on the
-- grass east of the river. tools/structure-art/mill.py now paints our own:
-- client/assets/structures/mill.png, two 312x312 frames (default, lit) shown
-- at render_scale 1. A grist mill of the later 1600s: two storeys and a loft,
-- the west end fieldstone up to the upper floor over the race, the rest
-- framed and clapboarded under a steep shingle roof; a lucam over the pair
-- of doors, an ox cart of grain and sacks of meal in the yard. Its undershot
-- water wheel stands in the race against the west end; the building's own
-- frames have no wheel in them: the client draws it always
-- (building_doors.gd, mill-wheel.png), turning while Joseph is in and barely
-- moving while he is out, the sluice gate shut but leaking. Jeff chose the
-- design, the race and the wheel's paces on 2026-12-06.
--
-- This creates the asset "Mill" (1d3b6a52-…) and points the Mill's one
-- placement (b6f5fdfb-…; the structure keeps its id, so Joseph's work place,
-- its business and wholesaler tags stay linked) at it:
--   * Anchor: the middle of the mill's ground plan, frame px (158, 239).
--   * The placement moves to the centre of tile (151, 47), world
--     (2928, -2064), a tile west of where the tower stood.
--   * Footprint L4 R4 T7 B1, measured from the art's solid pixels (the race
--     lining, the cart and the roof included); an obstacle. Door tile (1, 1),
--     on the footprint's front row under the painted doors, so the way in
--     and out is from the south (sim.doorExitSide). The people inside go to
--     the new door tile at boot (LLM-1244).
--   * Visitors wait at (3, 2), east of the door and clear of its corridor
--     (1, 2). The old placement's pin was (0, 2).
--   * Lit state: night-active, its light (#FFB872, radius 160, flicker) a
--     pair 27 px each side of (40, -26): one at the lower casement west of
--     the doors, one at the lantern east of them. Default: day-active. The
--     old asset had no lit state.
--   * Debris slot: in front of the doors, for the storm heap.
--
-- The race: 33 tiles of the terrain grid (village_terrain, row-major, 200
-- wide) become shallow water, from the lake south past the mill's west end
-- and west into the river, so the wheel stands in water; each only from the
-- ground it was (listed below), or already water on a rerun; anything else,
-- no terrain grid, or a grid not 200 x 180, fails the migration. The strip of bank between the race and the river is
-- cut off on foot (water is not walked); nothing stands on it. The torch
-- that stood in the race's way at (2839.94, -2036.32) moves to the mill's
-- front west corner, (2928, -2000), only from where it stood.
--
-- The placement converts only from where it stood with its pin; a rerun
-- finds it on the new art where this put it and changes nothing; anything
-- else (moved or re-pinned in the editor since) fails the migration rather
-- than be moved from a place nobody checked. The race and the torch change
-- only with the Mill there.
--
-- Inside, the Mill has a room for the first time: its floor plan is in
-- engine/sim/roomlayout/layouts.json and its room in
-- client/scripts/interior_rooms.gd, both keyed by its structure id.
--
-- The Yellow Tower asset stays in the catalog. A database without the Mill
-- placement (a fresh one) gets the asset and nothing else. Everything is
-- checked after it is written; any difference fails the migration.
--
-- ENGINE-OWNED data (the catalog, village_object, village_terrain), read at
-- boot; deploy.sh runs stop -> migrate -> start. Convergent: a rerun ends in
-- the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    mill_art CONSTANT uuid := '1d3b6a52-6f0e-4c58-9a4e-5b8c1e7f2a61';
    old_art  CONSTANT uuid := '50d047fe-6e0e-4969-85a1-ea8158a3f2d8';
    mill     CONSTANT uuid := 'b6f5fdfb-ca48-492d-978e-55239b8e53a1';
    torch    CONSTANT uuid := '81807497-c868-4edd-a692-35d0f3b355e7';
    shallow  CONSTANT integer := 5;
    tiles    integer[][] := ARRAY[
        [8348, 3],  -- tile (148, 41)
        [8548, 2],  -- tile (148, 42)
        [8747, 2],  -- tile (147, 43)
        [8748, 3],  -- tile (148, 43)
        [8947, 2],  -- tile (147, 44)
        [8948, 3],  -- tile (148, 44)
        [9147, 3],  -- tile (147, 45)
        [9148, 2],  -- tile (148, 45)
        [9347, 3],  -- tile (147, 46)
        [9348, 2],  -- tile (148, 46)
        [9547, 3],  -- tile (147, 47)
        [9548, 3],  -- tile (148, 47)
        [9549, 3],  -- tile (149, 47)
        [9747, 3],  -- tile (147, 48)
        [9748, 3],  -- tile (148, 48)
        [9749, 3],  -- tile (149, 48)
        [9750, 3],  -- tile (150, 48)
        [9943, 3],  -- tile (143, 49)
        [9944, 3],  -- tile (144, 49)
        [9945, 3],  -- tile (145, 49)
        [9946, 3],  -- tile (146, 49)
        [9947, 2],  -- tile (147, 49)
        [9948, 3],  -- tile (148, 49)
        [9949, 3],  -- tile (149, 49)
        [9950, 3],  -- tile (150, 49)
        [10142, 2],  -- tile (142, 50)
        [10143, 3],  -- tile (143, 50)
        [10144, 3],  -- tile (144, 50)
        [10145, 3],  -- tile (145, 50)
        [10146, 3],  -- tile (146, 50)
        [10147, 3],  -- tile (147, 50)
        [10148, 3],  -- tile (148, 50)
        [10149, 3]  -- tile (149, 50)
    ];
    grid bytea;
    gw integer;
    gh integer;
    fresh boolean := false;      -- the Mill converted by this run, not a rerun
    i integer;
    b integer;
    bad integer;
BEGIN
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (mill_art, 'Mill', 'structure', 'default', (158.0 / 312.0)::double precision, (239.0 / 312.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            4, 4, 7, 1, 1, 1,
            false, NULL, NULL, 1, false, 1)
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
           anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, layer = EXCLUDED.layer,
           pack_id = EXCLUDED.pack_id, interior = EXCLUDED.interior, fits_slot = EXCLUDED.fits_slot,
           source_file = EXCLUDED.source_file, rotation_algo = EXCLUDED.rotation_algo,
           transition_spread_seconds = EXCLUDED.transition_spread_seconds, is_obstacle = EXCLUDED.is_obstacle,
           is_passage = EXCLUDED.is_passage, z_index = EXCLUDED.z_index,
           footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
           footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom,
           door_offset_x = EXCLUDED.door_offset_x, door_offset_y = EXCLUDED.door_offset_y,
           visible_when_inside = EXCLUDED.visible_when_inside, stand_offset_x = EXCLUDED.stand_offset_x,
           stand_offset_y = EXCLUDED.stand_offset_y, occupied_min_count = EXCLUDED.occupied_min_count,
           occupied_night_only = EXCLUDED.occupied_night_only, render_scale = EXCLUDED.render_scale;

    -- The two states, and no others.
    DELETE FROM asset_state_tag t USING asset_state s
     WHERE s.id = t.state_id AND s.asset_id = mill_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = mill_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state WHERE asset_id = mill_art AND state NOT IN ('default', 'lit');
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    VALUES (mill_art, 'default', 'res://assets/structures/mill.png', 0, 0, 312, 312, 1, 0),
           (mill_art, 'lit', 'res://assets/structures/mill.png', 312, 0, 312, 312, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = mill_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = mill_art;

    -- The lit state's light: a pair 27 px each side of (40, -26), one at the
    -- casement west of the doors, one at the lantern east of them.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = mill_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 160, 1, 40, -26, 0.1, 1500, 27
      FROM asset_state s WHERE s.asset_id = mill_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands in front of the doors.
    DELETE FROM asset_slot WHERE asset_id = mill_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 52, 40, mill_art);

    -- The placement, if this database has it, and with it the torch and the
    -- race.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = mill) THEN
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mill AND asset_id IN (old_art, mill_art)) THEN
            RAISE EXCEPTION 'LLM-1258: the Mill placement stands in art other than the Yellow Tower';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mill AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1258: the Mill placement shows a state the new art has not got';
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = mill AND asset_id = old_art) THEN
            fresh := true;
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mill
                            AND abs(x - 2968.2734375) < 0.01 AND abs(y - -2048.52978515625) < 0.01
                            AND (loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (0, 2)) THEN
                RAISE EXCEPTION 'LLM-1258: the Mill is not where it stood, with its pin, when the new art was measured against the village';
            END IF;
            UPDATE village_object
               SET asset_id = mill_art, x = 2928, y = -2064, loiter_offset_x = 3, loiter_offset_y = 2
             WHERE id = mill;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mill
                           AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (2928::double precision, -2064::double precision, 3, 2)) THEN
            RAISE EXCEPTION 'LLM-1258: the Mill stands in the new art but not where this put it';
        END IF;

        -- The torch out of the race's way, only from where it stood, or
        -- already where this put it.
        IF EXISTS (SELECT 1 FROM village_object WHERE id = torch) THEN
            IF EXISTS (SELECT 1 FROM village_object WHERE id = torch AND abs(x - 2839.93994140625) < 0.01 AND abs(y - -2036.3212890625) < 0.01) THEN
                UPDATE village_object SET x = 2928, y = -2000 WHERE id = torch;
            ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = torch AND x = 2928 AND y = -2000) THEN
                RAISE EXCEPTION 'LLM-1258: the torch by the Mill is neither where it stood nor where this put it';
            END IF;
        END IF;

        -- The race in the terrain grid: each tile from the ground it was to
        -- shallow water. A rerun also finds it already water; the first
        -- conversion requires every tile's own ground, so the down's restore
        -- puts back only what this changed. The grid must be the 200 x 180
        -- row-major one the tile indexes are into.
        SELECT width, height, data INTO gw, gh, grid FROM village_terrain WHERE id = 1 FOR UPDATE;
        IF grid IS NULL THEN
            RAISE EXCEPTION 'LLM-1258: there is no terrain grid to dig the race in';
        END IF;
        IF (gw, gh, length(grid)) IS DISTINCT FROM (200, 180, 200 * 180) THEN
            RAISE EXCEPTION 'LLM-1258: the terrain grid is % x % (% bytes), not 200 x 180', gw, gh, length(grid);
        END IF;
        FOR i IN 1 .. array_length(tiles, 1) LOOP
            b := get_byte(grid, tiles[i][1]);
            IF b = tiles[i][2] THEN
                grid := set_byte(grid, tiles[i][1], shallow);
            ELSIF fresh OR b <> shallow THEN
                RAISE EXCEPTION 'LLM-1258: race tile % is terrain %, not the ground it was (%)%', tiles[i][1], b, tiles[i][2],
                    CASE WHEN fresh THEN '' ELSE ' nor water' END;
            END IF;
        END LOOP;
        UPDATE village_terrain SET data = grid, updated_by = 'LLM-1258', updated_at = now() WHERE id = 1 AND data IS DISTINCT FROM grid;
    END IF;

    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = mill_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('Mill', 'structure', 'default', (158.0 / 312.0)::double precision, (239.0 / 312.0)::double precision, true, 1, 4, 4, 7, 1, 1, 1);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1258: the Mill asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = mill_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/structures/mill.png', 0, 0, 312, 312, 1, 0::double precision),
                    ('lit', 'res://assets/structures/mill.png', 312, 0, 312, 312, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = mill_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1258: the Mill states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = mill_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = mill_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1258: the Mill state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = mill_art AND s.state = 'lit' AND l.offset_x = 40 AND l.offset_y = -26 AND l.pair_offset_x = 27) <> 1
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = mill_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1258: the Mill does not have exactly one light, the pair on its lit state';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = mill_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = mill_art AND slot_name = 'debris' AND offset_x = 52 AND offset_y = 40) THEN
        RAISE EXCEPTION 'LLM-1258: the Mill has not exactly its debris slot at (52, 40)';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = mill
                AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (mill_art, 2928::double precision, -2064::double precision, 3, 2)) THEN
        RAISE EXCEPTION 'LLM-1258: the Mill placement did not move to the new art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = mill)
       AND EXISTS (SELECT 1 FROM village_object WHERE id = torch AND (x, y) IS DISTINCT FROM (2928::double precision, -2000::double precision)) THEN
        RAISE EXCEPTION 'LLM-1258: the torch did not move out of the race';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = mill) THEN
        SELECT data INTO grid FROM village_terrain WHERE id = 1;
        FOR i IN 1 .. array_length(tiles, 1) LOOP
            IF get_byte(grid, tiles[i][1]) <> shallow THEN
                RAISE EXCEPTION 'LLM-1258: race tile % is not water', tiles[i][1];
            END IF;
        END LOOP;
    END IF;
END $$;

COMMIT;
