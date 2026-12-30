-- LLM-1623: corn and the corn crib in the catalog. Nothing is placed, and no good is added.
--
-- CORN HAS A YEAR. It is sown once and cut once, on the real calendar, so a state says in
-- which months it is shown, by the tags month-1 to month-12 (engine/sim/calendar_art.go).
-- Wheat and carrots grow by a regrow clock instead (growth-1 to growth-6). A corn plant has
-- no stock: nobody picks from it, and the harvest lies in the crib.
--
-- Three assets, so that a field does not look like a stamp. In autumn one shock holds the
-- stalks of many plants, so only two of the three show a shock (the second with a pumpkin),
-- and "Corn 3" shows the stubble around them. About every third plant should be a shock.
--
-- THE CRIB shows its own stock: fill-<n> is shown from n percent on, and there is always one
-- picture for a crib that has anything in it. With snow it has pictures of its own.
--
-- The art is ours: tools/char-art/cornpack.py packs client/assets/trees/corn.png (cells of
-- 64x76, a column for each look, a row for each of two plants) and
-- client/assets/structures/corn-crib.png (cells of 148x108, a column for each filling, the
-- second row with snow). One px of it is one px of the world.
--
-- The crib is an obstacle, four tiles wide and two deep; its anchor is half a tile right of
-- its middle, so that the four tiles are whole ones. People walk between the corn.
--
-- asset / asset_state are reference data, read when the engine starts. Rerun-safe.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle,
                   footprint_left, footprint_right, footprint_top, footprint_bottom, render_scale)
VALUES
    ('16230000-0000-4000-8000-000000000001', 'Corn', 'crops', 'tall', 28.0 / 64, 67.0 / 76, 'objects', 10, false, 0, 0, 0, 0, 1),
    ('16230000-0000-4000-8000-000000000002', 'Corn 2', 'crops', 'tall', 28.0 / 64, 67.0 / 76, 'objects', 10, false, 0, 0, 0, 0, 1),
    ('16230000-0000-4000-8000-000000000003', 'Corn 3', 'crops', 'tall', 28.0 / 64, 67.0 / 76, 'objects', 10, false, 0, 0, 0, 0, 1),
    ('16230000-0000-4000-8000-000000000004', 'Corn Crib', 'prop', 'fill4', 84.0 / 148, 91.0 / 108, 'objects', 10, true, 2, 1, 1, 0, 1)
ON CONFLICT (id) DO UPDATE
   SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
       anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle,
       footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
       footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom, render_scale = EXCLUDED.render_scale;

-- col and line are the cell on the sheet; tags is what the engine picks the state by.
CREATE TEMP TABLE llm1623_state (asset_id uuid, state text, sheet text, col integer, line integer, w integer, h integer, tags text[]) ON COMMIT DROP;
INSERT INTO llm1623_state
SELECT ('16230000-0000-4000-8000-00000000000' || a.n)::uuid, s.state, 'res://assets/trees/corn.png',
       CASE WHEN a.n = 3 AND s.state = 'autumn' THEN 4 ELSE s.col END, a.line, 64, 76, s.tags
  FROM (VALUES (1, 0), (2, 1), (3, 0)) a (n, line)
 CROSS JOIN (VALUES
        ('shoots', 0, ARRAY['month-4', 'month-5']),
        ('half-grown', 1, ARRAY['month-6']),
        ('tall', 2, ARRAY['month-7', 'month-8']),
        ('autumn', 3, ARRAY['month-9', 'month-10', 'month-11']),
        ('stubble', 4, ARRAY['month-12', 'month-1', 'month-2', 'month-3'])) s (state, col, tags);
INSERT INTO llm1623_state
SELECT '16230000-0000-4000-8000-000000000004'::uuid, look.prefix || 'fill' || f.n, 'res://assets/structures/corn-crib.png',
       f.n, look.line, 148, 108, ARRAY['fill-' || f.least] || look.tags
  FROM (VALUES (0, 0), (1, 1), (2, 26), (3, 51), (4, 76)) f (n, least)
 CROSS JOIN (VALUES ('', 0, ARRAY[]::text[]), ('winter-snowy-', 1, ARRAY['season-winter-snowy'])) look (prefix, line, tags);

INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
SELECT asset_id, state, sheet, col * w, line * h, w, h, 1, 0 FROM llm1623_state ORDER BY asset_id, line, col, state
ON CONFLICT (asset_id, state) DO UPDATE
   SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
       frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

DELETE FROM asset_state_tag t USING asset_state s, llm1623_state v WHERE s.id = t.state_id AND s.asset_id = v.asset_id AND s.state = v.state;
INSERT INTO asset_state_tag (state_id, tag)
SELECT s.id, unnest(v.tags) FROM llm1623_state v JOIN asset_state s ON s.asset_id = v.asset_id AND s.state = v.state;

COMMIT;
