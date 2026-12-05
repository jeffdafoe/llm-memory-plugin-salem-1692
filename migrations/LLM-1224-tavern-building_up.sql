-- LLM-1224: the Tavern gets a building of its own.
--
-- The Tavern stood in a Tiny Swords cottage ("Black House (Medium)",
-- b967fd3a-…). tools/tree-art/tavern.py now paints our own: client/assets/
-- trees/tavern.png, two 352x400 frames (default, lit) shown at render_scale 1.
-- A two-storey timber-framed house of the 1680s after Salem's John Ward House:
-- the upper storey jutting out over the front on brackets, a cross gable over
-- the door, a shingle roof and a brick chimney, the door at the west end of
-- the lit front, the sign on a post in the square. Jeff chose the look on
-- 2026-12-05 (bigger, door kept on the west side, a darker timber frame,
-- windows lit at night, a hanging sign; the jutting upper storey over a flush
-- one).
--
-- This creates the asset "Tavern" (c0931ece-…) and points the Tavern's one
-- placement (019dbcd2-…, the structure keeps its id, so its keeper, rooms,
-- hearth and fiddler stay linked) at it:
--   * Anchor: the middle of the house's ground plan, frame px (182, 310).
--     The placement moves to its tile's centre (1520, 656), 17 px right and
--     20 down, so the door tile sits under the painted door.
--   * Footprint L3 R4 T7 B1, measured from the art's solid pixels; an
--     obstacle. Door tile (-3, 0), on the footprint's west column, so the way
--     in and out is from the west (sim.doorExitSide), as Jeff decided.
--   * Visitors wait at (-4, 1), in the square south-west of the door (the old
--     (-3, 1) is inside the new footprint).
--   * Lit state: night-active, as LLM-1215 made the old one, with the old
--     light (#FFB872, radius 160, flicker) as a pair, one by the door and one
--     at the taproom's windows. Default: day-active.
--   * Debris slot: in front of the door's right, for the storm heap.
-- Three props stood where the new building stands and move clear of it: the
-- torch (to the front, south of the bench), the notice board (east of the
-- gable end) and a crate (east, out from behind the roof).
--
-- The Black House asset stays in the catalog, unused. A database without the
-- Tavern placement (a fresh one) gets the asset and nothing else. The props
-- move only with the Tavern, and only from where they stood (a rerun finds
-- them already moved); a prop anywhere else fails the migration rather than be
-- moved from a place nobody checked. Everything is checked after it is
-- written; any difference fails the migration.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    tavern_art  CONSTANT uuid := 'c0931ece-b4ae-4e51-9ba8-a095b7687300';
    old_art     CONSTANT uuid := 'b967fd3a-05ca-46e1-a84b-ea8226b72b6b';
    tavern      CONSTANT uuid := '019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9';
    torch       CONSTANT uuid := '019d9d15-a920-711b-a921-b561807542d2';
    board       CONSTANT uuid := '019da70b-75c7-75e2-8511-c88c30fb7853';
    crate       CONSTANT uuid := '620d0bf0-006a-4099-b136-a10b49eb2cb6';
    bad integer;
    p record;
BEGIN
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (tavern_art, 'Tavern', 'structure', 'default', (182.0 / 352.0)::double precision, (310.0 / 400.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            3, 4, 7, 1, -3, 0,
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
     WHERE s.id = t.state_id AND s.asset_id = tavern_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = tavern_art AND s.state NOT IN ('default', 'lit');
    DELETE FROM asset_state WHERE asset_id = tavern_art AND state NOT IN ('default', 'lit');
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    VALUES (tavern_art, 'default', 'res://assets/trees/tavern.png', 0, 0, 352, 400, 1, 0),
           (tavern_art, 'lit', 'res://assets/trees/tavern.png', 352, 0, 352, 400, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = tavern_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = tavern_art;

    -- The lit state's light: the old Tavern's, as a pair 50 px each side of
    -- (-20, -40): one by the door's lantern, one at the taproom's windows.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = tavern_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 160, 1, -20, -40, 0.1, 1500, 50
      FROM asset_state s WHERE s.asset_id = tavern_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands in front of the door's right side.
    DELETE FROM asset_slot WHERE asset_id = tavern_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', -48, 28, tavern_art);

    -- The placement, if this database has it, and the props round it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = tavern) THEN
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = tavern AND asset_id IN (old_art, tavern_art)) THEN
            RAISE EXCEPTION 'LLM-1224: the Tavern placement stands in art other than the Black House';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = tavern AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1224: the Tavern placement shows a state the new art has not got';
        END IF;
        UPDATE village_object
           SET asset_id = tavern_art, x = 1520, y = 656, loiter_offset_x = -4, loiter_offset_y = 1
         WHERE id = tavern;
        FOR p IN SELECT v.id, v.old_x, v.old_y, v.new_x, v.new_y, o.x, o.y
                   FROM (VALUES (torch, 1540.62536621094::float8, 682.675659179688::float8, 1488::float8, 720::float8),
                              (board, 1634.90148925781::float8, 649.563354492188::float8, 1712::float8, 656::float8),
                              (crate, 1661.84375::float8, 461.835266113281::float8, 1716::float8, 462::float8))
                      AS v(id, old_x, old_y, new_x, new_y)
                   JOIN village_object o ON o.id = v.id
        LOOP
            IF abs(p.x - p.old_x) < 0.01 AND abs(p.y - p.old_y) < 0.01 THEN
                UPDATE village_object SET x = p.new_x, y = p.new_y WHERE id = p.id;
            ELSIF NOT (abs(p.x - p.new_x) < 0.01 AND abs(p.y - p.new_y) < 0.01) THEN
                RAISE EXCEPTION 'LLM-1224: prop % stands at (%, %), neither where it stood nor where this moves it', p.id, p.x, p.y;
            END IF;
        END LOOP;
    END IF;

    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = tavern_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('Tavern', 'structure', 'default', (182.0 / 352.0)::double precision, (310.0 / 400.0)::double precision, true, 1, 3, 4, 7, 1, -3, 0);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1224: the Tavern asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = tavern_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/trees/tavern.png', 0, 0, 352, 400, 1, 0::double precision),
                    ('lit', 'res://assets/trees/tavern.png', 352, 0, 352, 400, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = tavern_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1224: the Tavern states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = tavern_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = tavern_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1224: the Tavern state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = tavern_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1224: the Tavern does not have exactly one light (on its lit state)';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = tavern
                AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (tavern_art, 1520::double precision, 656::double precision, -4, 1)) THEN
        RAISE EXCEPTION 'LLM-1224: the Tavern placement did not move to the new art';
    END IF;
END $$;

COMMIT;
