-- LLM-1303: the Meeting House gets a building of its own.
--
-- The Meeting House (019d9dd0-…), Constable Gideon Marsh's post, stood in the
-- Tiny Swords "Red Monastery" (389b2ebe-…). tools/structure-art/meeting_house.py
-- now paints a Puritan meetinghouse of the 1680s after the Old Ship
-- meetinghouse at Hingham (1681), made bigger than life so it is the grandest
-- building in the village (Jeff, 2026-12-11): near square, two rows of windows
-- (galleries inside), a hip roof to a flat deck with a balustrade and a belfry
-- with its bell showing, a double door in the middle of the front under a
-- hood; the stocks and the whipping post west of the door, a mounting block
-- east of it. client/assets/structures/meeting_house.png, two 416x512 frames
-- (default, lit) shown at render_scale 1; meeting_house-door.png is the
-- doors' swing, drawn by the client (building_doors.gd), with no catalog row.
--
-- This creates the asset "Meeting House" (ff72e4d7-…) and points the
-- placement at it (the structure keeps its id, so Gideon's post and anything
-- else keyed on it stay linked):
--   * Anchor: the middle of the ground plan, frame px (197, 407) of 416x512.
--   * Footprint L5 R5 T8 B1, measured from the art's solid pixels: the row
--     under the front, where only the wall's foot, the step and the yard's
--     pieces reach, is left walkable, as the belfry's and the roof's top rows
--     above. An obstacle. Door tile (-1, 1), the bottom row under the doors,
--     so the way in and out is from the south.
--   * The placement moves from (527.47998046875, -1465.53759765625) to the
--     centre of tile (77, 65), (560, -1488), so the new door tile is the old
--     one, (76, 66), at the head of the dirt path that comes up to it.
--   * Visitors wait at (2, 2), east of the door by the mounting block, clear
--     of the door's corridor (-1, 2) and of the stocks west of it. The old pin
--     was (0, 2).
--   * Lit state: night-active, its light (#FFB872, radius 150, flicker) a pair
--     60 px each side of (-21, 0): the candle-lit lower windows each side of
--     the door. Default: day-active. The old asset had no lit state.
--   * Not seen when inside, as the old asset (LLM-514): occupants are hidden.
--   * Debris slot: before the doors' east leaf, clear of the step, (24, 76).
-- Four things stand within the new art, a raspberry bush and a rock each side
-- of the old door; the west pair would stand on the stocks, the east pair
-- before the east windows. Each moves only with the placement's conversion,
-- only from exactly where it stood, by whole tiles onto light grass clear of
-- the art: the west pair 3 tiles west, the east pair 5 tiles east. The
-- conversion needs all four there (a missing one fails it), so the down can
-- take each at its new place as one this moved. Nothing
-- else is within the new art. Nobody inside moves: the door tile is the same.
-- The placement converts only from exactly where it stood, in its default
-- state with its old pin, so the down can put it back exactly; a rerun finds
-- it on the new art where this put it and leaves it as it is; anything else
-- (moved or re-pinned in the editor since) fails the migration rather than be
-- moved from a place nobody checked. The catalog rows are authored: a rerun
-- writes the asset row, its two states, their tags and light, and its debris
-- slot back as authored, replaces any other slot and removes any state outside
-- default and lit.
--
-- The Red Monastery asset stays in the catalog, unused. A database without
-- the placement (a fresh one) gets the asset and nothing else. Everything is
-- checked after it is written; any difference fails the migration.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art     CONSTANT uuid := 'ff72e4d7-9e03-4405-81ab-1304fbd4549e';
    old_art       CONSTANT uuid := '389b2ebe-9430-4691-9b85-3e64898f19cb';
    meeting_house CONSTANT uuid := '019d9dd0-27db-728f-843a-5c9276b340d1';
    converts boolean := false;
    prop record;
    bad integer;
BEGIN
    -- The states below are pruned to default and lit. Any placement already in
    -- this art (one added in the editor since a first run, say) must show one
    -- of those, or the prune would leave it pointing at a state that is gone.
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND current_state NOT IN ('default', 'lit')) THEN
        RAISE EXCEPTION 'LLM-1303: a placement in the Meeting House art shows a state other than default and lit';
    END IF;

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (house_art, 'Meeting House', 'structure', 'default', (197.0 / 416.0)::double precision, (407.0 / 512.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            5, 5, 8, 1, -1, 1,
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
    VALUES (house_art, 'default', 'res://assets/structures/meeting_house.png', 0, 0, 416, 512, 1, 0),
           (house_art, 'lit', 'res://assets/structures/meeting_house.png', 416, 0, 416, 512, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = house_art;

    -- The lit state's light: a pair 60 px each side of (-21, 0), at the
    -- candle-lit lower windows each side of the door.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = house_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 150, 1, -21, 0, 0.1, 1500, 60
      FROM asset_state s WHERE s.asset_id = house_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands before the doors' east leaf, clear of the step.
    DELETE FROM asset_slot WHERE asset_id = house_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 24, 76, house_art);

    -- The placement, if this database has it: where it stood on the old art
    -- with its old pin, and the tile centre it moves to.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house) THEN
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house AND asset_id IN (old_art, house_art)) THEN
            RAISE EXCEPTION 'LLM-1303: the Meeting House placement stands in art other than the Red Monastery';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1303: the Meeting House placement shows a state the new art has not got';
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house AND asset_id = old_art) THEN
            -- Exactly where it stood, in the old art's one state with its old
            -- pin, so the down puts back exactly what this took.
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house
                            AND x = 527.47998046875::double precision AND y = -1465.53759765625::double precision
                            AND current_state = 'default'
                            AND (loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (0, 2)) THEN
                RAISE EXCEPTION 'LLM-1303: the Meeting House is not where it stood, in its default state with its old pin, when the new art was measured against the village';
            END IF;
            UPDATE village_object
               SET asset_id = house_art, x = 560, y = -1488, loiter_offset_x = 2, loiter_offset_y = 2
             WHERE id = meeting_house;
            converts := true;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house
                           AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (560::double precision, -1488::double precision, 2, 2)) THEN
            RAISE EXCEPTION 'LLM-1303: the Meeting House stands in the new art but not where this put it';
        END IF;
    END IF;

    -- The bushes and rocks by the old door, out of the new art, only with the
    -- Meeting House (without it they are in nobody's way): moved with its
    -- conversion, and only from exactly where each stood; on a rerun, with the
    -- house already in the new art, each must be where this put it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house AND asset_id = house_art) THEN
        FOR prop IN
            SELECT * FROM (VALUES
                ('019dc5f2-6281-7a0e-82c3-e66f10d04847'::uuid, 'west raspberry bush', 437.368774414062::double precision, -1417.05249023438::double precision, 341.368774414062::double precision),
                ('019dc5f1-aa98-758a-a8ba-e3a403298299'::uuid, 'west rock', 435.027526855469::double precision, -1407.01062011719::double precision, 339.027526855469::double precision),
                ('019dc5f2-85c9-7851-86a3-6ac4e248e660'::uuid, 'east raspberry bush', 614.03076171875::double precision, -1415.79724121094::double precision, 774.03076171875::double precision),
                ('019dc5f1-da2c-7849-8e0e-da7ac441bb74'::uuid, 'east rock', 616.190551757812::double precision, -1405.75537109375::double precision, 776.190551757812::double precision)
            ) AS p (id, label, old_x, y, new_x)
        LOOP
            IF converts THEN
                -- All four must be there to convert: the down takes a prop
                -- at its new place as one this moved, so none may come back
                -- there later under the same id without this having moved it.
                IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = prop.id) THEN
                    RAISE EXCEPTION 'LLM-1303: the % by the Meeting House door is missing', prop.label;
                END IF;
                -- Converting now: the prop must be exactly where it stood, so
                -- the down moves back only what this moved.
                IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = prop.id AND x = prop.old_x AND y = prop.y) THEN
                    RAISE EXCEPTION 'LLM-1303: the % by the Meeting House door is not where it stood', prop.label;
                END IF;
                UPDATE village_object SET x = prop.new_x WHERE id = prop.id;
            ELSIF EXISTS (SELECT 1 FROM village_object WHERE id = prop.id)
                  AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = prop.id AND x = prop.new_x AND y = prop.y) THEN
                RAISE EXCEPTION 'LLM-1303: the % by the Meeting House door is not where this put it', prop.label;
            END IF;
        END LOOP;
    END IF;

    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = house_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale, a.visible_when_inside,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('Meeting House', 'structure', 'default', (197.0 / 416.0)::double precision, (407.0 / 512.0)::double precision, true, 1, false,
              5, 5, 8, 1, -1, 1);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1303: the Meeting House asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = house_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/structures/meeting_house.png', 0, 0, 416, 512, 1, 0::double precision),
                    ('lit', 'res://assets/structures/meeting_house.png', 416, 0, 416, 512, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1303: the Meeting House states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = house_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1303: the Meeting House state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = house_art AND s.state = 'lit'
           AND (l.offset_x, l.offset_y, l.pair_offset_x, l.color, l.radius) = (-21, 0, 60, '#FFB872', 150)) <> 1
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = house_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1303: the Meeting House does not have exactly one light, the pair on its lit state';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = house_art AND slot_name = 'debris' AND offset_x = 24 AND offset_y = 76) THEN
        RAISE EXCEPTION 'LLM-1303: the Meeting House has not exactly its debris slot at (24, 76)';
    END IF;
END $$;

COMMIT;
