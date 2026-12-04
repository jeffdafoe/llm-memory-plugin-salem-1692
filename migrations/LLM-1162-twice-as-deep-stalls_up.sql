-- LLM-1162: market stalls twice as deep, with the keeper's door on the side
-- facing the viewer: Market Stall (Wood), (Tiled) and (Fancy).
--
-- Wendy found the painted stalls too narrow: the side wall was only 16 pack px
-- deep, so a stall read as a slice of a building. tools/tree-art/stalls.py now
-- paints it 32 deep, its back half boarded with a door in it. Each sheet is
-- four 160x240 frames: the open front, the closed front, the open inside and
-- the closed side wall. Open and closed both have a back layer now (LLM-1118's
-- "<state>-back", tagged back_layer), so a keeper at the door is drawn over
-- the boards and under the roof.
--
-- ASSETS (the three, live-only), the same on all three:
--   anchor_x 32/80 (the frames grew to the right; the anchor stays on the same
--   point of the art and in the world, so nothing placed moves);
--   footprint left 1, right 2, top 2, bottom 0 (4 x 3; right was 1);
--   door (2, -1), on the footprint's east edge, so buildWalkGrid opens it
--   east: it is the booth's one walkable tile and a dead end, because standing
--   on it counts as inside (a tile people could cut across would open the
--   stall to passers-by);
--   states open (x 0), closed (x 160), open-back (x 320), closed-back (x 480,
--   new), 160x240;
--   the debris slot (8, 22), in front of the near corner, clear of the door.
-- Unchanged and checked: render_scale 1, anchor_y 100/120, stand (0, -1),
-- visible_when_inside, the tags.
--
-- PLACEMENTS do not move. Checked against the live map with the engine's
-- walk-grid rules (2026-12-03): at all five stalls the new column is free, the
-- door and the tile outside it can be reached, and nothing else in the village
-- stops being reachable. Any other placement makes this refuse.
--
-- A keeper inside a stall at deploy stays inside (the old door tile is still in
-- the footprint) and leaves over its north edge once; after that they use the
-- new door.
--
-- Any difference from the authored rows fails the migration. ENGINE-OWNED data
-- (the catalog), read at boot; deploy.sh runs stop -> migrate -> start.
-- Convergent: a rerun ends in the same place and repairs a hand edit.

BEGIN;

-- Hold off any other catalog or placement writer (the editor) between the
-- presence check and the checks below.
LOCK TABLE asset, asset_state, asset_state_tag, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1162_stall (asset_id uuid PRIMARY KEY, sheet text) ON COMMIT DROP;
    INSERT INTO llm1162_stall VALUES
        ('5073eb02-6f3f-4191-aced-242d8502d153', 'res://assets/trees/stall-wood.png'),    -- Market Stall (Wood)
        ('80c83812-f661-4f1d-8b70-99a5449814b2', 'res://assets/trees/stall-tiled.png'),   -- Market Stall (Tiled)
        ('ab66597b-cf67-4a7a-a48f-d0fbc36117a4', 'res://assets/trees/stall-fancy.png');   -- Market Stall (Fancy)
    DELETE FROM llm1162_stall v WHERE NOT EXISTS (SELECT 1 FROM asset WHERE id = v.asset_id);
    IF NOT EXISTS (SELECT 1 FROM llm1162_stall) THEN
        RETURN;
    END IF;

    -- The five stalls on the tiles that were checked, each on its tile's
    -- centre and open or closed: the footprint grows, so any other placement
    -- is ground nobody looked at.
    CREATE TEMP TABLE llm1162_place (id uuid PRIMARY KEY, asset_id uuid, tx integer, ty integer) ON COMMIT DROP;
    INSERT INTO llm1162_place VALUES
        ('8e43e86f-29a2-465b-bd51-a54e2bc03c9a', '5073eb02-6f3f-4191-aced-242d8502d153', 23, 19),    -- Blacksmith
        ('019dc1d5-3fe1-76fe-bc39-5d554b9bc61c', '5073eb02-6f3f-4191-aced-242d8502d153', 46, 10),    -- PW Apothecary
        ('019d79ef-d9df-7f74-b155-4b413d04c1bd', '80c83812-f661-4f1d-8b70-99a5449814b2', 35, 12),    -- General Store
        ('019e1390-0639-7bf6-8b66-08f95414079c', '80c83812-f661-4f1d-8b70-99a5449814b2', -30, -58),  -- James Farm
        ('019e138d-724b-75d8-9374-9d931ebc93cd', 'ab66597b-cf67-4a7a-a48f-d0fbc36117a4', -18, -69);  -- Ellis Farm
    SELECT count(*) INTO bad FROM village_object o JOIN llm1162_stall v ON v.asset_id = o.asset_id
     WHERE o.current_state IS NULL OR o.current_state NOT IN ('open', 'closed')
        OR NOT EXISTS (SELECT 1 FROM llm1162_place p
                        WHERE p.id = o.id AND p.asset_id = o.asset_id
                          AND o.x = p.tx * 32 + 16 AND o.y = p.ty * 32 + 16);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162: % stall placement(s) not among the five checked stalls on their tiles, open or closed', bad;
    END IF;

    CREATE TEMP TABLE llm1162_state ON COMMIT DROP AS
    SELECT v.asset_id, s.state, v.sheet, s.src_x, 0 AS src_y, s.src_w, 240 AS src_h, 1 AS frame_count,
           0::double precision AS frame_rate, s.tag
      FROM llm1162_stall v
     CROSS JOIN (VALUES ('open', 0, 160, 'occupied'), ('closed', 160, 160, 'unoccupied'),
                        ('open-back', 320, 160, 'back_layer'), ('closed-back', 480, 160, 'back_layer'))
           s(state, src_x, src_w, tag);

    UPDATE asset a
       SET anchor_x = 32.0::double precision / 80, footprint_right = 2, door_offset_x = 2, door_offset_y = -1
      FROM llm1162_stall v
     WHERE a.id = v.asset_id;
    UPDATE asset_slot sl SET offset_x = 8, offset_y = 22
      FROM llm1162_stall v
     WHERE sl.asset_id = v.asset_id AND sl.slot_name = 'debris';
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate
      FROM llm1162_state
     WHERE state = 'closed-back'
    ON CONFLICT (asset_id, state) DO NOTHING;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'back_layer'
      FROM asset_state s JOIN llm1162_stall v ON v.asset_id = s.asset_id
     WHERE s.state = 'closed-back'
       AND NOT EXISTS (SELECT 1 FROM asset_state_tag g WHERE g.state_id = s.id AND g.tag = 'back_layer');
    UPDATE asset_state s
       SET sheet = v.sheet, src_x = v.src_x, src_y = v.src_y, src_w = v.src_w, src_h = v.src_h,
           frame_count = v.frame_count, frame_rate = v.frame_rate
      FROM llm1162_state v
     WHERE s.asset_id = v.asset_id AND s.state = v.state;

    -- States and tags both ways, the columns, the slot.
    SELECT count(*) INTO bad FROM (
        (SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1162_state
         EXCEPT
         SELECT s.asset_id, s.state::text, s.sheet::text, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1162_stall v ON v.asset_id = s.asset_id)
        UNION ALL
        (SELECT s.asset_id, s.state::text, s.sheet::text, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1162_stall v ON v.asset_id = s.asset_id
         EXCEPT
         SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1162_state)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162: % stall state rows differ from the authored values', bad;
    END IF;
    SELECT count(*) INTO bad FROM (
        (SELECT asset_id, state, tag FROM llm1162_state
         EXCEPT
         SELECT s.asset_id, s.state::text, g.tag::text
           FROM asset_state s JOIN llm1162_stall v ON v.asset_id = s.asset_id JOIN asset_state_tag g ON g.state_id = s.id)
        UNION ALL
        (SELECT s.asset_id, s.state::text, g.tag::text
           FROM asset_state s JOIN llm1162_stall v ON v.asset_id = s.asset_id JOIN asset_state_tag g ON g.state_id = s.id
         EXCEPT
         SELECT asset_id, state, tag FROM llm1162_state)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162: % stall state tags differ from the authored ones', bad;
    END IF;
    SELECT count(*) INTO bad FROM asset a JOIN llm1162_stall v ON v.asset_id = a.id
     WHERE (a.render_scale, a.anchor_x, a.anchor_y, a.footprint_left, a.footprint_right, a.footprint_top,
            a.footprint_bottom, a.door_offset_x, a.door_offset_y, a.stand_offset_x, a.stand_offset_y,
            a.visible_when_inside)
           IS DISTINCT FROM (1::double precision, 32.0::double precision / 80, 100.0::double precision / 120, 1, 2, 2, 0,
                             2, -1, 0, -1, true);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162: % stall asset(s) differ from the authored columns', bad;
    END IF;
    SELECT count(*) INTO bad FROM llm1162_stall v
     WHERE NOT EXISTS (SELECT 1 FROM asset_slot sl WHERE sl.asset_id = v.asset_id AND sl.slot_name = 'debris'
                                                     AND sl.offset_x = 8 AND sl.offset_y = 22);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1162: % stall asset(s) without their debris slot at (8, 22)', bad;
    END IF;
END $$;

COMMIT;
