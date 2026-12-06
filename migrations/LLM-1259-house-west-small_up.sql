-- LLM-1259: the small homes get a period house of their own, House West (Small).
--
-- Two homes stood in the Tiny Swords "Red House (Tiny)" (ab251803-…): the
-- Colby Residence and the Warren Residence. tools/structure-art/house.py now
-- paints our own: client/assets/structures/house_west_small.png, two 240x232
-- frames (default, lit) shown at render_scale 1. A one-room hall house of the
-- 1690s, one storey and a loft: weathered clapboard under a steep shingle
-- roof, its long south wall to the village with a casement at each end, the
-- plank door in the west gable end, a fieldstone chimney by the ridge at the
-- east end, split wood stacked against the south wall. Seen nearly straight
-- on, turned a little so the west end and its door show. The asset is named
-- for the way its door points, as each house type keeps its own, and for its
-- size: one room and a loft, for a couple; a large house for the same door
-- side would be another asset (Jeff, 2026-12-06). One look for both homes
-- for now.
--
-- This creates the asset "House West (Small)" (247ac978-…) and points both
-- placements at it (each structure keeps its id, so its residents and its
-- room stay linked; the room plan home_red_tiny is the type plan of both
-- assets, engine/sim/roomlayout/layouts.json):
--   * Anchor: the middle of the house's ground plan, frame px (146, 168). Each
--     placement moves to the centre of the tile it stood on: the Colby
--     Residence (1613.68, -1551.52) to (1616, -1552), the Warren Residence
--     (426.86, -2074.95) to (432, -2064).
--   * Footprint L2 R2 T4 B1, measured from the art's solid pixels; an obstacle.
--     Door tile (-2, 0), on the footprint's west column beside the painted
--     door, so the way in and out is from the west (sim.doorExitSide). The old
--     art had its door at the back, (0, -8).
--   * Visitors wait at (-3, 1), south-west of the door and clear of its
--     corridor (-3, 0), on the worn path. The old placements had no pin.
--   * Lit state: night-active, its light (#FFB872, radius 100, flicker) a pair
--     17 px each side of (6, -24), one at each casement. Default: day-active.
--     The old asset had no lit state.
--   * Debris slot: in the yard before the south wall, for the storm heap.
-- Nothing else stands within the new art at either home, so no prop moves.
-- Residents inside a home are stored on its door tile: those on the old one,
-- (0, -8), outside the new footprint, step onto the new one, (-2, 0); anyone
-- inside left outside the new footprint fails the migration.
-- Each placement converts only from exactly where it stood, in its default
-- state with no pin, so the down can put it back exactly; a rerun finds
-- it on the new art where this put it and leaves the placement as it is;
-- anything else (moved or re-pinned in the editor since) fails the migration
-- rather than be moved from a place nobody checked.
-- The catalog rows are authored, as for the Inn (LLM-1241) and the Workshop
-- (LLM-1246): a rerun writes the asset row, its two states, their tags and
-- light, and its debris slot back as authored, replaces any other slot and
-- removes any state outside default and lit.
--
-- The Red House (Tiny) asset stays in the catalog, unused. A database without
-- the placements (a fresh one) gets the asset and nothing else. Everything is
-- checked after it is written; any difference fails the migration.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art   CONSTANT uuid := '247ac978-d75a-44c9-8287-4aa6c0840d8d';
    old_art     CONSTANT uuid := 'ab251803-5fda-41da-b7fc-8c16cb2d83ce';
    home record;
    bad integer;
BEGIN
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (house_art, 'House West (Small)', 'structure', 'default', (146.0 / 240.0)::double precision, (168.0 / 232.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            2, 2, 4, 1, -2, 0,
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
     WHERE s.id = t.state_id AND s.asset_id = house_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = house_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state WHERE asset_id = house_art AND state NOT IN ('default', 'lit');
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    VALUES (house_art, 'default', 'res://assets/structures/house_west_small.png', 0, 0, 240, 232, 1, 0),
           (house_art, 'lit', 'res://assets/structures/house_west_small.png', 240, 0, 240, 232, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = house_art;

    -- The lit state's light: a pair 17 px each side of (6, -24), one at each
    -- casement.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = house_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 100, 1, 6, -24, 0.1, 1500, 17
      FROM asset_state s WHERE s.asset_id = house_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands in the yard before the south wall.
    DELETE FROM asset_slot WHERE asset_id = house_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 10, 26, house_art);

    -- The placements, each if this database has it: where it stood on the old
    -- art, and the tile centre it moves to; then, in actor tiles (the engine's
    -- padded grid, world tile + (60, 112)), its anchor tile, the old door tile
    -- (0, -8) and the new one (-2, 0).
    FOR home IN
        SELECT * FROM (VALUES
            ('019d9dd2-846d-7648-90ed-0744921c130f'::uuid, 'Colby Residence', 1613.68188476562::double precision, -1551.52282714844::double precision,
             1616::double precision, -1552::double precision, 110, 63, 110::double precision, 55::double precision, 108::double precision, 63::double precision),
            ('019d9dd1-b776-7869-a6ff-d319f72d2278'::uuid, 'Warren Residence', 426.861694335938::double precision, -2074.95385742188::double precision,
             432::double precision, -2064::double precision, 73, 47, 73::double precision, 39::double precision, 71::double precision, 47::double precision)
        ) AS h (id, label, old_x, old_y, new_x, new_y, tile_x, tile_y, old_door_x, old_door_y, new_door_x, new_door_y)
    LOOP
        CONTINUE WHEN NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id);
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id IN (old_art, house_art)) THEN
            RAISE EXCEPTION 'LLM-1259: the % placement stands in art other than the Red House (Tiny)', home.label;
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1259: the % placement shows a state the new art has not got', home.label;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id = old_art) THEN
            -- Exactly where it stood, in the old art's one state, so the down
            -- puts back exactly what this took.
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                            AND x = home.old_x AND y = home.old_y AND current_state = 'default'
                            AND loiter_offset_x IS NULL AND loiter_offset_y IS NULL) THEN
                RAISE EXCEPTION 'LLM-1259: the % is not where it stood, in its default state with no pin, when the new art was measured against the village', home.label;
            END IF;
            UPDATE village_object
               SET asset_id = house_art, x = home.new_x, y = home.new_y, loiter_offset_x = -3, loiter_offset_y = 1
             WHERE id = home.id;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                           AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (home.new_x, home.new_y, -3, 1)) THEN
            RAISE EXCEPTION 'LLM-1259: the % stands in the new art but not where this put it', home.label;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                    AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (house_art, home.new_x, home.new_y, -3, 1)) THEN
            RAISE EXCEPTION 'LLM-1259: the % placement did not move to the new art', home.label;
        END IF;
        -- Whoever is inside stands on the door tile; the old one, at the back,
        -- is outside the new footprint, and the engine places an actor by
        -- tile (structureContainingTile). Step them onto the new door tile.
        UPDATE actor SET current_x = home.new_door_x, current_y = home.new_door_y
         WHERE inside_structure_id = home.id::text AND current_x = home.old_door_x AND current_y = home.old_door_y;
        IF EXISTS (SELECT 1 FROM actor WHERE inside_structure_id = home.id::text
                    AND NOT (floor(current_x) BETWEEN home.tile_x - 2 AND home.tile_x + 2
                             AND floor(current_y) BETWEEN home.tile_y - 4 AND home.tile_y + 1)) THEN
            RAISE EXCEPTION 'LLM-1259: someone inside the % stands outside the new art''s footprint', home.label;
        END IF;
    END LOOP;


    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = house_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('House West (Small)', 'structure', 'default', (146.0 / 240.0)::double precision, (168.0 / 232.0)::double precision, true, 1, 2, 2, 4, 1, -2, 0);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1259: the House West (Small) asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = house_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/structures/house_west_small.png', 0, 0, 240, 232, 1, 0::double precision),
                    ('lit', 'res://assets/structures/house_west_small.png', 240, 0, 240, 232, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1259: the House West (Small) states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = house_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1259: the House West (Small) state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = house_art AND s.state = 'lit' AND l.offset_x = 6 AND l.offset_y = -24 AND l.pair_offset_x = 17) <> 1
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = house_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1259: House West (Small) does not have exactly one light, the pair on its lit state';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = house_art AND slot_name = 'debris' AND offset_x = 10 AND offset_y = 26) THEN
        RAISE EXCEPTION 'LLM-1259: House West (Small) has not exactly its debris slot at (10, 26)';
    END IF;
END $$;

COMMIT;
