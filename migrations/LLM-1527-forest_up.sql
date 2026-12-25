-- LLM-1527: the trees of the western forest, and the first of them.
--
-- THE CATALOG, on every database: seven kinds of forest tree, three of each. They are
-- not the village's trees: a forest tree can be felled. It is a crop (berry_state.go):
-- growth-1 a stump, growth-2 a sapling, growth-3 a half-grown tree, growth-4 the full
-- tree. Each stage has a state for each season look that is painted, so a state carries
-- two tags, growth-N and season-LOOK; the summer state has no season tag. The sheets are
-- the ones the village's trees use, with the saplings, half-grown trees and stumps of
-- LLM-1525 (tools/landscape-art/broadleaves.py, evergreens.py, cut_stumps.py). All stand
-- on the anchor 0.5/0.93. The category is 'tree', which the night woods go by.
--
-- THE GOOD: `log`, 6 of a full tree, and 28 days to grow back, 9 days and 8 hours a
-- stage. PERIODIC, so that a growing tree holds nothing and cannot be felled. The recipe
-- row only carries the prices; nobody makes a log.
--
-- THE TREES: 31 of the 80, the south end of the forest beside the west road, planted
-- first so that the frame rate on a tablet can be read before the rest go in. Only where
-- the Blue Archery Range stands, which is in this one village. They belong to nobody: the wood
-- is the town's, and who holds a forage line for logs may fell (MayGatherSource). Each
-- is named, or nobody could use it, and its loiter pin is its own tile, so a man stands
-- right beside the trunk. Some start as stumps, saplings and half-grown trees.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent: a
-- rerun writes the catalog back as authored, and plants nothing where any of these trees
-- stands.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, asset_refresh_default, village_object, object_refresh, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    range_ CONSTANT uuid := '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
    land bytea;
    wide integer;
    high integer;
    object_gen bigint;
    refresh_gen bigint;
    bad integer;
BEGIN
    INSERT INTO item_kind (name, display_label, category, sort_order, capabilities, display_label_singular, display_label_plural, description)
    VALUES ('log', 'Log', 'material', 399, '{portable}', 'log', 'logs',
            'A length of trunk from the western wood, felled and trimmed, ready for the saw.')
    ON CONFLICT (name) DO UPDATE
       SET display_label = EXCLUDED.display_label, category = EXCLUDED.category, sort_order = EXCLUDED.sort_order,
           capabilities = EXCLUDED.capabilities, display_label_singular = EXCLUDED.display_label_singular,
           display_label_plural = EXCLUDED.display_label_plural, description = EXCLUDED.description;
    INSERT INTO item_recipe (output_item, output_qty, rate_qty, rate_per_hours, wholesale_price, retail_price)
    VALUES ('log', 1, 1, 1, 2, 3)
    ON CONFLICT (output_item) DO NOTHING;

    -- The kinds: the full tree's frame, its sway (frames, frames a second), whether it
    -- loses its leaves, and the sapling's and the half-grown tree's frames.
    CREATE TEMP TABLE llm1527_kind (kind text PRIMARY KEY, nr integer NOT NULL, name text NOT NULL, tree text NOT NULL, leafy boolean NOT NULL,
                                    w integer NOT NULL, h integer NOT NULL, frames integer NOT NULL, fps double precision NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1527_kind VALUES
        ('white-pine',        0, 'Forest Pine',     'White Pine',  false,  96, 160, 28, 5),
        ('hemlock',           1, 'Forest Hemlock',  'Hemlock',     false, 104, 144, 28, 5),
        ('red-oak',           2, 'Forest Oak',      'Red Oak',     true,  144, 152, 28, 5),
        ('american-chestnut', 3, 'Forest Chestnut', 'Chestnut',    true,  136, 144, 28, 5),
        ('sugar-maple',       4, 'Forest Maple',    'Sugar Maple', true,  112, 128, 36, 6),
        ('white-ash',         5, 'Forest Ash',      'White Ash',   true,  112, 144, 36, 6),
        ('paper-birch',       6, 'Forest Birch',    'Paper Birch', true,   96, 144, 36, 6);

    CREATE TEMP TABLE llm1527_asset ON COMMIT DROP AS
    SELECT ('019e5f00-c401-7a10-9e00-0000015270' || lpad((k.nr * 3 + v)::text, 2, '0'))::uuid AS id,
           k.name || CASE v WHEN 1 THEN '' ELSE ' ' || v END AS name, k.kind, v
      FROM llm1527_kind k, generate_series(1, 3) v;

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle, render_scale)
    SELECT id, name, 'tree', 'growth-4', 0.5, 0.93, 'objects', 10, true, 2 FROM llm1527_asset
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
           anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, layer = EXCLUDED.layer, z_index = EXCLUDED.z_index,
           is_obstacle = EXCLUDED.is_obstacle, render_scale = EXCLUDED.render_scale;

    -- Where each look lies on a sheet. A leafy sheet has a row for each of the three
    -- leafy looks and its five still looks side by side in the fourth; an evergreen's has
    -- the sway and, below it, the snowy still; a stump's four looks lie side by side.
    CREATE TEMP TABLE llm1527_look (sort text NOT NULL, look text NOT NULL, col integer NOT NULL, line integer NOT NULL, sways boolean NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1527_look VALUES
        ('leafy', 'summer', 0, 0, true), ('leafy', 'autumn-clean', 0, 1, true), ('leafy', 'autumn-leaves', 0, 2, true),
        ('leafy', 'autumn-bare', 0, 3, false), ('leafy', 'winter-clean', 1, 3, false), ('leafy', 'winter-leaves', 2, 3, false),
        ('leafy', 'winter-snowy-top', 3, 3, false), ('leafy', 'winter-snowy', 4, 3, false),
        ('evergreen', 'summer', 0, 0, true), ('evergreen', 'winter-snowy', 0, 1, false),
        ('stump', 'summer', 0, 0, false), ('stump', 'autumn', 1, 0, false), ('stump', 'winter', 2, 0, false), ('stump', 'winter-snowy', 3, 0, false);

    CREATE TEMP TABLE llm1527_state ON COMMIT DROP AS
    SELECT a.id AS asset_id, g.stage, l.look,
           (CASE l.look WHEN 'summer' THEN '' ELSE l.look || '-' END || g.stage)::varchar(30) AS state,
           ('res://assets/trees/' || g.sheet || '.png')::varchar(200) AS sheet,
           l.col * g.w AS src_x, l.line * g.h AS src_y, g.w AS src_w, g.h AS src_h,
           CASE WHEN l.sways THEN g.frames ELSE 1 END AS frame_count, CASE WHEN l.sways THEN g.fps ELSE 0 END AS frame_rate
      FROM llm1527_asset a
      JOIN llm1527_kind k ON k.kind = a.kind
     CROSS JOIN LATERAL (VALUES
           ('growth-1', 'stump',                                              'stump-' || k.kind,           48, 40, 1, 0::double precision),
           ('growth-2', CASE WHEN k.leafy THEN 'leafy' ELSE 'evergreen' END, 'sapling-' || k.kind || '-1', CASE WHEN k.leafy THEN 56 ELSE 48 END, CASE WHEN k.leafy THEN 60 ELSE 48 END,
                        CASE WHEN k.leafy THEN 36 ELSE 28 END, CASE WHEN k.leafy THEN 6 ELSE 5 END),
           ('growth-3', CASE WHEN k.leafy THEN 'leafy' ELSE 'evergreen' END, 'young-' || k.kind || '-1',   CASE WHEN k.leafy THEN 88 ELSE 68 END, CASE WHEN k.leafy THEN 104 ELSE 92 END,
                        CASE WHEN k.leafy THEN 36 ELSE 28 END, CASE WHEN k.leafy THEN 6 ELSE 5 END),
           ('growth-4', CASE WHEN k.leafy THEN 'leafy' ELSE 'evergreen' END, k.kind || '-' || a.v,         k.w, k.h, k.frames, k.fps)
         ) g (stage, sort, sheet, w, h, frames, fps)
      JOIN llm1527_look l ON l.sort = g.sort;

    DELETE FROM asset_state s USING llm1527_asset a
     WHERE s.asset_id = a.id AND NOT EXISTS (SELECT 1 FROM llm1527_state w WHERE w.asset_id = s.asset_id AND w.state = s.state);
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1527_state ORDER BY asset_id, stage, look
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
           frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    DELETE FROM asset_state_tag t USING asset_state s, llm1527_asset a WHERE s.id = t.state_id AND s.asset_id = a.id;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, t.tag
      FROM llm1527_state w JOIN asset_state s ON s.asset_id = w.asset_id AND s.state = w.state
     CROSS JOIN LATERAL (VALUES (w.stage), (CASE w.look WHEN 'summer' THEN NULL ELSE 'season-' || w.look END)) t (tag)
     WHERE t.tag IS NOT NULL;

    -- What a tree that is placed in the editor gets, and the trees below.
    DELETE FROM asset_refresh_default r USING llm1527_asset a WHERE r.asset_id = a.id;
    INSERT INTO asset_refresh_default (asset_id, attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item)
    SELECT id, NULL, 0, 6, 6, 'periodic', 672, 'log' FROM llm1527_asset;

    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = range_) THEN
        RETURN;     -- another village: the catalog is all
    END IF;

    -- id, kind, which of the three, x, y, and the hours grown of one that is not full grown.
    CREATE TEMP TABLE llm1527_tree (id uuid PRIMARY KEY, kind text NOT NULL, v integer NOT NULL, x double precision NOT NULL, y double precision NOT NULL, grown integer) ON COMMIT DROP;
    INSERT INTO llm1527_tree VALUES
        ('019e5f00-c401-7a10-9e00-000015271050', 'red-oak', 1, -2258, -1013, 90),
        ('019e5f00-c401-7a10-9e00-000015271051', 'red-oak', 3, -1990, -949, NULL),
        ('019e5f00-c401-7a10-9e00-000015271052', 'white-pine', 3, -2732, -880, NULL),
        ('019e5f00-c401-7a10-9e00-000015271053', 'white-pine', 1, -2618, -876, NULL),
        ('019e5f00-c401-7a10-9e00-000015271054', 'white-pine', 1, -2441, -885, NULL),
        ('019e5f00-c401-7a10-9e00-000015271055', 'hemlock', 2, -2324, -848, NULL),
        ('019e5f00-c401-7a10-9e00-000015271056', 'hemlock', 2, -2192, -748, NULL),
        ('019e5f00-c401-7a10-9e00-000015271057', 'hemlock', 1, -2067, -752, NULL),
        ('019e5f00-c401-7a10-9e00-000015271058', 'hemlock', 1, -2385, -653, NULL),
        ('019e5f00-c401-7a10-9e00-000015271059', 'paper-birch', 3, -2631, -596, NULL),
        ('019e5f00-c401-7a10-9e00-000015271060', 'hemlock', 1, -2261, -598, NULL),
        ('019e5f00-c401-7a10-9e00-000015271061', 'paper-birch', 3, -2478, -560, NULL),
        ('019e5f00-c401-7a10-9e00-000015271062', 'sugar-maple', 2, -2356, -492, NULL),
        ('019e5f00-c401-7a10-9e00-000015271063', 'american-chestnut', 3, -2154, -461, 121),
        ('019e5f00-c401-7a10-9e00-000015271064', 'american-chestnut', 2, -1990, -458, NULL),
        ('019e5f00-c401-7a10-9e00-000015271065', 'paper-birch', 2, -2605, -369, 493),
        ('019e5f00-c401-7a10-9e00-000015271066', 'sugar-maple', 1, -2293, -370, NULL),
        ('019e5f00-c401-7a10-9e00-000015271067', 'white-ash', 3, -1676, -365, NULL),
        ('019e5f00-c401-7a10-9e00-000015271068', 'sugar-maple', 3, -2414, -308, NULL),
        ('019e5f00-c401-7a10-9e00-000015271069', 'american-chestnut', 1, -2088, -238, 267),
        ('019e5f00-c401-7a10-9e00-000015271070', 'sugar-maple', 1, -2521, -204, NULL),
        ('019e5f00-c401-7a10-9e00-000015271071', 'paper-birch', 2, -1964, -201, 341),
        ('019e5f00-c401-7a10-9e00-000015271072', 'white-pine', 3, -2663, -138, NULL),
        ('019e5f00-c401-7a10-9e00-000015271073', 'red-oak', 3, -2230, -152, NULL),
        ('019e5f00-c401-7a10-9e00-000015271074', 'red-oak', 3, -2385, -52, NULL),
        ('019e5f00-c401-7a10-9e00-000015271075', 'paper-birch', 1, -1717, -51, NULL),
        ('019e5f00-c401-7a10-9e00-000015271076', 'white-pine', 2, -2582, -8, NULL),
        ('019e5f00-c401-7a10-9e00-000015271077', 'paper-birch', 2, -1942, -9, NULL),
        ('019e5f00-c401-7a10-9e00-000015271078', 'white-pine', 3, -2764, 13, NULL),
        ('019e5f00-c401-7a10-9e00-000015271079', 'red-oak', 1, -2151, 13, 337),
        ('019e5f00-c401-7a10-9e00-000015271080', 'paper-birch', 2, -2025, 10, NULL);

    IF EXISTS (SELECT 1 FROM village_object o JOIN llm1527_tree t ON t.id = o.id) THEN
        RETURN;     -- planted already
    END IF;

    -- Each on open grass, nothing in its tile, and a clear tile between it and the thick
    -- woods (8), which nobody enters. Tiles count from world (0, 0); their place in the
    -- grid is worked out from its size.
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) <> (260, 204) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1527: the land is % by %, not one this knows', wide, high;
    END IF;
    SELECT count(*) INTO bad
      FROM llm1527_tree t, generate_series(-1, 1) dx, generate_series(-1, 1) dy,
           LATERAL (SELECT get_byte(land, ((floor(t.y / 32) + dy + high - 68) * wide + floor(t.x / 32) + dx + wide - 160)::integer) AS ground) g
     WHERE g.ground = 8 OR (dx = 0 AND dy = 0 AND g.ground NOT IN (2, 3));
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1527: % tree(s) would not stand on open grass', bad;
    END IF;
    SELECT count(*) INTO bad
      FROM llm1527_tree t JOIN village_object o ON o.attached_to IS NULL JOIN asset a ON a.id = o.asset_id
     WHERE floor(t.x / 32) BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
       AND floor(t.y / 32) BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1527: something stands where % tree(s) would', bad;
    END IF;

    -- snapshot_gen rides the newest, so the first checkpoint keeps the rows.
    SELECT max(snapshot_gen) INTO object_gen FROM village_object;
    SELECT COALESCE(max(snapshot_gen), 0) INTO refresh_gen FROM object_refresh;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, entry_policy, loiter_offset_x, loiter_offset_y, snapshot_gen)
    SELECT t.id, t.x, t.y, 'home', CASE WHEN t.grown IS NULL THEN 'growth-4' ELSE 'growth-' || (1 + t.grown / 224) END, k.tree, a.id, 'closed', 0, 0, object_gen
      FROM llm1527_tree t JOIN llm1527_kind k ON k.kind = t.kind JOIN llm1527_asset a ON a.kind = t.kind AND a.v = t.v;
    INSERT INTO object_refresh (object_id, attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, last_refresh_at, gather_item, snapshot_gen)
    SELECT t.id, NULL, 0, CASE WHEN t.grown IS NULL THEN 6 ELSE 0 END, 6, 'periodic', 672, now() - make_interval(hours => t.grown), 'log', refresh_gen
      FROM llm1527_tree t;
    SELECT count(*) INTO bad FROM village_object o JOIN llm1527_tree t ON t.id = o.id JOIN object_refresh r ON r.object_id = o.id;
    IF bad <> 31 THEN
        RAISE EXCEPTION 'LLM-1527: planted % trees, want 31', bad;
    END IF;

    -- Nobody is left standing in a trunk. The tile south of every tree is open grass.
    -- The down leaves him there: he only took a step.
    UPDATE actor a SET current_y = floor(a.current_y) + 1 FROM llm1527_tree t
     WHERE floor(a.current_x) = floor(t.x / 32) AND floor(a.current_y) = floor(t.y / 32) AND a.inside_structure_id IS NULL;
END $$;

COMMIT;
