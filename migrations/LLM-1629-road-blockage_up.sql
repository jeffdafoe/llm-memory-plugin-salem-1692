-- LLM-1629: what lies on a closed road to another village.
--
-- 24 things: a washout, a snowdrift, a mire and the growth over a road that was never open,
-- each for a road from north to south and from west to east, and 1 to 3 tiles wide. And the
-- stumps that stay beside a road when its growth has been cut.
--
-- The engine places and removes them (engine/sim/road_blockage.go) and knows them by these
-- ids: the last three digits are the kind (1 washout, 2 snowdrift, 3 mire, 4 growth), the way
-- of the road (1 north to south, 2 west to east) and its width. Each is an obstacle as wide
-- as the road and three tiles along it. Nobody can place one in the editor, whose list leaves
-- out the category "road-blockage".
--
-- The art is ours: tools/landscape-art/road_blockage.py makes the sheets, and its --check
-- compares the rows of llm1629_state with them. mx, my is the pixel of a frame that lies on
-- the middle of the closed place. A state of a season has the tag that the engine looks for
-- (engine/sim/season_art.go). Washout and mire lie on the ground, under everybody's feet
-- (z_index 1); the drift and the growth stand among the people and the trees (10).
--
-- asset / asset_state are reference data, read when the engine starts. Rerun-safe.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag IN SHARE ROW EXCLUSIVE MODE;

CREATE TEMP TABLE llm1629_state (id uuid, state text, kind text, x integer, y integer, w integer, h integer, mx integer, my integer,
                                 PRIMARY KEY (id, state)) ON COMMIT DROP;
INSERT INTO llm1629_state VALUES
('16290000-0000-4000-8000-000000000113', 'default', 'washout', 0, 0, 300, 190, 150, 96),
('16290000-0000-4000-8000-000000000112', 'default', 'washout', 302, 0, 268, 190, 134, 96),
('16290000-0000-4000-8000-000000000111', 'default', 'washout', 572, 0, 236, 190, 118, 96),
('16290000-0000-4000-8000-000000000113', 'winter-snowy', 'washout', 0, 192, 300, 190, 150, 96),
('16290000-0000-4000-8000-000000000112', 'winter-snowy', 'washout', 302, 192, 268, 190, 134, 96),
('16290000-0000-4000-8000-000000000111', 'winter-snowy', 'washout', 572, 192, 236, 190, 118, 96),
('16290000-0000-4000-8000-000000000123', 'default', 'washout', 0, 384, 175, 220, 88, 110),
('16290000-0000-4000-8000-000000000122', 'default', 'washout', 177, 384, 175, 188, 88, 94),
('16290000-0000-4000-8000-000000000121', 'default', 'washout', 354, 384, 175, 156, 88, 78),
('16290000-0000-4000-8000-000000000123', 'winter-snowy', 'washout', 0, 606, 175, 220, 88, 110),
('16290000-0000-4000-8000-000000000122', 'winter-snowy', 'washout', 177, 606, 175, 188, 88, 94),
('16290000-0000-4000-8000-000000000121', 'winter-snowy', 'washout', 354, 606, 175, 156, 88, 78),
('16290000-0000-4000-8000-000000000213', 'default', 'snowdrift', 0, 0, 300, 170, 150, 95),
('16290000-0000-4000-8000-000000000212', 'default', 'snowdrift', 302, 0, 268, 170, 134, 95),
('16290000-0000-4000-8000-000000000211', 'default', 'snowdrift', 572, 0, 236, 170, 118, 95),
('16290000-0000-4000-8000-000000000213', 'winter-snowy', 'snowdrift', 0, 172, 300, 170, 150, 95),
('16290000-0000-4000-8000-000000000212', 'winter-snowy', 'snowdrift', 302, 172, 268, 170, 134, 95),
('16290000-0000-4000-8000-000000000211', 'winter-snowy', 'snowdrift', 572, 172, 236, 170, 118, 95),
('16290000-0000-4000-8000-000000000223', 'default', 'snowdrift', 0, 344, 145, 220, 72, 110),
('16290000-0000-4000-8000-000000000222', 'default', 'snowdrift', 147, 344, 145, 188, 72, 94),
('16290000-0000-4000-8000-000000000221', 'default', 'snowdrift', 294, 344, 145, 156, 72, 78),
('16290000-0000-4000-8000-000000000223', 'winter-snowy', 'snowdrift', 0, 566, 145, 220, 72, 110),
('16290000-0000-4000-8000-000000000222', 'winter-snowy', 'snowdrift', 147, 566, 145, 188, 72, 94),
('16290000-0000-4000-8000-000000000221', 'winter-snowy', 'snowdrift', 294, 566, 145, 156, 72, 78),
('16290000-0000-4000-8000-000000000313', 'default', 'mire', 0, 0, 300, 183, 150, 94),
('16290000-0000-4000-8000-000000000312', 'default', 'mire', 302, 0, 268, 183, 134, 94),
('16290000-0000-4000-8000-000000000311', 'default', 'mire', 572, 0, 236, 183, 118, 94),
('16290000-0000-4000-8000-000000000313', 'winter-snowy', 'mire', 0, 185, 300, 183, 150, 94),
('16290000-0000-4000-8000-000000000312', 'winter-snowy', 'mire', 302, 185, 268, 183, 134, 94),
('16290000-0000-4000-8000-000000000311', 'winter-snowy', 'mire', 572, 185, 236, 183, 118, 94),
('16290000-0000-4000-8000-000000000323', 'default', 'mire', 0, 370, 172, 220, 84, 110),
('16290000-0000-4000-8000-000000000322', 'default', 'mire', 174, 370, 172, 188, 84, 94),
('16290000-0000-4000-8000-000000000321', 'default', 'mire', 348, 370, 172, 156, 84, 78),
('16290000-0000-4000-8000-000000000323', 'winter-snowy', 'mire', 0, 592, 172, 220, 84, 110),
('16290000-0000-4000-8000-000000000322', 'winter-snowy', 'mire', 174, 592, 172, 188, 84, 94),
('16290000-0000-4000-8000-000000000321', 'winter-snowy', 'mire', 348, 592, 172, 156, 84, 78),
('16290000-0000-4000-8000-000000000413', 'default', 'growth', 0, 0, 300, 225, 150, 145),
('16290000-0000-4000-8000-000000000412', 'default', 'growth', 302, 0, 268, 225, 134, 145),
('16290000-0000-4000-8000-000000000411', 'default', 'growth', 572, 0, 236, 225, 118, 145),
('16290000-0000-4000-8000-000000000413', 'autumn', 'growth', 0, 227, 300, 225, 150, 145),
('16290000-0000-4000-8000-000000000412', 'autumn', 'growth', 302, 227, 268, 225, 134, 145),
('16290000-0000-4000-8000-000000000411', 'autumn', 'growth', 572, 227, 236, 225, 118, 145),
('16290000-0000-4000-8000-000000000413', 'winter', 'growth', 0, 454, 300, 225, 150, 145),
('16290000-0000-4000-8000-000000000412', 'winter', 'growth', 302, 454, 268, 225, 134, 145),
('16290000-0000-4000-8000-000000000411', 'winter', 'growth', 572, 454, 236, 225, 118, 145),
('16290000-0000-4000-8000-000000000413', 'winter-snowy', 'growth', 0, 681, 300, 225, 150, 145),
('16290000-0000-4000-8000-000000000412', 'winter-snowy', 'growth', 302, 681, 268, 225, 134, 145),
('16290000-0000-4000-8000-000000000411', 'winter-snowy', 'growth', 572, 681, 236, 225, 118, 145),
('16290000-0000-4000-8000-000000000423', 'default', 'growth', 0, 908, 162, 220, 80, 110),
('16290000-0000-4000-8000-000000000422', 'default', 'growth', 164, 908, 162, 188, 80, 94),
('16290000-0000-4000-8000-000000000421', 'default', 'growth', 328, 908, 162, 156, 80, 78),
('16290000-0000-4000-8000-000000000423', 'autumn', 'growth', 0, 1130, 162, 220, 80, 110),
('16290000-0000-4000-8000-000000000422', 'autumn', 'growth', 164, 1130, 162, 188, 80, 94),
('16290000-0000-4000-8000-000000000421', 'autumn', 'growth', 328, 1130, 162, 156, 80, 78),
('16290000-0000-4000-8000-000000000423', 'winter', 'growth', 0, 1352, 162, 220, 80, 110),
('16290000-0000-4000-8000-000000000422', 'winter', 'growth', 164, 1352, 162, 188, 80, 94),
('16290000-0000-4000-8000-000000000421', 'winter', 'growth', 328, 1352, 162, 156, 80, 78),
('16290000-0000-4000-8000-000000000423', 'winter-snowy', 'growth', 0, 1574, 162, 220, 80, 110),
('16290000-0000-4000-8000-000000000422', 'winter-snowy', 'growth', 164, 1574, 162, 188, 80, 94),
('16290000-0000-4000-8000-000000000421', 'winter-snowy', 'growth', 328, 1574, 162, 156, 80, 78),
('16290000-0000-4000-8000-000000000001', 'default', 'stumps', 0, 0, 75, 66, 37, 53),
('16290000-0000-4000-8000-000000000001', 'second', 'stumps', 77, 0, 75, 66, 37, 53);

-- One row a thing, with what its id says.
CREATE TEMP TABLE llm1629_asset ON COMMIT DROP AS
SELECT id, kind, w, h, mx, my, substr(id::text, 35, 1) = '2' AS west_east, substr(id::text, 36, 1)::integer AS wide, kind = 'stumps' AS stumps
  FROM llm1629_state WHERE state = 'default';

INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle, is_passage,
                   footprint_left, footprint_right, footprint_top, footprint_bottom, render_scale)
SELECT id,
       CASE WHEN stumps THEN 'Cut growth' ELSE 'Road ' || kind || ', ' || CASE WHEN west_east THEN 'west to east' ELSE 'north to south' END || ', ' || wide || ' wide' END,
       'road-blockage', 'default',
       -- It stands on the middle of a tile. Of a road two tiles wide that is half a tile
       -- before the middle of the place.
       (mx - CASE WHEN NOT stumps AND NOT west_east AND wide = 2 THEN 16 ELSE 0 END)::double precision / w,
       (my - CASE WHEN NOT stumps AND west_east AND wide = 2 THEN 16 ELSE 0 END)::double precision / h,
       'objects', CASE WHEN kind IN ('washout', 'mire') THEN 1 ELSE 10 END, NOT stumps, false,
       CASE WHEN stumps THEN 0 WHEN west_east THEN 1 ELSE (wide - 1) / 2 END, CASE WHEN stumps THEN 0 WHEN west_east THEN 1 ELSE wide / 2 END,
       CASE WHEN stumps THEN 0 WHEN west_east THEN (wide - 1) / 2 ELSE 1 END, CASE WHEN stumps THEN 0 WHEN west_east THEN wide / 2 ELSE 1 END, 1
  FROM llm1629_asset
ON CONFLICT (id) DO UPDATE
   SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
       anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, z_index = EXCLUDED.z_index, is_obstacle = EXCLUDED.is_obstacle,
       footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
       footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom, render_scale = EXCLUDED.render_scale;

INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
SELECT id, state, 'res://assets/roads/road-' || kind || '.png', x, y, w, h, 1, 0 FROM llm1629_state
ON CONFLICT (asset_id, state) DO UPDATE
   SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h;

DELETE FROM asset_state_tag t USING asset_state s, llm1629_asset a WHERE s.id = t.state_id AND s.asset_id = a.id;
INSERT INTO asset_state_tag (state_id, tag)
SELECT s.id, 'season-' || s.state FROM asset_state s JOIN llm1629_asset a ON a.id = s.asset_id WHERE s.state NOT IN ('default', 'second');

COMMIT;
