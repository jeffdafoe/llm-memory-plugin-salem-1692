-- LLM-1162 down: the market stalls back as LLM-1118 left them: 128x240 frames,
-- anchor_x 0.5, a 3 x 3 footprint, the door at the back (0, -2), no
-- closed-back state, the debris slot at (40, -8). This matches the LLM-1118
-- art; revert the sheets in client/assets/trees with it. Convergent.

BEGIN;

-- Hold off any other catalog or placement writer (the editor) between the
-- presence check and the checks below.
LOCK TABLE asset, asset_state, asset_state_tag, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1162_down_stall (asset_id uuid PRIMARY KEY, sheet text) ON COMMIT DROP;
    INSERT INTO llm1162_down_stall VALUES
        ('5073eb02-6f3f-4191-aced-242d8502d153', 'res://assets/trees/stall-wood.png'),    -- Market Stall (Wood)
        ('80c83812-f661-4f1d-8b70-99a5449814b2', 'res://assets/trees/stall-tiled.png'),   -- Market Stall (Tiled)
        ('ab66597b-cf67-4a7a-a48f-d0fbc36117a4', 'res://assets/trees/stall-fancy.png');   -- Market Stall (Fancy)
    DELETE FROM llm1162_down_stall v WHERE NOT EXISTS (SELECT 1 FROM asset WHERE id = v.asset_id);
    IF NOT EXISTS (SELECT 1 FROM llm1162_down_stall) THEN
        RETURN;
    END IF;

    SELECT count(*) INTO bad FROM village_object o JOIN llm1162_down_stall v ON v.asset_id = o.asset_id
     WHERE o.current_state = 'closed-back';
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162 down: % stall placement(s) on state closed-back', bad;
    END IF;

    CREATE TEMP TABLE llm1162_down_state ON COMMIT DROP AS
    SELECT v.asset_id, s.state, v.sheet, s.src_x, 0 AS src_y, s.src_w, 240 AS src_h, 1 AS frame_count,
           0::double precision AS frame_rate, s.tag
      FROM llm1162_down_stall v
     CROSS JOIN (VALUES ('open', 0, 128, 'occupied'), ('closed', 128, 128, 'unoccupied'), ('open-back', 256, 128, 'back_layer'))
           s(state, src_x, src_w, tag);

    UPDATE asset a
       SET anchor_x = 0.5, footprint_right = 1, door_offset_x = 0, door_offset_y = -2
      FROM llm1162_down_stall v
     WHERE a.id = v.asset_id;
    UPDATE asset_slot sl SET offset_x = 40, offset_y = -8
      FROM llm1162_down_stall v
     WHERE sl.asset_id = v.asset_id AND sl.slot_name = 'debris';
    DELETE FROM asset_state_tag g USING asset_state s, llm1162_down_stall v
     WHERE g.state_id = s.id AND s.asset_id = v.asset_id AND s.state = 'closed-back';
    DELETE FROM asset_state s USING llm1162_down_stall v
     WHERE s.asset_id = v.asset_id AND s.state = 'closed-back';
    UPDATE asset_state s
       SET sheet = v.sheet, src_x = v.src_x, src_y = v.src_y, src_w = v.src_w, src_h = v.src_h,
           frame_count = v.frame_count, frame_rate = v.frame_rate
      FROM llm1162_down_state v
     WHERE s.asset_id = v.asset_id AND s.state = v.state;

    -- States and tags both ways, the columns, the slot.
    SELECT count(*) INTO bad FROM (
        (SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1162_down_state
         EXCEPT
         SELECT s.asset_id, s.state::text, s.sheet::text, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1162_down_stall v ON v.asset_id = s.asset_id)
        UNION ALL
        (SELECT s.asset_id, s.state::text, s.sheet::text, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1162_down_stall v ON v.asset_id = s.asset_id
         EXCEPT
         SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1162_down_state)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162 down: % stall state rows differ from the authored values', bad;
    END IF;
    SELECT count(*) INTO bad FROM (
        (SELECT asset_id, state, tag FROM llm1162_down_state
         EXCEPT
         SELECT s.asset_id, s.state::text, g.tag::text
           FROM asset_state s JOIN llm1162_down_stall v ON v.asset_id = s.asset_id JOIN asset_state_tag g ON g.state_id = s.id)
        UNION ALL
        (SELECT s.asset_id, s.state::text, g.tag::text
           FROM asset_state s JOIN llm1162_down_stall v ON v.asset_id = s.asset_id JOIN asset_state_tag g ON g.state_id = s.id
         EXCEPT
         SELECT asset_id, state, tag FROM llm1162_down_state)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162 down: % stall state tags differ from the authored ones', bad;
    END IF;
    SELECT count(*) INTO bad FROM asset a JOIN llm1162_down_stall v ON v.asset_id = a.id
     WHERE (a.render_scale, a.anchor_x, a.anchor_y, a.footprint_left, a.footprint_right, a.footprint_top,
            a.footprint_bottom, a.door_offset_x, a.door_offset_y, a.stand_offset_x, a.stand_offset_y,
            a.visible_when_inside)
           IS DISTINCT FROM (1::double precision, 0.5::double precision, 100.0::double precision / 120, 1, 1, 2, 0,
                             0, -2, 0, -1, true);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162 down: % stall asset(s) differ from the authored columns', bad;
    END IF;
    SELECT count(*) INTO bad FROM llm1162_down_stall v
     WHERE NOT EXISTS (SELECT 1 FROM asset_slot sl WHERE sl.asset_id = v.asset_id AND sl.slot_name = 'debris'
                                                     AND sl.offset_x = 40 AND sl.offset_y = -8);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162 down: % stall asset(s) without their debris slot at (40, -8)', bad;
    END IF;
END $$;

COMMIT;
