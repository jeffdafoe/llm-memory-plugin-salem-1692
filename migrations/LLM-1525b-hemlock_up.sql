-- LLM-1525: our own hemlocks in place of the shorter Tiny Swords evergreen.
--
-- Tree 1 drew a purchased evergreen, as Tree 2 did before the white pines
-- (LLM-1525-white-pine; this file sorts after it). Three eastern hemlocks
-- replace it: client/assets/trees/hemlock-1.png to -3.png, made by
-- tools/landscape-art/evergreens.py from large paintings.
--
-- Sheet layout (evergreens.py): 144x208 frames, two rows. `default` is 28
-- frames at 5 fps, the light-wind loop; `winter-snowy` is one still frame.
-- Its other seasons show default, as Tree 1's did.
--
-- WHAT this does, if Tree 1 exists (a fresh database has no catalog, and the
-- starter village has no Tree 1; then it does nothing):
--   1. Tree 1 becomes Hemlock: its name, its anchor (0.93, the other big
--      trees'), no pack, and its two states on hemlock-1.png.
--   2. Hemlock 2 and Hemlock 3 (pinned ids) are its copies: every asset column
--      but id and name, the two states on their own sheet, the same season
--      tag, and its rest default (it has none, so the copy is empty).
--   3. The 14 placed trees (pinned ids) are spread over the three, so that no
--      two near neighbours are alike.
-- Then every one of those must hold exactly, or the migration fails.
--
-- ENGINE-OWNED data (catalog and village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: rerunning ends in the same place.

BEGIN;

DO $$
DECLARE
    hemlock CONSTANT uuid := 'd910f138-8137-4be4-a765-c7ca3c541c99';     -- was Tree 1
    hemlock2 CONSTANT uuid := '019e5f00-c401-7a10-9e00-000001525012';
    hemlock3 CONSTANT uuid := '019e5f00-c401-7a10-9e00-000001525013';
    bad integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = hemlock) THEN
        RETURN;
    END IF;

    CREATE TEMP TABLE llm1525b_asset (asset_id uuid PRIMARY KEY, variant integer NOT NULL, name text NOT NULL, sheet text NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525b_asset VALUES
        (hemlock,  1, 'Hemlock',   'res://assets/trees/hemlock-1.png'),
        (hemlock2, 2, 'Hemlock 2', 'res://assets/trees/hemlock-2.png'),
        (hemlock3, 3, 'Hemlock 3', 'res://assets/trees/hemlock-3.png');

    CREATE TEMP TABLE llm1525b_look (state text PRIMARY KEY, src_y integer NOT NULL, frame_count integer NOT NULL, frame_rate double precision NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525b_look VALUES
        ('default',        0, 28, 5),
        ('winter-snowy', 208,  1, 0);

    -- 1. The old evergreen is the first hemlock.
    UPDATE asset
       SET name = 'Hemlock', anchor_x = 0.5, anchor_y = 0.93, render_scale = 2, pack_id = NULL, source_file = NULL
     WHERE id = hemlock;

    -- 2. The other two: its columns, their own id and name.
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT v.asset_id, v.name, m.category, m.default_state, m.anchor_x, m.anchor_y, m.layer, m.pack_id, m.interior, m.fits_slot,
           m.source_file, m.rotation_algo, m.transition_spread_seconds, m.is_obstacle, m.is_passage, m.z_index,
           m.footprint_left, m.footprint_right, m.footprint_top, m.footprint_bottom, m.door_offset_x, m.door_offset_y,
           m.visible_when_inside, m.stand_offset_x, m.stand_offset_y, m.occupied_min_count, m.occupied_night_only, m.render_scale
      FROM llm1525b_asset v JOIN asset m ON m.id = hemlock
     WHERE v.variant <> 1
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
           anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, layer = EXCLUDED.layer,
           pack_id = EXCLUDED.pack_id, interior = EXCLUDED.interior, fits_slot = EXCLUDED.fits_slot,
           source_file = EXCLUDED.source_file, rotation_algo = EXCLUDED.rotation_algo,
           transition_spread_seconds = EXCLUDED.transition_spread_seconds, is_obstacle = EXCLUDED.is_obstacle,
           is_passage = EXCLUDED.is_passage, z_index = EXCLUDED.z_index,
           footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
           footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom,
           door_offset_x = EXCLUDED.door_offset_x, door_offset_y = EXCLUDED.door_offset_y,
           visible_when_inside = EXCLUDED.visible_when_inside, stand_offset_x = EXCLUDED.stand_offset_x,
           stand_offset_y = EXCLUDED.stand_offset_y, occupied_min_count = EXCLUDED.occupied_min_count,
           occupied_night_only = EXCLUDED.occupied_night_only, render_scale = EXCLUDED.render_scale;

    -- Both looks of every hemlock on its sheet, in its row.
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT v.asset_id, l.state, v.sheet, 0, l.src_y, 144, 208, l.frame_count, l.frame_rate
      FROM llm1525b_asset v CROSS JOIN llm1525b_look l
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- The snowy look shows by its season tag (LLM-1240 gave Tree 1 the same).
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'season-winter-snowy'
      FROM asset_state s JOIN llm1525b_asset v ON v.asset_id = s.asset_id
     WHERE s.state = 'winter-snowy'
    ON CONFLICT DO NOTHING;

    -- Its rest default, for new placements of the copies: replaced by a fresh
    -- copy, so a rerun repairs a hand edit.
    DELETE FROM asset_refresh_default WHERE asset_id IN (hemlock2, hemlock3);
    INSERT INTO asset_refresh_default (asset_id, attribute, amount, available_quantity, max_quantity, refresh_mode,
                                       refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)
    SELECT v.asset_id, d.attribute, d.amount, d.available_quantity, d.max_quantity, d.refresh_mode,
           d.refresh_period_hours, d.dwell_amount, d.dwell_period_minutes, d.gather_item
      FROM asset_refresh_default d CROSS JOIN llm1525b_asset v
     WHERE d.asset_id = hemlock AND v.variant <> 1;

    -- 3. The placed trees, each to its hemlock. Ordered by position, west to east.
    CREATE TEMP TABLE llm1525b_place (object_id uuid PRIMARY KEY, variant integer NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525b_place VALUES
        ('019da735-3c33-70f5-9fe2-7ae678e2412a', 1),  -- -356, -2306
        ('019da6e7-30a1-7c19-81e5-c0b9ae63ced4', 2),  -- -304, -720
        ('019da734-d3b9-7c31-8961-08439e2186a1', 3),  -- -292, -2549
        ('019dc5f1-24e1-7e48-96c8-62161f74bf13', 2),  -- -24, -1663
        ('019dc5f1-3bcd-7b66-ae8e-e11672cfef9e', 1),  -- 7, -1464
        ('019da6e6-dae7-7055-b65a-f1ce6f926001', 3),  -- 34, -609
        ('019da6e8-3091-7fbb-be7a-9e2ca3dd07c6', 1),  -- 113, -3001
        ('019da6e8-748c-732d-a909-271a37daf041', 2),  -- 176, -2806
        ('019da6e8-1a64-7a78-9648-99d3eef5b2b2', 3),  -- 240, -2616
        ('019da6e8-54d0-7794-be37-d4cc7a8604f4', 1),  -- 356, -2578
        ('019da6e9-0396-7a1c-aba3-b1391e2e40f2', 2),  -- 462, -2605
        ('019da6e9-1b6d-779c-ae1f-2460fb862ad8', 3),  -- 545, -2765
        ('019dc5f4-4790-74f6-aab6-bf065fef03c9', 1),  -- 846, -1123
        ('019dc5f4-62ac-7fe3-8816-f3d6666b2092', 2);  -- 960, -1192

    -- Only a tree still of this kind moves (a placed id hand-switched to some
    -- other asset is left alone). An unlisted one stays Hemlock.
    UPDATE village_object o
       SET asset_id = v.asset_id
      FROM llm1525b_place p JOIN llm1525b_asset v ON v.variant = p.variant
     WHERE o.id = p.object_id AND o.asset_id IN (SELECT asset_id FROM llm1525b_asset);

    -- Every hemlock has exactly the two states, with exactly these values.
    SELECT count(*) INTO bad FROM (
        (SELECT v.asset_id, l.state, v.sheet, 0 AS src_x, l.src_y, 144 AS src_w, 208 AS src_h, l.frame_count, l.frame_rate
           FROM llm1525b_asset v CROSS JOIN llm1525b_look l
         EXCEPT
         SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525b_asset v ON v.asset_id = s.asset_id)
        UNION ALL
        (SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525b_asset v ON v.asset_id = s.asset_id
         EXCEPT
         SELECT v.asset_id, l.state, v.sheet, 0, l.src_y, 144, 208, l.frame_count, l.frame_rate
           FROM llm1525b_asset v CROSS JOIN llm1525b_look l)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525b: % hemlock state rows differ from the authored values', bad;
    END IF;

    -- One tag each, on the snowy look.
    SELECT count(*) INTO bad
      FROM asset_state s JOIN llm1525b_asset v ON v.asset_id = s.asset_id
     WHERE ARRAY(SELECT t.tag::text FROM asset_state_tag t WHERE t.state_id = s.id)
           <> CASE WHEN s.state = 'winter-snowy' THEN ARRAY['season-winter-snowy'] ELSE ARRAY[]::text[] END;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525b: % hemlock states have other tags than the snowy look''s season tag', bad;
    END IF;

    -- Each pinned tree that exists, and is a hemlock, is on its variant.
    SELECT count(*) INTO bad
      FROM llm1525b_place p JOIN village_object o ON o.id = p.object_id JOIN llm1525b_asset v ON v.variant = p.variant
     WHERE o.asset_id <> v.asset_id AND o.asset_id IN (SELECT asset_id FROM llm1525b_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525b: % placed hemlocks are not on their variant', bad;
    END IF;

    -- The three rest alike.
    SELECT count(*) INTO bad
      FROM llm1525b_asset v
     WHERE (SELECT coalesce(jsonb_agg(to_jsonb(d) - 'id' - 'asset_id' ORDER BY d.attribute, d.gather_item), '[]') FROM asset_refresh_default d WHERE d.asset_id = v.asset_id)
           <> (SELECT coalesce(jsonb_agg(to_jsonb(d) - 'id' - 'asset_id' ORDER BY d.attribute, d.gather_item), '[]') FROM asset_refresh_default d WHERE d.asset_id = hemlock);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525b: % hemlocks rest differently from the first', bad;
    END IF;
END $$;

COMMIT;
