-- LLM-1634: the zigzag rail fence, a second kind of fence beside the ranch fence.
--
-- Split rails laid crosswise on each other, with no post and no nail. One asset with two
-- states for each of the sixteen ways to join, and each state once more with snow. The engine
-- picks a segment's state by its tag (engine/sim/fence.go), so the tags are the contract: the
-- eleven that every fence has, and two kinds that are optional and that the ranch fence does
-- not have: the joins of three and four (fence-tee-..., fence-cross), and the same tag with
-- -odd at its end, for the tiles whose x + y is odd. The rails run from the middle of one tile
-- to the middle of the next and swing to and fro, so every other tile has another picture. A
-- state with snow has the tag season-winter-snowy as well (engine/sim/season_art.go).
--
-- The art is ours: tools/char-art/railfencepack.py packs client/assets/trees/rail-fence.png,
-- cells of 48x56: a column for each join (1 for a neighbour in the north, 2 east, 4 south,
-- 8 west), and the rows even, odd, even with snow, odd with snow. The rails reach over the tile of 32x32: 8 px to each
-- side, 21 above, 3 below. The anchor 0.5 / 0.875 puts the tile where it belongs
-- (fenceSegmentPos), so it goes with the size of the cells: change both or neither.
--
-- An obstacle on its own tile, as the ranch fence is. It has no broken state, so it is never
-- chosen for damage (engine/sim/damage_minor.go).
--
-- asset / asset_state are reference data, read when the engine starts. Rerun-safe.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle, render_scale)
VALUES ('16340000-0000-4000-8000-000000000001', 'Zigzag Rail Fence', 'fence', 'h', 0.5, 0.875, 'objects', 10, true, 1)
ON CONFLICT (id) DO NOTHING;

-- ways is the column on the sheet.
CREATE TEMP TABLE llm1634_piece (ways integer PRIMARY KEY, state text NOT NULL UNIQUE) ON COMMIT DROP;
INSERT INTO llm1634_piece VALUES
    (0, 'post'), (1, 'v-bottom'), (2, 'end-left'), (3, 'corner-bl'),
    (4, 'v-top'), (5, 'v'), (6, 'corner-tl'), (7, 'tee-e'),
    (8, 'end-right'), (9, 'corner-br'), (10, 'h'), (11, 'tee-n'),
    (12, 'corner-tr'), (13, 'tee-w'), (14, 'tee-s'), (15, 'cross');

CREATE TEMP TABLE llm1634_row (y integer PRIMARY KEY, prefix text NOT NULL, suffix text NOT NULL) ON COMMIT DROP;
INSERT INTO llm1634_row VALUES (0, '', ''), (56, '', '-odd'), (112, 'winter-snowy-', ''), (168, 'winter-snowy-', '-odd');

INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
SELECT '16340000-0000-4000-8000-000000000001', r.prefix || p.state || r.suffix, 'res://assets/trees/rail-fence.png',
       p.ways * 48, r.y, 48, 56, 1, 0
  FROM llm1634_piece p CROSS JOIN llm1634_row r
 ORDER BY r.y, p.ways
ON CONFLICT (asset_id, state) DO UPDATE
   SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h;

INSERT INTO asset_state_tag (state_id, tag)
SELECT s.id, 'fence-' || p.state || r.suffix
  FROM llm1634_piece p CROSS JOIN llm1634_row r
  JOIN asset_state s ON s.state = r.prefix || p.state || r.suffix
 WHERE s.asset_id = '16340000-0000-4000-8000-000000000001'
UNION ALL
SELECT s.id, 'season-winter-snowy' FROM asset_state s
 WHERE s.asset_id = '16340000-0000-4000-8000-000000000001' AND s.state LIKE 'winter-snowy-%'
ON CONFLICT DO NOTHING;

COMMIT;
