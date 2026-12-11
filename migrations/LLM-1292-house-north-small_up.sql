-- LLM-1292: the Ward Residence gets a period house of its own, House North
-- (Small).
--
-- The last home in Tiny Swords art: the Ward Residence stood in the "Blue House
-- (Tiny)" (320aa093-…, render_scale 2, footprint L3 R3 T8 B0, a back door
-- (0, -8) on the north edge). tools/structure-art/house.py now paints our own:
-- client/assets/structures/house_north_small.png, two 192x224 frames (default,
-- lit) shown at render_scale 1. The small houses' plan (about 18 by 16 feet,
-- one storey and a loft), turned the other way from them, the east gable
-- toward the viewer; the clapboard painted Spanish brown, faded; a brick stack
-- at the west end over the brick hearth of the room inside, home_blue_tiny;
-- kept up better than its neighbours. Its door is in the north wall, out of
-- sight, as the old house's was (Jeff, 2026-12-11), so the client draws no door
-- for it. engine/sim/roomlayout/layouts.json lists the new asset with the
-- home_blue_tiny plan, which is unchanged.
--
-- This creates the asset "House North (Small)" (177028b2-…) and points the
-- placement at it (the structure keeps its id, so its resident and its room
-- stay linked):
--   * Anchor: the middle of the house's ground plan, frame px (91, 172) of
--     192x224.
--   * Footprint L2 R2 T4 B1, measured from the art's solid pixels (the
--     chimney's tip reaches the row above); an obstacle. Door tile (1, -4), on
--     the footprint's top row over the painted north wall's door: it is nearer
--     the north edge than any other (sim.doorExitSide), so the way in and out
--     is from the north, behind the house, as it was.
--   * The placement moves one tile west and four north of the tile it stood
--     on, to that tile's centre, so the new door tile is the old one, (0, -8)
--     on the old art, and the new footprint lies inside the old one: (112.76,
--     -13.49) to (80, -144).
--   * Visitors wait at (3, -1), just east of the house by its east gable, in
--     sight. With no pin they would wait north of the door, behind the house.
--     The old placement had no pin.
--   * Lit state: night-active, its light (#FFB872, radius 100, flicker) a pair
--     19 px each side of (-19, -19), one at each casement. Default:
--     day-active. The old asset had no lit state.
--   * Debris slot: in the yard south-east of the house, clear of the chopping
--     block, (50, 36).
-- Nothing else stands within the new art. Nobody inside moves: anyone inside
-- stands on the old door tile, which is the new one.
-- The placement converts only from exactly where it stood, in its default
-- state with no pin, so the down can put it back exactly; a rerun finds it on
-- the new art where this put it and leaves it as it is; anything else (moved or
-- re-pinned in the editor since) fails the migration rather than be moved from
-- a place nobody checked.
-- The catalog rows are authored, as for House South (LLM-1275): a rerun writes
-- the asset row, its two states, their tags and light, and its debris slot
-- back as authored, replaces any other slot and removes any state outside
-- default and lit.
--
-- The Blue House (Tiny) asset stays in the catalog, unused. A database without
-- the placement (a fresh one) gets the asset and nothing else. Everything is
-- checked after it is written; any difference fails the migration.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art   CONSTANT uuid := '177028b2-e591-4725-9d6d-e321c9f8d589';
    old_art     CONSTANT uuid := '320aa093-17d4-4ef6-92cd-388de49243cc';
    ward        CONSTANT uuid := '019dbcdb-4004-7991-9387-5b4cbf026eb0';
    old_x       CONSTANT double precision := 112.760131835938;
    old_y       CONSTANT double precision := -13.490478515625;
    new_x       CONSTANT double precision := 80;
    new_y       CONSTANT double precision := -144;
    bad integer;
BEGIN
    -- The states below are pruned to default and lit. Any placement already in
    -- this art (one added in the editor since a first run, say) must show one
    -- of those, or the prune would leave it pointing at a state that is gone.
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND current_state NOT IN ('default', 'lit')) THEN
        RAISE EXCEPTION 'LLM-1292: a placement in the House North (Small) art shows a state other than default and lit';
    END IF;

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (house_art, 'House North (Small)', 'structure', 'default', (91.0 / 192.0)::double precision, (172.0 / 224.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            2, 2, 4, 1, 1, -4,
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
    VALUES (house_art, 'default', 'res://assets/structures/house_north_small.png', 0, 0, 192, 224, 1, 0),
           (house_art, 'lit', 'res://assets/structures/house_north_small.png', 192, 0, 192, 224, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Day and night: the day/night switch flips them (LLM-1215).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s WHERE s.asset_id = house_art;

    -- The lit state's light: a pair 19 px each side of (-19, -19), one at
    -- each casement.
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id = house_art AND s.state <> 'lit';
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, '#FFB872', 100, 1, -19, -19, 0.1, 1500, 19
      FROM asset_state s WHERE s.asset_id = house_art AND s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands in the yard south-east of the house.
    DELETE FROM asset_slot WHERE asset_id = house_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 50, 36, house_art);

    -- The placement, if this database has it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = ward) THEN
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = ward AND asset_id IN (old_art, house_art)) THEN
            RAISE EXCEPTION 'LLM-1292: the Ward Residence placement stands in art other than the Blue House (Tiny)';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = ward AND current_state IN ('default', 'lit')) THEN
            RAISE EXCEPTION 'LLM-1292: the Ward Residence placement shows a state the new art has not got';
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = ward AND asset_id = old_art) THEN
            -- Exactly where it stood, in the old art's one state, so the down
            -- puts back exactly what this took.
            IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = ward
                            AND x = old_x AND y = old_y AND current_state = 'default'
                            AND loiter_offset_x IS NULL AND loiter_offset_y IS NULL) THEN
                RAISE EXCEPTION 'LLM-1292: the Ward Residence is not where it stood, in its default state with no pin, when the new art was measured against the village';
            END IF;
            UPDATE village_object
               SET asset_id = house_art, x = new_x, y = new_y, loiter_offset_x = 3, loiter_offset_y = -1
             WHERE id = ward;
        ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = ward
                           AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (new_x, new_y, 3, -1)) THEN
            RAISE EXCEPTION 'LLM-1292: the Ward Residence stands in the new art but not where this put it';
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = ward
                    AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (house_art, new_x, new_y, 3, -1)) THEN
            RAISE EXCEPTION 'LLM-1292: the Ward Residence placement did not move to the new art';
        END IF;
    END IF;

    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = house_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y)
           = ('House North (Small)', 'structure', 'default', (91.0 / 192.0)::double precision, (172.0 / 224.0)::double precision, true, 1, 2, 2, 4, 1, 1, -4);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1292: the House North (Small) asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = house_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('default', 'res://assets/structures/house_north_small.png', 0, 0, 192, 224, 1, 0::double precision),
                    ('lit', 'res://assets/structures/house_north_small.png', 192, 0, 192, 224, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1292: the House North (Small) states are not default and lit as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
         WHERE s.asset_id = house_art
           AND (s.state, t.tag) IN (('default', 'day-active'), ('lit', 'night-active'))) <> 2
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = house_art) <> 2 THEN
        RAISE EXCEPTION 'LLM-1292: the House North (Small) state tags are not day-active and night-active';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = house_art AND s.state = 'lit'
           AND (l.offset_x, l.offset_y, l.pair_offset_x, l.color, l.radius) = (-19, -19, 19, '#FFB872', 100)) <> 1
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = house_art) <> 1 THEN
        RAISE EXCEPTION 'LLM-1292: House North (Small) does not have exactly one light, the pair on its lit state';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = house_art AND slot_name = 'debris' AND offset_x = 50 AND offset_y = 36) THEN
        RAISE EXCEPTION 'LLM-1292: House North (Small) has not exactly its debris slot at (50, 36)';
    END IF;
END $$;

COMMIT;
