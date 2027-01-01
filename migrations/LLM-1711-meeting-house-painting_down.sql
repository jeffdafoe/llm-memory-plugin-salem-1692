-- LLM-1711 down: the frames, the anchor, the footprint and the light of the Meeting House as LLM-1303 has
-- them. The old pictures come back with the client of before.

BEGIN;

DO $$
DECLARE
    house_art CONSTANT uuid := 'ff72e4d7-9e03-4405-81ab-1304fbd4549e';
BEGIN
    IF (SELECT count(*) FROM asset_state WHERE asset_id = house_art AND state IN ('default', 'lit')) <> 2 THEN
        RAISE EXCEPTION 'LLM-1711 down: no Meeting House asset with a day and a lit state (LLM-1303 makes it)';
    END IF;
    UPDATE asset
       SET anchor_x = (197.0 / 416.0)::double precision, anchor_y = (407.0 / 512.0)::double precision,
           footprint_left = 5, footprint_right = 5, footprint_top = 8, footprint_bottom = 1
     WHERE id = house_art;
    UPDATE asset_state s SET src_x = v.x, src_y = v.y, src_w = v.w, src_h = v.h
      FROM (VALUES ('default', 0, 0, 416, 512), ('lit', 416, 0, 416, 512)) v (state, x, y, w, h)
     WHERE s.asset_id = house_art AND s.state = v.state;
    UPDATE asset_state_light l SET offset_x = -21, pair_offset_x = 60
      FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = house_art AND s.state = 'lit';
    IF NOT FOUND THEN
        RAISE EXCEPTION 'LLM-1711 down: the lit Meeting House has no light (LLM-1303 makes it)';
    END IF;
END $$;

COMMIT;
