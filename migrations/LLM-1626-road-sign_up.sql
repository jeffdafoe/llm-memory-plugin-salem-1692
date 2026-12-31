-- LLM-1626: the Road Sign in the catalog, a broad old board on a crooked post. It is what
-- "Add village connection" in the editor places at the end of a road, and it looks like the
-- painting that opens when a player reads such a sign (client/assets/looks/road-sign.webp).
--
-- The Wood Sign Post stays as it is, for the ordinary signs inside a village: its arm can
-- come loose, and the repair game for that draws the same arm. The Road Sign has one look
-- and no tag, so nothing damages it.
--
-- The art is ours: tools/landscape-art/signs.py paints client/assets/trees/road-sign.png.
--
-- asset / asset_state are reference data, read when the engine starts. Rerun-safe. Nothing is
-- placed.

BEGIN;

LOCK TABLE asset, asset_state IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle,
                   footprint_left, footprint_right, footprint_top, footprint_bottom, render_scale)
VALUES ('16260000-0000-4000-8000-000000000001', 'Road Sign', 'sign', 'default', 0.5, 0.85, 'objects', 10, false, 0, 0, 0, 0, 1)
ON CONFLICT (id) DO UPDATE
   SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
       anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, render_scale = EXCLUDED.render_scale;

INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
VALUES ('16260000-0000-4000-8000-000000000001', 'default', 'res://assets/trees/road-sign.png', 0, 0, 96, 96, 1, 0)
ON CONFLICT (asset_id, state) DO UPDATE
   SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
       frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

COMMIT;
