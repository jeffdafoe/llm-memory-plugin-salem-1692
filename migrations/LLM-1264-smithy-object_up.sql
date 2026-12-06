-- LLM-1264: the Blacksmith gets an object of its own, the "Smithy", turned 20
-- degrees counterclockwise (seen from above) so it no longer stands at the
-- market stalls' angle.
--
-- The Blacksmith (8e43e86f-…) stood in "Market Stall (Wood)" (5073eb02-…)
-- dressed as a smithy by its `smithy` tag. That asset's frame and tiles fit
-- only the untouched booth, so the turned art is a new asset:
-- tools/structure-art/stalls.py paints client/assets/structures/smithy.png
-- (four 184x240 frames across, three rows of wear, as the stall sheets), with
-- smithy-door.png, smithy-fire.png and smithy-glow.png beside it.
--   * Anchor (76/184, 200/240): the stall's anchor tile centre, in a frame 12
--     px wider each side for the turned booth.
--   * The stall's tiles, measured against the turned plan: footprint L1 R2 T2
--     B0, door tile (2, -1) (the painted door's foot on its centre), stand
--     tile (0, -1), seen through when someone is inside. Its states and their
--     tags are the stall's: open (occupied), closed (unoccupied), open-back
--     and closed-back (back_layer). Its debris slot is the stall's, (8, 22).
--
-- The placement keeps its id, position (752, 624), pin (-2, 0), tags (business,
-- smithy, market_stall), owner, wear and state: only its asset changes. It
-- converts only from the Wood stall at (752, 624); a rerun finds it on the
-- Smithy and changes nothing; anything else (moved, or in other art) fails the
-- migration rather than move a placement nobody checked. The Wood stall stays
-- in the catalog (the Apothecary stands in it). A database without the
-- Blacksmith gets the asset and nothing else.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh runs
-- stop -> migrate -> start. Convergent: a rerun ends in the same place. It
-- writes the Smithy's catalog rows (asset, states, tags, slot, no lights) again
-- as authored here, undoing any editor change to them, as LLM-1241 does for the
-- Inn; it does not write the Blacksmith placement again.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    smithy_art CONSTANT uuid := '36325a9e-5fe5-43c0-b457-721daa683558';
    wood_art   CONSTANT uuid := '5073eb02-6f3f-4191-aced-242d8502d153';
    smithy     CONSTANT uuid := '8e43e86f-29a2-465b-bd51-a54e2bc03c9a';
    smithy_png CONSTANT text := 'res://assets/structures/smithy.png';
    bad integer;
BEGIN
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (smithy_art, 'Smithy', 'structure', 'open', (76.0 / 184.0)::double precision, (200.0 / 240.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            1, 2, 2, 0, 2, -1,
            true, 0, -1, 1, false, 1)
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

    -- The four states, and no others; no lights (the lantern is the client's).
    DELETE FROM asset_state WHERE asset_id = smithy_art AND state NOT IN ('open', 'closed', 'open-back', 'closed-back');
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT smithy_art, v.state, smithy_png, v.src_x, 0, 184, 240, 1, 0
      FROM (VALUES ('open', 0), ('closed', 184), ('open-back', 368), ('closed-back', 552)) AS v(state, src_x)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = smithy_art;

    -- The stall's state tags: the engine's occupancy picks open or closed, and
    -- the client draws the back pictures under the people (world.gd sync_back_layer).
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = smithy_art;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'open' THEN 'occupied' WHEN 'closed' THEN 'unoccupied' ELSE 'back_layer' END
      FROM asset_state s WHERE s.asset_id = smithy_art;

    DELETE FROM asset_slot WHERE asset_id = smithy_art;
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', 8, 22, smithy_art);

    -- The placement, if this database has it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = smithy) THEN
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = smithy AND asset_id IN (wood_art, smithy_art)) THEN
            RAISE EXCEPTION 'LLM-1264: the Blacksmith stands in art other than the Wood stall';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = smithy
                        AND (x, y) IS NOT DISTINCT FROM (752::double precision, 624::double precision)) THEN
            RAISE EXCEPTION 'LLM-1264: the Blacksmith is not at (752, 624), where the Smithy was measured against the village';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = smithy AND current_state IN ('open', 'closed')) THEN
            RAISE EXCEPTION 'LLM-1264: the Blacksmith shows a state the Smithy has not got';
        END IF;
        UPDATE village_object SET asset_id = smithy_art WHERE id = smithy AND asset_id = wood_art;
    END IF;

    -- Checks.
    SELECT count(*) INTO bad FROM asset a
     WHERE a.id = smithy_art
       AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y,
            a.visible_when_inside, a.stand_offset_x, a.stand_offset_y)
           = ('Smithy', 'structure', 'open', (76.0 / 184.0)::double precision, (200.0 / 240.0)::double precision, true, 1,
              1, 2, 2, 0, 2, -1, true, 0, -1);
    IF bad <> 1 THEN
        RAISE EXCEPTION 'LLM-1264: the Smithy asset row is not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s
     WHERE s.asset_id = smithy_art
       AND NOT ((s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                IN (('open', smithy_png, 0, 0, 184, 240, 1, 0::double precision),
                    ('closed', smithy_png, 184, 0, 184, 240, 1, 0::double precision),
                    ('open-back', smithy_png, 368, 0, 184, 240, 1, 0::double precision),
                    ('closed-back', smithy_png, 552, 0, 184, 240, 1, 0::double precision)));
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id = smithy_art) <> 4 THEN
        RAISE EXCEPTION 'LLM-1264: the Smithy states are not as authored';
    END IF;
    SELECT count(*) INTO bad FROM asset_state s JOIN asset_state_tag t ON t.state_id = s.id
     WHERE s.asset_id = smithy_art
       AND (s.state, t.tag) IN (('open', 'occupied'), ('closed', 'unoccupied'), ('open-back', 'back_layer'), ('closed-back', 'back_layer'));
    IF bad <> 4 OR (SELECT count(*) FROM asset_state s JOIN asset_state_tag t ON t.state_id = s.id WHERE s.asset_id = smithy_art) <> 4 THEN
        RAISE EXCEPTION 'LLM-1264: the Smithy state tags are not as authored';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = smithy_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = smithy_art AND (slot_name, offset_x, offset_y) = ('debris', 8, 22)) THEN
        RAISE EXCEPTION 'LLM-1264: the Smithy debris slot is not as authored';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = smithy AND asset_id <> smithy_art) THEN
        RAISE EXCEPTION 'LLM-1264: the Blacksmith is not on the Smithy';
    END IF;
END $$;

COMMIT;
