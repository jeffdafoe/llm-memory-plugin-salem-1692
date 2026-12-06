-- LLM-1241: the Inn gets a building of its own.
--
-- The Inn stood in a Tiny Swords cottage ("Blue House (Medium)",
-- f02d52a7-…). tools/structure-art/inn.py now paints our own: client/assets/
-- structures/inn.png, two 352x400 frames (default, lit) shown at render_scale 1.
-- A two-storey New England saltbox of weathered clapboard, three bays, the
-- roof carried down over a lean-to at the back, the door in the middle of the
-- front with a horseshoe over it, the bed sign on a post east of the door, the
-- chimney at the east end over the hearth. Jeff chose the look on 2026-12-06
-- (saltbox, the door in the middle to match the common room, a horseshoe, a
-- bed on the sign, three bays rather than five because the Inn's common room
-- is under half the Tavern's).
--
-- This creates the asset "Inn" (cc041321-…) and points the Inn's one placement
-- (019d98af-…; the structure keeps its id, so its keeper, rooms, hearth and
-- mending stay linked) at it:
--   * Anchor: the middle of the house's ground plan, frame px (180, 314).
--     The placement moves to its tile's centre (2288, 592), 10 px right and
--     11 up.
--   * Footprint L3 R3 T7 B1, measured from the art's solid pixels; an
--     obstacle. Door tile (-1, 1), on the footprint's front row under the
--     painted door, so the way in and out is from the south (sim.doorExitSide),
--     where the common room has its street door.
--   * Visitors wait at (-3, 2), south-west of the door and clear of its
--     corridor (-1, 2); the old (-2, 1) is inside the new footprint.
--   * Lit state: night-active, its light (#FFB872, radius 150, flicker) a pair
--     30 px each side of (-24, -30): one at the lantern by the door, one at
--     the east windows. Default: day-active. The old asset had no lit state.
--   * Debris slot: in front of the door's right, for the storm heap.
-- Nothing else stands where the new building stands (checked against the live
-- village, 2026-12-06), so no prop moves. The placement converts only from
-- where it stood with its old pin; a rerun finds it on the new art where this
-- put it and changes nothing; anything else (moved or re-pinned in the editor
-- since) fails the migration rather than be moved from a place nobody checked.
--
-- The Blue House (Medium) asset stays in the catalog, unused. A database
-- without the Inn placement (a fresh one) gets the asset and nothing else.
-- Everything is checked after it is written; any difference fails the
-- migration.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    inn_art CONSTANT uuid := 'cc041321-f924-4204-ad41-0e6688cafb0e';
    old_art CONSTANT uuid := 'f02d52a7-ac65-4db6-a52a-fec5cdd6385e';
    inn     CONSTANT uuid := '019d98af-ac9b-7833-8e03-5a7015bb5b0c';
    bad integer;
BEGIN
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (inn_art, 'Inn', 'structure', 'default', (180.0 / 352.0)::double precision, (314.0 / 400.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            3, 3, 7, 1, -1, 1,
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
     WHERE s.id = t.state_id AND s.asset_id = inn_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = inn_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state WHERE asset_id = inn_art AND state NOT IN ('default', 'lit');
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    VALUES (inn_art, 'default', 'res://assets/structures/inn.png', 0, 0, 352, 400, 1, 0),
           (inn_art, 'lit', 'res://assets/structures/inn.png', 352, 0, 352, 400, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = inn_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = inn_art;

    -- The lit state's light: a pair 30 px each side of (-24, -30), one at the
    -- lantern by the door, one at the east windows.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = inn_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 150, 1, -24, -30, 0.1, 1500, 30
      FROM asset_state s WHERE s.asset_id = inn_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands in front of the door's right side.
    DELETE FROM asset_slot WHERE asset_id = inn_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 36, 50, inn_art);

    -- The placement, if this database has it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = inn) THEN
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = inn AND asset_id IN (old_art, inn_art)) THEN
            RAISE EXCEPTION 'LLM-1241: the Inn placement stands in art other than the Blue House';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = inn AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1241: the Inn placement shows a state the new art has not got';
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = inn AND asset_id = old_art) THEN
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = inn
                            AND abs(x - 2277.73168945312) < 0.01 AND abs(y - 603.4873046875) < 0.01
                            AND (loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (-2, 1)) THEN
                RAISE EXCEPTION 'LLM-1241: the Inn is not where it stood, with its pin (-2, 1), when the new art was measured against the village';
            END IF;
            UPDATE village_object
               SET asset_id = inn_art, x = 2288, y = 592, loiter_offset_x = -3, loiter_offset_y = 2
             WHERE id = inn;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = inn
                           AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (2288::double precision, 592::double precision, -3, 2)) THEN
            RAISE EXCEPTION 'LLM-1241: the Inn stands in the new art but not where this put it';
        END IF;
    END IF;

    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = inn_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('Inn', 'structure', 'default', (180.0 / 352.0)::double precision, (314.0 / 400.0)::double precision, true, 1, 3, 3, 7, 1, -1, 1);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1241: the Inn asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = inn_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/structures/inn.png', 0, 0, 352, 400, 1, 0::double precision),
                    ('lit', 'res://assets/structures/inn.png', 352, 0, 352, 400, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = inn_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1241: the Inn states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = inn_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = inn_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1241: the Inn state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = inn_art AND s.state = 'lit' AND l.offset_x = -24 AND l.offset_y = -30 AND l.pair_offset_x = 30) <> 1
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = inn_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1241: the Inn does not have exactly one light, the pair on its lit state';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = inn_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = inn_art AND slot_name = 'debris' AND offset_x = 36 AND offset_y = 50) THEN
        RAISE EXCEPTION 'LLM-1241: the Inn has not exactly its debris slot at (36, 50)';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = inn
                AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (inn_art, 2288::double precision, 592::double precision, -3, 2)) THEN
        RAISE EXCEPTION 'LLM-1241: the Inn placement did not move to the new art';
    END IF;
END $$;

COMMIT;
