-- LLM-1273 down: House West (Small)'s catalog rows back as LLM-1259 set them,
-- for the house with the 30-deep gable end: two 240x232 frames, the anchor
-- (146, 168), the light pair 17 px each side of (6, -24), the debris slot at
-- (10, 26). The art itself comes back with the code revert. Converts only from
-- what LLM-1273 set; a rerun changes nothing; anything else fails the checks.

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

    UPDATE asset SET anchor_x = (146.0 / 240.0)::double precision, anchor_y = (168.0 / 232.0)::double precision
     WHERE id = house_art
       AND (anchor_x, anchor_y) = ((144.0 / 256.0)::double precision, (181.0 / 256.0)::double precision);

    UPDATE asset_state SET src_x = 0, src_w = 240, src_h = 232
     WHERE asset_id = house_art AND state = 'default' AND (src_x, src_y, src_w, src_h) = (0, 0, 256, 256);
    UPDATE asset_state SET src_x = 240, src_w = 240, src_h = 232
     WHERE asset_id = house_art AND state = 'lit' AND (src_x, src_y, src_w, src_h) = (256, 0, 256, 256);

    SELECT id INTO lit FROM asset_state WHERE asset_id = house_art AND state = 'lit';
    IF lit IS NULL THEN
        RAISE EXCEPTION 'LLM-1273 down: House West (Small) has no lit state';
    END IF;
    UPDATE asset_state_light SET offset_x = 6, offset_y = -24
     WHERE state_id = lit AND (offset_x, offset_y, pair_offset_x) = (12, -17, 17);

    UPDATE asset_slot SET offset_x = 10, offset_y = 26
     WHERE asset_id = house_art AND slot_name = 'debris' AND (offset_x, offset_y) = (16, 33);

    -- As LLM-1259 set them, the same checks the up makes on its own values.
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = house_art
                    AND (anchor_x, anchor_y) = ((146.0 / 240.0)::double precision, (168.0 / 232.0)::double precision)
                    AND (footprint_left, footprint_right, footprint_top, footprint_bottom) = (2, 2, 4, 1)
                    AND (door_offset_x, door_offset_y) = (-2, 0) AND render_scale = 1) THEN
        RAISE EXCEPTION 'LLM-1273 down: the House West (Small) asset row is not as LLM-1259 set it';
    END IF;
    IF (SELECT count(*) FROM asset_state s WHERE s.asset_id = house_art) <> 2
       OR (SELECT count(*) FROM asset_state s
            WHERE (s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
                  IN ((house_art, 'default', 'res://assets/structures/house_west_small.png', 0, 0, 240, 232, 1, 0),
                      (house_art, 'lit', 'res://assets/structures/house_west_small.png', 240, 0, 240, 232, 1, 0))) <> 2 THEN
        RAISE EXCEPTION 'LLM-1273 down: the House West (Small) states are not the two 240x232 frames';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                       AND (offset_x, offset_y, pair_offset_x, color, radius) = (6, -24, 17, '#FFB872', 100)) THEN
        RAISE EXCEPTION 'LLM-1273 down: the House West (Small) light pair is not as LLM-1259 set it';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = house_art) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = house_art AND slot_name = 'debris'
                       AND (offset_x, offset_y) = (10, 26)) THEN
        RAISE EXCEPTION 'LLM-1273 down: the House West (Small) debris slot is not as LLM-1259 set it';
    END IF;
END $$;

COMMIT;
