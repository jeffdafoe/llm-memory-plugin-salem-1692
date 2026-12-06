-- LLM-1246: Lewis's Workshop gets a building of its own.
--
-- The Workshop stood in a Tiny Swords cottage ("Red House (Small)",
-- b24c6666-…, which three homes still use). tools/structure-art/workshop.py
-- now paints our own: client/assets/structures/workshop.png, two 304x256
-- frames (default, lit) shown at render_scale 1. A one-storey wright's shop
-- of weathered vertical boards under a steep shingle roof, a pair of red-ochre
-- barn doors in the middle of the front, an open lean-to of planks on the east
-- end, and the trade in the yard: a grindstone, a cart wheel, a sawhorse, a
-- keg of nails. No chimney: the shop has no hearth. Jeff chose the look on
-- 2026-12-06 (the barn doors swing out, and stand open while Lewis is in;
-- the client holds them, building_doors.gd).
--
-- This creates the asset "Workshop" (6d5f8a2a-…) and points the Workshop's
-- one placement (019e0e3c-…; the structure keeps its id, so its keeper, its
-- business and wright tags stay linked) at it:
--   * Anchor: the middle of the shop's ground plan, frame px (142, 180). The
--     placement moves to its tile's centre (2608, 496), 3 px right and 6 up.
--   * Footprint L4 R4 T4 B1, measured from the art's solid pixels (the yard's
--     grindstone and sawhorse and the lean-to included); an obstacle. Door
--     tile (-1, 1), on the footprint's front row under the painted doors, so
--     the way in and out is from the south (sim.doorExitSide).
--   * Visitors wait at (-3, 2), south-west of the door and clear of its
--     corridor (-1, 2). The old placement had no pin.
--   * Lit state: night-active, its light (#FFB872, radius 150, flicker) a pair
--     40 px each side of (-26, -18): one at the window, one at the lantern by
--     the doors. Default: day-active. The old asset had no lit state.
--   * Debris slot: in front of the doors, for the storm heap.
-- The Dark Crate that stood at (2701, 502) is under the new lean-to: with the
-- Workshop there, it moves east, clear of the art, to (2768, 512), only from
-- where it stood. Without the Workshop the crate is not touched.
-- The placement converts only from where it stood with no pin; a rerun finds
-- it on the new art where this put it and changes nothing; anything else
-- (moved or re-pinned in the editor since) fails the migration rather than be
-- moved from a place nobody checked. The same holds for the crate.
--
-- Inside, the Workshop stops borrowing the small red house's home plan: its
-- own floor plan is in engine/sim/roomlayout/layouts.json and its room in
-- client/scripts/interior_rooms.gd, both keyed by its structure id.
--
-- The Red House (Small) asset stays in the catalog, in use by the homes. A
-- database without the Workshop placement (a fresh one) gets the asset and
-- nothing else. Everything is checked after it is written; any difference
-- fails the migration.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    shop_art CONSTANT uuid := '6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca';
    old_art  CONSTANT uuid := 'b24c6666-0830-481d-b502-be827f0c36c2';
    shop     CONSTANT uuid := '019e0e3c-56fb-71a2-96b3-0f0740b6077b';
    crate    CONSTANT uuid := '696d289a-9426-48c0-bca1-34a0f356ace9';
    bad integer;
BEGIN
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (shop_art, 'Workshop', 'structure', 'default', (142.0 / 304.0)::double precision, (180.0 / 256.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            4, 4, 4, 1, -1, 1,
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
     WHERE s.id = t.state_id AND s.asset_id = shop_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = shop_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state WHERE asset_id = shop_art AND state NOT IN ('default', 'lit');
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    VALUES (shop_art, 'default', 'res://assets/structures/workshop.png', 0, 0, 304, 256, 1, 0),
           (shop_art, 'lit', 'res://assets/structures/workshop.png', 304, 0, 304, 256, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = shop_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = shop_art;

    -- The lit state's light: a pair 40 px each side of (-26, -18), one at the
    -- window, one at the lantern by the doors.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = shop_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 150, 1, -26, -18, 0.1, 1500, 40
      FROM asset_state s WHERE s.asset_id = shop_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands in front of the doors.
    DELETE FROM asset_slot WHERE asset_id = shop_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 4, 42, shop_art);

    -- The placement, if this database has it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = shop) THEN
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = shop AND asset_id IN (old_art, shop_art)) THEN
            RAISE EXCEPTION 'LLM-1246: the Workshop placement stands in art other than the Red House (Small)';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = shop AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1246: the Workshop placement shows a state the new art has not got';
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = shop AND asset_id = old_art) THEN
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = shop
                            AND abs(x - 2605.25244140625) < 0.01 AND abs(y - 502.080535888672) < 0.01
                            AND loiter_offset_x IS NULL AND loiter_offset_y IS NULL) THEN
                RAISE EXCEPTION 'LLM-1246: the Workshop is not where it stood, with no pin, when the new art was measured against the village';
            END IF;
            UPDATE village_object
               SET asset_id = shop_art, x = 2608, y = 496, loiter_offset_x = -3, loiter_offset_y = 2
             WHERE id = shop;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = shop
                           AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (2608::double precision, 496::double precision, -3, 2)) THEN
            RAISE EXCEPTION 'LLM-1246: the Workshop stands in the new art but not where this put it';
        END IF;
        -- The crate under the new lean-to, only with the Workshop there and
        -- only if this database has it: moved only from where it stood, or
        -- already where this put it (a rerun).
        IF EXISTS (SELECT 1 FROM village_object WHERE id = crate) THEN
            IF EXISTS (SELECT 1 FROM village_object WHERE id = crate AND x = 2701 AND y = 502) THEN
                UPDATE village_object SET x = 2768, y = 512 WHERE id = crate;
            ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = crate AND x = 2768 AND y = 512) THEN
                RAISE EXCEPTION 'LLM-1246: the crate by the Workshop is neither where it stood nor where this put it';
            END IF;
        END IF;
    END IF;


    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = shop_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('Workshop', 'structure', 'default', (142.0 / 304.0)::double precision, (180.0 / 256.0)::double precision, true, 1, 4, 4, 4, 1, -1, 1);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1246: the Workshop asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = shop_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/structures/workshop.png', 0, 0, 304, 256, 1, 0::double precision),
                    ('lit', 'res://assets/structures/workshop.png', 304, 0, 304, 256, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = shop_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1246: the Workshop states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = shop_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = shop_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1246: the Workshop state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = shop_art AND s.state = 'lit' AND l.offset_x = -26 AND l.offset_y = -18 AND l.pair_offset_x = 40) <> 1
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = shop_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1246: the Workshop does not have exactly one light, the pair on its lit state';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = shop_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = shop_art AND slot_name = 'debris' AND offset_x = 4 AND offset_y = 42) THEN
        RAISE EXCEPTION 'LLM-1246: the Workshop has not exactly its debris slot at (4, 42)';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = shop
                AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (shop_art, 2608::double precision, 496::double precision, -3, 2)) THEN
        RAISE EXCEPTION 'LLM-1246: the Workshop placement did not move to the new art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = shop)
       AND EXISTS (SELECT 1 FROM village_object WHERE id = crate AND (x, y) IS DISTINCT FROM (2768::double precision, 512::double precision)) THEN
        RAISE EXCEPTION 'LLM-1246: the crate did not move clear of the Workshop';
    END IF;
END $$;

COMMIT;
