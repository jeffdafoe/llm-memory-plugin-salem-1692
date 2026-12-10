-- LLM-1273: House West (Small) is widened. Beside a villager the LLM-1259
-- house read as a shed ("way too small to fit 2 or 3 people", Jeff,
-- 2026-12-10). tools/structure-art/house.py repaints it with the west gable end
-- 44 deep instead of 30 and the roof raised to stay steep (the ridge 32 over
-- the eaves instead of 24: a rise of 32 over 22, a little shallower than 24
-- over 15); the south wall is unchanged. The plan is now
-- about 18 by 16 feet, a one-room hall for a family. Jeff chose this over a
-- longer south wall: seen from above at this angle the extra depth reads as
-- height, so the house looks bigger.
--
-- The house grows evenly about the middle of its ground plan, which stays the
-- anchor and stays where each placement stands, so nothing in the village
-- moves. What changes in the catalog:
--   * Frames: two 256x256 frames (default, lit) in house_west_small.png
--     instead of 240x232, the room the taller roof needs.
--   * Anchor: the plan's middle is now frame px (144, 181) of 256x256 (was
--     (146, 168) of 240x232).
--   * The lit state's light pair moves with the casements, which come 6 px
--     right and 7 down from the anchor: 17 px each side of (12, -17) (was
--     (6, -24)).
--   * The debris slot moves the same way, to stay in the yard before the south
--     wall: (16, 33) (was (10, 26)).
-- What holds, measured against the new art's solid pixels the way LLM-1259
-- measured the old: the footprint L2 R2 T4 B1 (the chimney's top now reaches
-- the row above it, as a tip of it did before), the door tile (-2, 0) and the
-- visitors' pin (-3, 1) on the placements (the door keeps its place from the
-- anchor). Nothing stands within the new art at either home.
--
-- Each part converts only from what LLM-1259 set; a rerun finds the new values
-- and changes nothing; anything else (edited since) fails the checks at the
-- end. A database without the asset is left alone. ENGINE-OWNED data (the
-- catalog), read at boot; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_light, asset_slot IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art CONSTANT uuid := '247ac978-d75a-44c9-8287-4aa6c0840d8d';
    lit integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = house_art) THEN
        RETURN;
    END IF;

    -- The anchor: the ground plan's middle in the new frame.
    UPDATE asset SET (anchor_x, anchor_y) = ((144.0 / 256.0)::double precision, (181.0 / 256.0)::double precision)
     WHERE id = house_art
       AND (anchor_x, anchor_y) = ((146.0 / 240.0)::double precision, (168.0 / 232.0)::double precision);

    -- The frames.
    UPDATE asset_state SET src_x = 0, src_w = 256, src_h = 256
     WHERE asset_id = house_art AND state = 'default' AND (src_x, src_y, src_w, src_h) = (0, 0, 240, 232);
    UPDATE asset_state SET src_x = 256, src_w = 256, src_h = 256
     WHERE asset_id = house_art AND state = 'lit' AND (src_x, src_y, src_w, src_h) = (240, 0, 240, 232);

    -- The lit state's light. state_id is the table's primary key: one light
    -- per state.
    SELECT id INTO lit FROM asset_state WHERE asset_id = house_art AND state = 'lit';
    IF lit IS NULL THEN
        RAISE EXCEPTION 'LLM-1273: House West (Small) has no lit state';
    END IF;
    UPDATE asset_state_light SET offset_x = 12, offset_y = -17
     WHERE state_id = lit AND (offset_x, offset_y, pair_offset_x) = (6, -24, 17);

    -- The debris slot.
    UPDATE asset_slot SET offset_x = 16, offset_y = 33
     WHERE asset_id = house_art AND slot_name = 'debris' AND (offset_x, offset_y) = (10, 26);

    -- As authored, whichever way the run went.
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = house_art
                    AND (anchor_x, anchor_y) = ((144.0 / 256.0)::double precision, (181.0 / 256.0)::double precision)
                    AND (footprint_left, footprint_right, footprint_top, footprint_bottom) = (2, 2, 4, 1)
                    AND (door_offset_x, door_offset_y) = (-2, 0) AND render_scale = 1) THEN
        RAISE EXCEPTION 'LLM-1273: the House West (Small) asset row is not as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state s WHERE s.asset_id = house_art) <> 2
       OR (SELECT count(*) FROM asset_state s
            WHERE (s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                  IN ((house_art, 'default', 'res://assets/structures/house_west_small.png', 0, 0, 256, 256, 1, 0),
                      (house_art, 'lit', 'res://assets/structures/house_west_small.png', 256, 0, 256, 256, 1, 0))) <> 2 THEN
        RAISE EXCEPTION 'LLM-1273: the House West (Small) states are not the two 256x256 frames';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                       AND (offset_x, offset_y, pair_offset_x, color, radius) = (12, -17, 17, '#FFB872', 100)) THEN
        RAISE EXCEPTION 'LLM-1273: House West (Small) does not have exactly its light pair on the lit state as authored';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = house_art AND slot_name = 'debris'
                       AND (offset_x, offset_y) = (16, 33)) THEN
        RAISE EXCEPTION 'LLM-1273: House West (Small) has not exactly its debris slot at (16, 33)';
    END IF;
END $$;

COMMIT;
