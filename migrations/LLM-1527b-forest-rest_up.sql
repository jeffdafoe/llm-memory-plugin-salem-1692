-- LLM-1527: the other 49 trees of the western forest.
--
-- LLM-1527-forest wrote the catalog and planted 31 of the 80 trees, the south end. These
-- are numbers 1 to 49, from the north down to them. They are the same in everything: only
-- where the Blue Archery Range stood (its placement keeps its id and is the Sawmill now),
-- nobody's, named, with the loiter pin on their own tile, 6 logs and 28 days to grow
-- back. Three start as stumps, two as saplings and one as a half-grown tree.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. A rerun plants
-- nothing where any of these trees stands. An engine from before this runs with it too.

BEGIN;

LOCK TABLE actor, asset, village_object, object_refresh, village_terrain IN SHARE ROW EXCLUSIVE MODE;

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
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = range_) THEN
        RETURN;     -- another village
    END IF;

    -- The kinds, numbered as LLM-1527-forest numbers their assets.
    CREATE TEMP TABLE llm1527b_kind (kind text PRIMARY KEY, nr integer NOT NULL, tree text NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1527b_kind VALUES
        ('white-pine', 0, 'White Pine'), ('hemlock', 1, 'Hemlock'), ('red-oak', 2, 'Red Oak'), ('american-chestnut', 3, 'Chestnut'),
        ('sugar-maple', 4, 'Sugar Maple'), ('white-ash', 5, 'White Ash'), ('paper-birch', 6, 'Paper Birch');

    -- id, kind, which of the three, x, y, and the hours grown of one that is not full grown.
    CREATE TEMP TABLE llm1527b_tree (id uuid PRIMARY KEY, kind text NOT NULL, v integer NOT NULL, x double precision NOT NULL, y double precision NOT NULL, grown integer) ON COMMIT DROP;
    INSERT INTO llm1527b_tree VALUES
        ('019e5f00-c401-7a10-9e00-000015271001', 'white-pine', 2, -2447, -3926, NULL),
        ('019e5f00-c401-7a10-9e00-000015271002', 'red-oak', 3, -2322, -3855, 562),
        ('019e5f00-c401-7a10-9e00-000015271003', 'white-pine', 1, -2549, -3784, NULL),
        ('019e5f00-c401-7a10-9e00-000015271004', 'white-pine', 1, -2667, -3690, NULL),
        ('019e5f00-c401-7a10-9e00-000015271005', 'paper-birch', 2, -2617, -3544, NULL),
        ('019e5f00-c401-7a10-9e00-000015271006', 'paper-birch', 1, -2697, -3509, NULL),
        ('019e5f00-c401-7a10-9e00-000015271007', 'paper-birch', 2, -2801, -3411, NULL),
        ('019e5f00-c401-7a10-9e00-000015271008', 'paper-birch', 1, -2635, -3380, 410),
        ('019e5f00-c401-7a10-9e00-000015271009', 'paper-birch', 1, -2649, -3210, NULL),
        ('019e5f00-c401-7a10-9e00-000015271010', 'paper-birch', 1, -2733, -3184, 110),
        ('019e5f00-c401-7a10-9e00-000015271011', 'hemlock', 2, -2539, -2988, NULL),
        ('019e5f00-c401-7a10-9e00-000015271012', 'hemlock', 1, -2672, -2894, NULL),
        ('019e5f00-c401-7a10-9e00-000015271013', 'hemlock', 2, -2450, -2867, NULL),
        ('019e5f00-c401-7a10-9e00-000015271014', 'sugar-maple', 2, -2553, -2760, NULL),
        ('019e5f00-c401-7a10-9e00-000015271015', 'sugar-maple', 1, -2641, -2642, NULL),
        ('019e5f00-c401-7a10-9e00-000015271016', 'american-chestnut', 2, -2388, -2614, NULL),
        ('019e5f00-c401-7a10-9e00-000015271017', 'american-chestnut', 1, -2219, -2613, NULL),
        ('019e5f00-c401-7a10-9e00-000015271018', 'sugar-maple', 2, -2570, -2512, NULL),
        ('019e5f00-c401-7a10-9e00-000015271019', 'white-ash', 2, -2130, -2444, NULL),
        ('019e5f00-c401-7a10-9e00-000015271020', 'american-chestnut', 3, -2409, -2420, NULL),
        ('019e5f00-c401-7a10-9e00-000015271021', 'white-ash', 2, -1896, -2422, NULL),
        ('019e5f00-c401-7a10-9e00-000015271022', 'white-pine', 1, -1740, -2319, NULL),
        ('019e5f00-c401-7a10-9e00-000015271023', 'red-oak', 3, -2290, -2290, NULL),
        ('019e5f00-c401-7a10-9e00-000015271024', 'red-oak', 3, -2490, -2256, NULL),
        ('019e5f00-c401-7a10-9e00-000015271025', 'white-ash', 1, -2131, -2262, 65),
        ('019e5f00-c401-7a10-9e00-000015271026', 'red-oak', 1, -2349, -2127, NULL),
        ('019e5f00-c401-7a10-9e00-000015271027', 'white-ash', 2, -1958, -2132, NULL),
        ('019e5f00-c401-7a10-9e00-000015271028', 'paper-birch', 2, -2097, -2103, NULL),
        ('019e5f00-c401-7a10-9e00-000015271029', 'hemlock', 3, -1780, -1997, NULL),
        ('019e5f00-c401-7a10-9e00-000015271030', 'sugar-maple', 1, -2639, -1963, NULL),
        ('019e5f00-c401-7a10-9e00-000015271031', 'paper-birch', 2, -2163, -1932, NULL),
        ('019e5f00-c401-7a10-9e00-000015271032', 'paper-birch', 3, -1963, -1911, NULL),
        ('019e5f00-c401-7a10-9e00-000015271033', 'sugar-maple', 2, -2602, -1812, NULL),
        ('019e5f00-c401-7a10-9e00-000015271034', 'sugar-maple', 2, -2481, -1748, NULL),
        ('019e5f00-c401-7a10-9e00-000015271035', 'sugar-maple', 2, -2326, -1716, NULL),
        ('019e5f00-c401-7a10-9e00-000015271036', 'white-ash', 2, -2163, -1645, NULL),
        ('019e5f00-c401-7a10-9e00-000015271037', 'american-chestnut', 1, -2546, -1585, NULL),
        ('019e5f00-c401-7a10-9e00-000015271038', 'white-ash', 3, -2038, -1512, NULL),
        ('019e5f00-c401-7a10-9e00-000015271039', 'american-chestnut', 3, -2356, -1487, NULL),
        ('019e5f00-c401-7a10-9e00-000015271040', 'white-ash', 3, -2195, -1481, 394),
        ('019e5f00-c401-7a10-9e00-000015271041', 'american-chestnut', 1, -2537, -1429, NULL),
        ('019e5f00-c401-7a10-9e00-000015271042', 'american-chestnut', 1, -2386, -1324, NULL),
        ('019e5f00-c401-7a10-9e00-000015271043', 'white-ash', 2, -2005, -1323, NULL),
        ('019e5f00-c401-7a10-9e00-000015271044', 'red-oak', 1, -2155, -1302, NULL),
        ('019e5f00-c401-7a10-9e00-000015271045', 'american-chestnut', 3, -2649, -1264, NULL),
        ('019e5f00-c401-7a10-9e00-000015271046', 'red-oak', 2, -2284, -1197, 92),
        ('019e5f00-c401-7a10-9e00-000015271047', 'red-oak', 3, -2137, -1144, NULL),
        ('019e5f00-c401-7a10-9e00-000015271048', 'white-pine', 3, -2741, -1098, NULL),
        ('019e5f00-c401-7a10-9e00-000015271049', 'white-pine', 1, -2544, -1112, NULL);

    IF EXISTS (SELECT 1 FROM village_object o JOIN llm1527b_tree t ON t.id = o.id) THEN
        RETURN;     -- planted already
    END IF;

    -- Each on open grass, nothing in its tile, the same of the tile south of it, and a clear
    -- tile between it and the thick woods (8), which nobody enters. Tiles count from world (0, 0); their place in the
    -- grid is worked out from its size.
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) <> (260, 204) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1527b: the land is % by %, not one this knows', wide, high;
    END IF;
    SELECT count(DISTINCT t.id) INTO bad
      FROM llm1527b_tree t, generate_series(-1, 1) dx, generate_series(-1, 1) dy,
           LATERAL (SELECT get_byte(land, ((floor(t.y / 32) + dy + high - 68) * wide + floor(t.x / 32) + dx + wide - 160)::integer) AS ground) g
     WHERE g.ground = 8 OR (dx = 0 AND dy IN (0, 1) AND g.ground NOT IN (2, 3));
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1527b: % tree(s) would not stand on open grass', bad;
    END IF;
    SELECT count(DISTINCT t.id) INTO bad
      FROM llm1527b_tree t CROSS JOIN generate_series(0, 1) dy JOIN village_object o ON o.attached_to IS NULL JOIN asset a ON a.id = o.asset_id
     WHERE floor(t.x / 32) BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
       AND floor(t.y / 32) + dy BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1527b: something stands where % tree(s) would', bad;
    END IF;

    -- snapshot_gen rides the newest, so the first checkpoint keeps the rows.
    SELECT max(snapshot_gen) INTO object_gen FROM village_object;
    SELECT COALESCE(max(snapshot_gen), 0) INTO refresh_gen FROM object_refresh;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, entry_policy, loiter_offset_x, loiter_offset_y, snapshot_gen)
    SELECT t.id, t.x, t.y, 'home', CASE WHEN t.grown IS NULL THEN 'growth-4' ELSE 'growth-' || (1 + t.grown / 224) END, k.tree, a.id, 'closed', 0, 0, object_gen
      FROM llm1527b_tree t
      JOIN llm1527b_kind k ON k.kind = t.kind
      JOIN asset a ON a.id = ('019e5f00-c401-7a10-9e00-0000015270' || lpad((k.nr * 3 + t.v)::text, 2, '0'))::uuid;
    INSERT INTO object_refresh (object_id, attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, last_refresh_at, gather_item, snapshot_gen)
    SELECT t.id, NULL, 0, CASE WHEN t.grown IS NULL THEN 6 ELSE 0 END, 6, 'periodic', 672, now() - make_interval(hours => t.grown), 'log', refresh_gen
      FROM llm1527b_tree t;
    SELECT count(*) INTO bad FROM village_object o JOIN llm1527b_tree t ON t.id = o.id JOIN object_refresh r ON r.object_id = o.id
      JOIN asset_state s ON s.asset_id = o.asset_id AND s.state = o.current_state;
    IF bad <> 49 THEN
        RAISE EXCEPTION 'LLM-1527b: planted % trees with a look, want 49', bad;
    END IF;

    -- Nobody is left standing in a trunk.
    -- The down leaves him there: he only took a step.
    UPDATE actor a SET current_y = floor(a.current_y) + 1 FROM llm1527b_tree t
     WHERE floor(a.current_x) = floor(t.x / 32) AND floor(a.current_y) = floor(t.y / 32) AND a.inside_structure_id IS NULL;
END $$;

COMMIT;
