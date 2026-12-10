-- LLM-1275: the south-door small homes get a period house of their own, House
-- South (Small).
--
-- Three homes stood in the Tiny Swords "Red House (Small)" (b24c6666-…): the
-- Fox, Ellis and Marsh Residences. tools/structure-art/house.py now paints
-- our own beside House West (Small), from the same plan (LLM-1273's size,
-- about 18 by 16 feet, one storey and a loft): client/assets/structures/
-- house_south_small.png, two 256x256 frames (default, lit) shown at
-- render_scale 1. The plank door is in the long south wall a little east of
-- the middle, between two casements; the fieldstone chimney comes up at the
-- west end; the loft window is in the west gable; split wood is stacked under
-- the east casement and the chopping block stands in the west yard; a path is
-- worn south from the step. It is laid out on the room inside, home_red_small
-- (engine/sim/roomlayout/layouts.json lists the new asset with it): the
-- room's hearth is at the west end of its back wall and its door a little
-- east of the middle of its near wall (Jeff chose this over a door beside the
-- chimney, 2026-12-10).
--
-- This creates the asset "House South (Small)" (f77dcbcb-…) and points the
-- three placements at it (each structure keeps its id, so its residents and
-- its room stay linked):
--   * Anchor: the middle of the house's ground plan, frame px (144, 181) of
--     256x256, as House West's.
--   * Footprint L2 R2 T4 B1, measured from the art's solid pixels (the
--     chimney's tip reaches the row above); an obstacle. Door tile (1, 1), on
--     the footprint's bottom row under the painted door, so the way in and
--     out is from the south (sim.doorExitSide).
--   * Each placement moves one tile west and two north of the tile it stood
--     on, to that tile's centre, so the new door tile is the old one, (0, -1)
--     on the old art, and the new footprint lies inside the old one (L3 R2 T8
--     B0): Fox (1030.89, -569.14) to (1008, -624), Ellis (-163.10, -2054.87)
--     to (-208, -2128), Marsh (1463.68, -2087.51) to (1424, -2160).
--   * Visitors wait at (0, 2), south-west of the door and clear of its
--     corridor (1, 2), where the path bends. The old placements had no pin.
--   * Lit state: night-active, its light (#FFB872, radius 100, flicker) a pair
--     30 px each side of (24, -20), one at each casement. Default: day-active.
--     The old asset had no lit state.
--   * Debris slot: in the east yard before the woodpile, clear of the step and
--     the path, (57, 25).
-- Nothing else stands within the new art at any of the homes, so no prop
-- moves. Nobody inside a home moves: the residents stand on the old door tile,
-- which is the new one.
-- Each placement converts only from exactly where it stood, in its default
-- state with no pin, so the down can put it back exactly; a rerun finds it on
-- the new art where this put it and leaves the placement as it is; anything
-- else (moved or re-pinned in the editor since) fails the migration rather
-- than be moved from a place nobody checked.
-- The catalog rows are authored, as for House West (LLM-1259): a rerun writes
-- the asset row, its two states, their tags and light, and its debris slot
-- back as authored, replaces any other slot and removes any state outside
-- default and lit.
--
-- The Red House (Small) asset stays in the catalog, unused. A database without
-- the placements (a fresh one) gets the asset and nothing else. Everything is
-- checked after it is written; any difference fails the migration.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art   CONSTANT uuid := 'f77dcbcb-e869-4ede-80c6-62abb5726fdf';
    old_art     CONSTANT uuid := 'b24c6666-0830-481d-b502-be827f0c36c2';
    home record;
    bad integer;
BEGIN
    -- The states below are pruned to default and lit. Any placement already in
    -- this art (one added in the editor since a first run, say) must show one
    -- of those, or the prune would leave it pointing at a state that is gone.
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND current_state NOT IN ('default', 'lit')) THEN
        RAISE EXCEPTION 'LLM-1275: a placement in the House South (Small) art shows a state other than default and lit';
    END IF;

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (house_art, 'House South (Small)', 'structure', 'default', (144.0 / 256.0)::double precision, (181.0 / 256.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            2, 2, 4, 1, 1, 1,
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
    VALUES (house_art, 'default', 'res://assets/structures/house_south_small.png', 0, 0, 256, 256, 1, 0),
           (house_art, 'lit', 'res://assets/structures/house_south_small.png', 256, 0, 256, 256, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = house_art;

    -- The lit state's light: a pair 30 px each side of (24, -20), one at each
    -- casement.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = house_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 100, 1, 24, -20, 0.1, 1500, 30
      FROM asset_state s WHERE s.asset_id = house_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands in the east yard, before the woodpile.
    DELETE FROM asset_slot WHERE asset_id = house_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 57, 25, house_art);

    -- The placements, each if this database has it: where it stood on the old
    -- art, and the tile centre it moves to.
    FOR home IN
        SELECT * FROM (VALUES
            ('019da653-985d-7d6b-886f-6520b275655e'::uuid, 'Fox Residence', 1030.88745117188::double precision, -569.135314941406::double precision,
             1008::double precision, -624::double precision),
            ('019d9dd1-4246-7e87-bb4f-9755d3165aa2'::uuid, 'Ellis Residence', -163.095458984375::double precision, -2054.87036132812::double precision,
             -208::double precision, -2128::double precision),
            ('019d9dd2-4562-7403-8b2c-177bedbcaa8f'::uuid, 'Marsh Residence', 1463.68237304688::double precision, -2087.50634765625::double precision,
             1424::double precision, -2160::double precision)
        ) AS h (id, label, old_x, old_y, new_x, new_y)
    LOOP
        CONTINUE WHEN NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id);
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id IN (old_art, house_art)) THEN
            RAISE EXCEPTION 'LLM-1275: the % placement stands in art other than the Red House (Small)', home.label;
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1275: the % placement shows a state the new art has not got', home.label;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id = old_art) THEN
            -- Exactly where it stood, in the old art's one state, so the down
            -- puts back exactly what this took.
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                            AND x = home.old_x AND y = home.old_y AND current_state = 'default'
                            AND loiter_offset_x IS NULL AND loiter_offset_y IS NULL) THEN
                RAISE EXCEPTION 'LLM-1275: the % is not where it stood, in its default state with no pin, when the new art was measured against the village', home.label;
            END IF;
            UPDATE village_object
               SET asset_id = house_art, x = home.new_x, y = home.new_y, loiter_offset_x = 0, loiter_offset_y = 2
             WHERE id = home.id;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                           AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (home.new_x, home.new_y, 0, 2)) THEN
            RAISE EXCEPTION 'LLM-1275: the % stands in the new art but not where this put it', home.label;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                    AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (house_art, home.new_x, home.new_y, 0, 2)) THEN
            RAISE EXCEPTION 'LLM-1275: the % placement did not move to the new art', home.label;
        END IF;
    END LOOP;


    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = house_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('House South (Small)', 'structure', 'default', (144.0 / 256.0)::double precision, (181.0 / 256.0)::double precision, true, 1, 2, 2, 4, 1, 1, 1);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1275: the House South (Small) asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = house_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/structures/house_south_small.png', 0, 0, 256, 256, 1, 0::double precision),
                    ('lit', 'res://assets/structures/house_south_small.png', 256, 0, 256, 256, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1275: the House South (Small) states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = house_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1275: the House South (Small) state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = house_art AND s.state = 'lit'
           AND (l.offset_x, l.offset_y, l.pair_offset_x, l.color, l.radius) = (24, -20, 30, '#FFB872', 100)) <> 1
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = house_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1275: House South (Small) does not have exactly one light, the pair on its lit state';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = house_art AND slot_name = 'debris' AND offset_x = 57 AND offset_y = 25) THEN
        RAISE EXCEPTION 'LLM-1275: House South (Small) has not exactly its debris slot at (57, 25)';
    END IF;
END $$;

COMMIT;
