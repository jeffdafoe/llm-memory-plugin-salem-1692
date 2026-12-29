-- LLM-1629: what lies on a closed road to another village.
--
-- 24 things: a washout, a snowdrift, a mire and the growth over a road that was never open,
-- each for a road from north to south and from west to east, and 1 to 3 tiles wide. And the
-- stumps that stay beside a road when its growth has been cut.
--
-- The engine places and removes them (engine/sim/road_blockage.go), and knows them by these
-- ids. Each is an obstacle one tile deep, over the whole width of the road. Nobody can place
-- one in the editor, whose list leaves out the category "road-blockage".
--
-- THE ART IS A PLACEHOLDER, drawn by tools/landscape-art/road_blockage.py, whose --sql gives
-- the rows below. The real art keeps the ids, the footprints and the state "default", and sets
-- the sheet, the frame, the anchor and the render_scale in a migration of its own.
--
-- asset / asset_state are reference data, read when the engine starts. Rerun-safe: a rerun
-- writes the rows back as they are here, so it must not run after the one with the real art.

BEGIN;

LOCK TABLE asset, asset_state IN SHARE ROW EXCLUSIVE MODE;

CREATE TEMP TABLE llm1629 (id uuid PRIMARY KEY, name text, l integer, r integer, t integer, b integer,
                           ax double precision, ay double precision, x integer, y integer, w integer, h integer) ON COMMIT DROP;
INSERT INTO llm1629 VALUES
        ('16290000-0000-4000-8000-000000000111', 'Road washout, north to south, 1 wide', 0, 0, 0, 0, 0.5, 0.5, 0, 0, 32, 32),
        ('16290000-0000-4000-8000-000000000112', 'Road washout, north to south, 2 wide', 0, 1, 0, 0, 0.3333333333, 0.5, 32, 0, 48, 32),
        ('16290000-0000-4000-8000-000000000113', 'Road washout, north to south, 3 wide', 1, 1, 0, 0, 0.5, 0.5, 80, 0, 64, 32),
        ('16290000-0000-4000-8000-000000000121', 'Road washout, west to east, 1 wide', 0, 0, 0, 0, 0.5, 0.5, 144, 0, 32, 32),
        ('16290000-0000-4000-8000-000000000122', 'Road washout, west to east, 2 wide', 0, 0, 0, 1, 0.5, 0.3333333333, 176, 0, 32, 48),
        ('16290000-0000-4000-8000-000000000123', 'Road washout, west to east, 3 wide', 0, 0, 1, 1, 0.5, 0.5, 208, 0, 32, 64),
        ('16290000-0000-4000-8000-000000000211', 'Road snowdrift, north to south, 1 wide', 0, 0, 0, 0, 0.5, 0.5, 0, 64, 32, 32),
        ('16290000-0000-4000-8000-000000000212', 'Road snowdrift, north to south, 2 wide', 0, 1, 0, 0, 0.3333333333, 0.5, 32, 64, 48, 32),
        ('16290000-0000-4000-8000-000000000213', 'Road snowdrift, north to south, 3 wide', 1, 1, 0, 0, 0.5, 0.5, 80, 64, 64, 32),
        ('16290000-0000-4000-8000-000000000221', 'Road snowdrift, west to east, 1 wide', 0, 0, 0, 0, 0.5, 0.5, 144, 64, 32, 32),
        ('16290000-0000-4000-8000-000000000222', 'Road snowdrift, west to east, 2 wide', 0, 0, 0, 1, 0.5, 0.3333333333, 176, 64, 32, 48),
        ('16290000-0000-4000-8000-000000000223', 'Road snowdrift, west to east, 3 wide', 0, 0, 1, 1, 0.5, 0.5, 208, 64, 32, 64),
        ('16290000-0000-4000-8000-000000000311', 'Road mire, north to south, 1 wide', 0, 0, 0, 0, 0.5, 0.5, 0, 128, 32, 32),
        ('16290000-0000-4000-8000-000000000312', 'Road mire, north to south, 2 wide', 0, 1, 0, 0, 0.3333333333, 0.5, 32, 128, 48, 32),
        ('16290000-0000-4000-8000-000000000313', 'Road mire, north to south, 3 wide', 1, 1, 0, 0, 0.5, 0.5, 80, 128, 64, 32),
        ('16290000-0000-4000-8000-000000000321', 'Road mire, west to east, 1 wide', 0, 0, 0, 0, 0.5, 0.5, 144, 128, 32, 32),
        ('16290000-0000-4000-8000-000000000322', 'Road mire, west to east, 2 wide', 0, 0, 0, 1, 0.5, 0.3333333333, 176, 128, 32, 48),
        ('16290000-0000-4000-8000-000000000323', 'Road mire, west to east, 3 wide', 0, 0, 1, 1, 0.5, 0.5, 208, 128, 32, 64),
        ('16290000-0000-4000-8000-000000000411', 'Road growth, north to south, 1 wide', 0, 0, 0, 0, 0.5, 0.5, 0, 192, 32, 32),
        ('16290000-0000-4000-8000-000000000412', 'Road growth, north to south, 2 wide', 0, 1, 0, 0, 0.3333333333, 0.5, 32, 192, 48, 32),
        ('16290000-0000-4000-8000-000000000413', 'Road growth, north to south, 3 wide', 1, 1, 0, 0, 0.5, 0.5, 80, 192, 64, 32),
        ('16290000-0000-4000-8000-000000000421', 'Road growth, west to east, 1 wide', 0, 0, 0, 0, 0.5, 0.5, 144, 192, 32, 32),
        ('16290000-0000-4000-8000-000000000422', 'Road growth, west to east, 2 wide', 0, 0, 0, 1, 0.5, 0.3333333333, 176, 192, 32, 48),
        ('16290000-0000-4000-8000-000000000423', 'Road growth, west to east, 3 wide', 0, 0, 1, 1, 0.5, 0.5, 208, 192, 32, 64),
        ('16290000-0000-4000-8000-000000000001', 'Cut growth', 0, 0, 0, 0, 0.5, 0.75, 0, 256, 16, 16);

INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle, is_passage,
                   footprint_left, footprint_right, footprint_top, footprint_bottom, render_scale)
SELECT id, name, 'road-blockage', 'default', ax, ay, 'objects', 10, name <> 'Cut growth', false, l, r, t, b, 2 FROM llm1629
ON CONFLICT (id) DO UPDATE
   SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
       anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle,
       footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
       footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom, render_scale = EXCLUDED.render_scale;

INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
SELECT id, 'default', 'res://assets/roads/road-blockage.png', x, y, w, h, 1, 0 FROM llm1629
ON CONFLICT (asset_id, state) DO UPDATE
   SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h;

COMMIT;
