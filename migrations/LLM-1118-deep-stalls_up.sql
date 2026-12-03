-- LLM-1118: deeper, furnished market stalls, drawn in two layers with the
-- keeper between them: Market Stall (Wood), (Tiled) and (Fancy).
--
-- Jeff (2026-12-02): the painted stalls (LLM-968h) looked sterile and not
-- deep enough. The client drew the whole stall over the keeper, so the booth
-- had to be hollow (no floor, no back wall, no shelves) and could not grow
-- deeper without its back post crossing the keeper. tools/tree-art/stalls.py
-- now paints each stall's sheet as three 128x240 frames: the open booth's
-- front (counters, goods, front posts, roof), the closed booth, and the open
-- booth's inside (an earth floor, an end wall and a back wall with a door in
-- the keeper's column, shelves and stock). The client (world.gd
-- sync_back_layer) draws a state's back layer, the state "<state>-back"
-- tagged back_layer, as a node of its own sorting half a tile in front of
-- the stand tile: over the inside, then the keeper, then the front.
--
-- ASSETS (the three, live-only), the same on all three:
--   anchor_y 100/120: the frames grew from 224 to 240 px tall (the eaves
--   rose to clear the tallest hat), and the art moved 16 px down in them, so
--   the anchor stays on the same point of the art and in the world; nothing
--   placed moves;
--   state open (x 0) and closed (x 128): 128x240 now, their tags unchanged
--   (open occupied, closed unoccupied);
--   state open-back (x 256, 128x240), tagged back_layer, new: the open
--   booth's inside. No other state of these assets has a back layer: the
--   closed booth's shutters hide its inside.
-- Unchanged and checked: render_scale 1, anchor_x 0.5, the 3x3 footprint
-- (the deeper booth still fits it), door (0, -2), stand (0, -1),
-- visible_when_inside, the debris slot.
--
-- The sort point assumes every placement sits on its anchor tile's centre
-- (LLM-968h snapped the five stalls there and refuses any other placement on
-- these assets); this checks they still do.
--
-- Each stall asset that exists is set, then checked both ways (states,
-- tags) or exactly (columns, placements); any difference fails the
-- migration. ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs
-- stop -> migrate -> start. Convergent: a rerun ends in the same place and
-- repairs a hand edit.

BEGIN;

-- Hold off any other catalog or placement writer (the editor) between the
-- presence check and the checks below.
LOCK TABLE asset, asset_state, asset_state_tag, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1118_stall (asset_id uuid PRIMARY KEY, sheet text) ON COMMIT DROP;
    INSERT INTO llm1118_stall VALUES
        ('5073eb02-6f3f-4191-aced-242d8502d153', 'res://assets/trees/stall-wood.png'),    -- Market Stall (Wood)
        ('80c83812-f661-4f1d-8b70-99a5449814b2', 'res://assets/trees/stall-tiled.png'),   -- Market Stall (Tiled)
        ('ab66597b-cf67-4a7a-a48f-d0fbc36117a4', 'res://assets/trees/stall-fancy.png');   -- Market Stall (Fancy)
    DELETE FROM llm1118_stall v WHERE NOT EXISTS (SELECT 1 FROM asset WHERE id = v.asset_id);
    IF NOT EXISTS (SELECT 1 FROM llm1118_stall) THEN
        RETURN;
    END IF;

    CREATE TEMP TABLE llm1118_state ON COMMIT DROP AS
    SELECT v.asset_id, s.state, v.sheet, s.src_x, 0 AS src_y, 128 AS src_w, 240 AS src_h, 1 AS frame_count,
           0::double precision AS frame_rate, s.tag
      FROM llm1118_stall v
     CROSS JOIN (VALUES ('open', 0, 'occupied'), ('closed', 128, 'unoccupied'), ('open-back', 256, 'back_layer'))
           s(state, src_x, tag);

    UPDATE asset a
       SET anchor_y = 100.0::double precision / 120
      FROM llm1118_stall v
     WHERE a.id = v.asset_id;
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate
      FROM llm1118_state
     WHERE state = 'open-back'
    ON CONFLICT (asset_id, state) DO NOTHING;
    UPDATE asset_state s
       SET sheet = v.sheet, src_x = v.src_x, src_y = v.src_y, src_w = v.src_w, src_h = v.src_h,
           frame_count = v.frame_count, frame_rate = v.frame_rate
      FROM llm1118_state v
     WHERE s.asset_id = v.asset_id AND s.state = v.state;
    -- The back layer's tag, and nothing else on it.
    DELETE FROM asset_state_tag t USING asset_state s, llm1118_stall v
     WHERE t.state_id = s.id AND s.asset_id = v.asset_id AND s.state = 'open-back' AND t.tag <> 'back_layer';
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'back_layer'
      FROM asset_state s JOIN llm1118_stall v ON v.asset_id = s.asset_id
     WHERE s.state = 'open-back'
       AND NOT EXISTS (SELECT 1 FROM asset_state_tag t WHERE t.state_id = s.id AND t.tag = 'back_layer');

    SELECT count(*) INTO bad FROM (
        (SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1118_state
         EXCEPT
         SELECT s.asset_id, s.state::text, s.sheet::text, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1118_stall v ON v.asset_id = s.asset_id)
        UNION ALL
        (SELECT s.asset_id, s.state::text, s.sheet::text, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1118_stall v ON v.asset_id = s.asset_id
         EXCEPT
         SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1118_state)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1118: % stall state rows differ from the authored values', bad;
    END IF;
    SELECT count(*) INTO bad FROM (
        (SELECT asset_id, state, tag FROM llm1118_state
         EXCEPT
         SELECT s.asset_id, s.state::text, t.tag::text
           FROM asset_state s JOIN llm1118_stall v ON v.asset_id = s.asset_id JOIN asset_state_tag t ON t.state_id = s.id)
        UNION ALL
        (SELECT s.asset_id, s.state::text, t.tag::text
           FROM asset_state s JOIN llm1118_stall v ON v.asset_id = s.asset_id JOIN asset_state_tag t ON t.state_id = s.id
         EXCEPT
         SELECT asset_id, state, tag FROM llm1118_state)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1118: % stall state tags differ from open occupied / closed unoccupied / open-back back_layer', bad;
    END IF;
    SELECT count(*) INTO bad FROM asset a JOIN llm1118_stall v ON v.asset_id = a.id
     WHERE (a.render_scale, a.anchor_x, a.anchor_y, a.footprint_left, a.footprint_right, a.footprint_top,
            a.footprint_bottom, a.door_offset_x, a.door_offset_y, a.stand_offset_x, a.stand_offset_y,
            a.visible_when_inside)
           IS DISTINCT FROM (1::double precision, 0.5::double precision, 100.0::double precision / 120, 1, 1, 2, 0,
                             0, -2, 0, -1, true);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1118: % stall asset(s) differ from the authored columns', bad;
    END IF;
    -- Every placement on the three sits on its anchor tile's centre (the
    -- back layer's sort point assumes it) and shows open or closed.
    SELECT count(*) INTO bad FROM village_object o JOIN llm1118_stall v ON v.asset_id = o.asset_id
     WHERE o.x <> floor(o.x / 32) * 32 + 16 OR o.y <> floor(o.y / 32) * 32 + 16
        OR o.current_state IS NULL OR o.current_state NOT IN ('open', 'closed');
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1118: % stall placement(s) off their tile centre or not open/closed', bad;
    END IF;
END $$;

COMMIT;
