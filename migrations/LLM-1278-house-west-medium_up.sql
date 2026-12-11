-- LLM-1278: the medium homes get a period house of their own, House West
-- (Medium).
--
-- Four homes stood in the Tiny Swords "Red House (Medium)" (300136f5-…): the
-- Walker, James, Cole and Scott Residences. tools/structure-art/house.py now
-- paints our own beside House West (Small) and House South (Small):
-- client/assets/structures/house_west_medium.png, two 256x256 frames (default,
-- lit) shown at render_scale 1. House West (Small)'s plan with its south wall
-- a third longer (three casements), turned 14 degrees further so it does not
-- read as the small house drawn bigger; the plank door in the west gable end
-- under the loft window, the fieldstone chimney at the east end, a lean-to
-- woodshed on the east end with the firewood in it, a path worn out to the
-- south-west (Jeff, 2026-12-11). The room inside is home_red_medium, mirrored
-- in the same change so its hearth is at the east end under the chimney;
-- engine/sim/roomlayout/layouts.json lists the new asset with it.
--
-- This creates the asset "House West (Medium)" (79a9bd4f-…) and points the
-- four placements at it (each structure keeps its id, so its residents and its
-- room stay linked):
--   * Anchor: the middle of the house's ground plan, frame px (107, 189) of
--     256x256.
--   * Footprint L2 R4 T4 B1, measured from the art's solid pixels: the rows
--     and columns a sliver of the art only touches are left walkable (the far
--     corner of the west gable, the shed's eave, the chimney's cap), as for
--     the small houses. An obstacle. Door tile (-2, 1), the bottom row's west
--     end, under the painted door: the west edge and the bottom row tie, and
--     a tie opens west (sim.doorExitSide), so the way in and out is from the
--     west, as it was.
--   * Each placement moves three tiles north of the tile it stood on, to that
--     tile's centre, so the new door tile is the old one, (-2, -2) on the old
--     art: Walker (1581.67, -859.54) to (1584, -944), James (-586.95,
--     -1741.06) to (-592, -1840), Cole (-182.32, -601.85) to (-176, -688),
--     Scott (961.59, -2130.18) to (976, -2224). The door's corridor west is
--     the same tiles as before.
--   * Visitors wait at (-3, 2), south-west of the door and clear of its
--     corridor (-3, 1), as House West (Small)'s (-3, 1) sits to its door. The
--     Cole Residence's pin was (-2, 0); the others had none.
--   * Lit state: night-active, its light (#FFB872, radius 100, flicker) a pair
--     30 px each side of (25, -20), at the west and east casements. Default:
--     day-active. The old asset had no lit state.
--   * Debris slot: in the south yard before the middle casement, clear of the
--     step and the path, (43, 29).
-- One thing stands within the new art: at the Cole Residence a Tree 1
-- (019da6e7-…) at (-249.92, -687.81), on the footprint's tile (-2, 0) against
-- the gable wall by the door (the old art hid it inside its own footprint).
-- It moves two tiles west and one north, to (-304, -720), clear of the door's
-- corridor and the visitors' pin. Nothing else is within the new art at any of
-- the homes. Nobody inside a home moves: the residents stand on the old door
-- tile, which is the new one.
-- Each placement converts only from exactly where it stood, in its default
-- state with its old pin, so the down can put it back exactly; a rerun finds it
-- on the new art where this put it and leaves the placement as it is; anything
-- else (moved or re-pinned in the editor since) fails the migration rather
-- than be moved from a place nobody checked. The tree moves only with the Cole
-- Residence's conversion and only from exactly where it stood; a rerun
-- accepts it where this put it.
-- The catalog rows are authored, as for House South (LLM-1275): a rerun writes
-- the asset row, its two states, their tags and light, and its debris slot
-- back as authored, replaces any other slot and removes any state outside
-- default and lit.
--
-- The Red House (Medium) asset stays in the catalog, unused. A database
-- without the placements (a fresh one) gets the asset and nothing else.
-- Everything is checked after it is written; any difference fails the
-- migration.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art   CONSTANT uuid := '79a9bd4f-71fe-4ab8-8898-542de79f870c';
    old_art     CONSTANT uuid := '300136f5-9cee-4379-84f6-be10c0d1a6ab';
    cole        CONSTANT uuid := 'f408836e-a2e2-4f7f-8528-ec40be681a17';
    cole_tree   CONSTANT uuid := '019da6e7-30a1-7c19-81e5-c0b9ae63ced4';
    cole_converts boolean := false;
    home record;
    bad integer;
BEGIN
    -- The states below are pruned to default and lit. Any placement already in
    -- this art (one added in the editor since a first run, say) must show one
    -- of those, or the prune would leave it pointing at a state that is gone.
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND current_state NOT IN ('default', 'lit')) THEN
        RAISE EXCEPTION 'LLM-1278: a placement in the House West (Medium) art shows a state other than default and lit';
    END IF;

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (house_art, 'House West (Medium)', 'structure', 'default', (107.0 / 256.0)::double precision, (189.0 / 256.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            2, 4, 4, 1, -2, 1,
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
    VALUES (house_art, 'default', 'res://assets/structures/house_west_medium.png', 0, 0, 256, 256, 1, 0),
           (house_art, 'lit', 'res://assets/structures/house_west_medium.png', 256, 0, 256, 256, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = house_art;

    -- The lit state's light: a pair 30 px each side of (25, -20), at the west
    -- and east casements.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = house_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 100, 1, 25, -20, 0.1, 1500, 30
      FROM asset_state s WHERE s.asset_id = house_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands in the south yard, before the middle casement.
    DELETE FROM asset_slot WHERE asset_id = house_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 43, 29, house_art);

    -- The placements, each if this database has it: where it stood on the old
    -- art with its old pin, and the tile centre it moves to.
    FOR home IN
        SELECT * FROM (VALUES
            ('019d9dd2-cb59-7887-ac76-1f24b3f24baa'::uuid, 'Walker Residence', 1581.67358398438::double precision, -859.536010742188::double precision,
             NULL::integer, NULL::integer, 1584::double precision, -944::double precision),
            ('019d9dd3-9a1a-7314-a4f8-417bdb148d0a'::uuid, 'James Residence', -586.945434570312::double precision, -1741.06286621094::double precision,
             NULL::integer, NULL::integer, -592::double precision, -1840::double precision),
            ('f408836e-a2e2-4f7f-8528-ec40be681a17'::uuid, 'Cole Residence', -182.323425292969::double precision, -601.848999023438::double precision,
             -2, 0, -176::double precision, -688::double precision),
            ('019d9dd1-f7f4-7a51-be78-eaf1393863f7'::uuid, 'Scott Residence', 961.590087890625::double precision, -2130.1845703125::double precision,
             NULL::integer, NULL::integer, 976::double precision, -2224::double precision)
        ) AS h (id, label, old_x, old_y, old_pin_x, old_pin_y, new_x, new_y)
    LOOP
        CONTINUE WHEN NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id);
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id IN (old_art, house_art)) THEN
            RAISE EXCEPTION 'LLM-1278: the % placement stands in art other than the Red House (Medium)', home.label;
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1278: the % placement shows a state the new art has not got', home.label;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id = old_art) THEN
            -- Exactly where it stood, in the old art's one state with its old
            -- pin, so the down puts back exactly what this took.
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                            AND x = home.old_x AND y = home.old_y AND current_state = 'default'
                            AND (loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (home.old_pin_x, home.old_pin_y)) THEN
                RAISE EXCEPTION 'LLM-1278: the % is not where it stood, in its default state with its old pin, when the new art was measured against the village', home.label;
            END IF;
            UPDATE village_object
               SET asset_id = house_art, x = home.new_x, y = home.new_y, loiter_offset_x = -3, loiter_offset_y = 2
             WHERE id = home.id;
            cole_converts := cole_converts OR home.id = cole;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                           AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (home.new_x, home.new_y, -3, 2)) THEN
            RAISE EXCEPTION 'LLM-1278: the % stands in the new art but not where this put it', home.label;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                    AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (house_art, home.new_x, home.new_y, -3, 2)) THEN
            RAISE EXCEPTION 'LLM-1278: the % placement did not move to the new art', home.label;
        END IF;
    END LOOP;

    -- The tree by the Cole Residence's door, out of the new art, only with the
    -- Cole Residence (without it the tree is in nobody's way): moved with the
    -- house's conversion, and only from exactly where it stood; on a rerun,
    -- with the house already in the new art, it must be where this put it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = cole AND asset_id = house_art)
       AND EXISTS (SELECT 1 FROM village_object WHERE id = cole_tree) THEN
        IF cole_converts THEN
            -- Converting now: the tree must be exactly where it stood, so the
            -- down moves back only what this moved.
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = cole_tree
                            AND x = -249.916015625::double precision AND y = -687.807373046875::double precision) THEN
                RAISE EXCEPTION 'LLM-1278: the tree by the Cole Residence door is not where it stood';
            END IF;
            UPDATE village_object SET x = -304, y = -720 WHERE id = cole_tree;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = cole_tree AND x = -304 AND y = -720) THEN
            RAISE EXCEPTION 'LLM-1278: the tree by the Cole Residence door is not where this put it';
        END IF;
    END IF;

    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = house_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('House West (Medium)', 'structure', 'default', (107.0 / 256.0)::double precision, (189.0 / 256.0)::double precision, true, 1, 2, 4, 4, 1, -2, 1);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1278: the House West (Medium) asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = house_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/structures/house_west_medium.png', 0, 0, 256, 256, 1, 0::double precision),
                    ('lit', 'res://assets/structures/house_west_medium.png', 256, 0, 256, 256, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1278: the House West (Medium) states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = house_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1278: the House West (Medium) state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = house_art AND s.state = 'lit'
           AND (l.offset_x, l.offset_y, l.pair_offset_x, l.color, l.radius) = (25, -20, 30, '#FFB872', 100)) <> 1
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = house_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1278: House West (Medium) does not have exactly one light, the pair on its lit state';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = house_art AND slot_name = 'debris' AND offset_x = 43 AND offset_y = 29) THEN
        RAISE EXCEPTION 'LLM-1278: House West (Medium) has not exactly its debris slot at (43, 29)';
    END IF;
END $$;

COMMIT;
