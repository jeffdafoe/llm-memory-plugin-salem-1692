-- LLM-1525: our own white pines in place of the taller Tiny Swords evergreen.
--
-- Tree 2 drew a purchased evergreen that never matched our painted trees. Four
-- white pines replace it: client/assets/trees/white-pine-1.png to -4.png, made
-- by tools/landscape-art/evergreens.py from large paintings. The fourth is
-- storm-battered (a broken top, one long low limb) and is meant to be rare.
--
-- Sheet layout (evergreens.py): 144x256 frames, two rows. `default` is 28
-- frames at 5 fps, the light-wind loop; `winter-snowy` is one still frame.
-- An evergreen has no autumn or bare look, so its other seasons show default,
-- as Tree 2's did.
--
-- WHAT this does, if Tree 2 exists (a fresh database has no catalog, and the
-- starter village has no Tree 2; then it does nothing):
--   1. Tree 2 becomes White Pine: its name, its anchor (0.93, the other big
--      trees'), no pack, and its two states on white-pine-1.png.
--   2. White Pine 2, White Pine 3 and White Pine (Storm-battered) (pinned ids)
--      are its copies: every asset column but id and name, the two states on
--      their own sheet, the same season tags, and its rest default (shade).
--   3. The 12 placed trees (pinned ids) are spread over the four, so that no
--      two near neighbours are alike; one is storm-battered. Their
--      object_refresh rows, and the Picnic Area's name, stay with them.
-- Then every one of those must hold exactly, or the migration fails.
--
-- ENGINE-OWNED data (catalog and village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: rerunning ends in the same place.

BEGIN;

DO $$
DECLARE
    pine CONSTANT uuid := '947edda8-5601-4b7d-b81c-be28234a48e6';     -- was Tree 2
    pine2 CONSTANT uuid := '019e5f00-c401-7a10-9e00-000001525002';
    pine3 CONSTANT uuid := '019e5f00-c401-7a10-9e00-000001525003';
    battered CONSTANT uuid := '019e5f00-c401-7a10-9e00-000001525004';
    bad integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = pine) THEN
        RETURN;
    END IF;

    CREATE TEMP TABLE llm1525_asset (asset_id uuid PRIMARY KEY, variant integer NOT NULL, name text NOT NULL, sheet text NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525_asset VALUES
        (pine,     1, 'White Pine',                  'res://assets/trees/white-pine-1.png'),
        (pine2,    2, 'White Pine 2',                'res://assets/trees/white-pine-2.png'),
        (pine3,    3, 'White Pine 3',                'res://assets/trees/white-pine-3.png'),
        (battered, 4, 'White Pine (Storm-battered)', 'res://assets/trees/white-pine-4.png');

    CREATE TEMP TABLE llm1525_look (state text PRIMARY KEY, src_y integer NOT NULL, frame_count integer NOT NULL, frame_rate double precision NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525_look VALUES
        ('default',        0, 28, 5),
        ('winter-snowy', 256,  1, 0);

    -- 1. The old evergreen is the first white pine.
    UPDATE asset
       SET name = 'White Pine', anchor_x = 0.5, anchor_y = 0.93, render_scale = 2, pack_id = NULL, source_file = NULL
     WHERE id = pine;

    -- 2. The other three: its columns, their own id and name.
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT v.asset_id, v.name, m.category, m.default_state, m.anchor_x, m.anchor_y, m.layer, m.pack_id, m.interior, m.fits_slot,
           m.source_file, m.rotation_algo, m.transition_spread_seconds, m.is_obstacle, m.is_passage, m.z_index,
           m.footprint_left, m.footprint_right, m.footprint_top, m.footprint_bottom, m.door_offset_x, m.door_offset_y,
           m.visible_when_inside, m.stand_offset_x, m.stand_offset_y, m.occupied_min_count, m.occupied_night_only, m.render_scale
      FROM llm1525_asset v JOIN asset m ON m.id = pine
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

    -- Both looks of every pine on its sheet, in its row.
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT v.asset_id, l.state, v.sheet, 0, l.src_y, 144, 256, l.frame_count, l.frame_rate
      FROM llm1525_asset v CROSS JOIN llm1525_look l
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- The snowy look shows by its season tag (LLM-1240 gave Tree 2 the same).
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'season-winter-snowy'
      FROM asset_state s JOIN llm1525_asset v ON v.asset_id = s.asset_id
     WHERE s.state = 'winter-snowy'
    ON CONFLICT DO NOTHING;

    -- Its rest default, for new placements of the copies: replaced by a fresh
    -- copy, so a rerun repairs a hand edit.
    DELETE FROM asset_refresh_default WHERE asset_id IN (pine2, pine3, battered);
    INSERT INTO asset_refresh_default (asset_id, attribute, amount, available_quantity, max_quantity, refresh_mode,
                                       refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)
    SELECT v.asset_id, d.attribute, d.amount, d.available_quantity, d.max_quantity, d.refresh_mode,
           d.refresh_period_hours, d.dwell_amount, d.dwell_period_minutes, d.gather_item
      FROM asset_refresh_default d CROSS JOIN llm1525_asset v
     WHERE d.asset_id = pine AND v.variant <> 1;

    -- 3. The placed trees, each to its pine. Ordered by position, west to east.
    CREATE TEMP TABLE llm1525_place (object_id uuid PRIMARY KEY, variant integer NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525_place VALUES
        ('019da735-0836-7e1a-aa78-5b6cbfc2a42f', 1),  -- -429, -2468
        ('019da734-afc0-7d40-b2d9-34aef6440698', 2),  -- -353, -2443
        ('019da734-8b7b-736e-90e6-26bb0139d47f', 3),  -- -227, -2392
        ('019da6e7-0953-7ad8-b0a6-8f5ef1152e90', 2),  -- -110, -845
        ('019dc5f1-088a-7310-8561-cd455bf63a30', 1),  -- -21, -1632
        ('019da6e7-ffaf-7167-93fe-914565c34608', 1),  -- 6, -2798
        ('019da6e8-e4c2-711f-8581-45e9811ee54f', 4),  -- 132, -2576: the storm-battered one
        ('019da6e9-3c39-7f89-9476-83a19b72dbca', 2),  -- 368, -2782
        ('019da6e7-6e19-7436-a3fd-7aa0d7992656', 3),  -- 467, -2517
        ('019da6e7-cb7d-7924-9011-3873b156705a', 1),  -- 620, -2554
        ('019da6e7-a76a-7ea5-aa45-260645356ee3', 3),  -- 642, -2804
        ('019dc5f4-306f-7607-a887-a8941c4bf176', 3);  -- 891, -1257: the Picnic Area, the fullest shade

    -- Only a tree still of this kind moves (a placed id hand-switched to some
    -- other asset is left alone). An unlisted one stays White Pine.
    UPDATE village_object o
       SET asset_id = v.asset_id
      FROM llm1525_place p JOIN llm1525_asset v ON v.variant = p.variant
     WHERE o.id = p.object_id AND o.asset_id IN (SELECT asset_id FROM llm1525_asset);

    -- Every pine has exactly the two states, with exactly these values.
    SELECT count(*) INTO bad FROM (
        (SELECT v.asset_id, l.state, v.sheet, 0 AS src_x, l.src_y, 144 AS src_w, 256 AS src_h, l.frame_count, l.frame_rate
           FROM llm1525_asset v CROSS JOIN llm1525_look l
         EXCEPT
         SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525_asset v ON v.asset_id = s.asset_id)
        UNION ALL
        (SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525_asset v ON v.asset_id = s.asset_id
         EXCEPT
         SELECT v.asset_id, l.state, v.sheet, 0, l.src_y, 144, 256, l.frame_count, l.frame_rate
           FROM llm1525_asset v CROSS JOIN llm1525_look l)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525: % white pine state rows differ from the authored values', bad;
    END IF;

    -- One tag each, on the snowy look.
    SELECT count(*) INTO bad
      FROM asset_state s JOIN llm1525_asset v ON v.asset_id = s.asset_id
     WHERE ARRAY(SELECT t.tag::text FROM asset_state_tag t WHERE t.state_id = s.id)
           <> CASE WHEN s.state = 'winter-snowy' THEN ARRAY['season-winter-snowy'] ELSE ARRAY[]::text[] END;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525: % white pine states have other tags than the snowy look''s season tag', bad;
    END IF;

    -- Each pinned tree that exists, and is a white pine, is on its variant.
    SELECT count(*) INTO bad
      FROM llm1525_place p JOIN village_object o ON o.id = p.object_id JOIN llm1525_asset v ON v.variant = p.variant
     WHERE o.asset_id <> v.asset_id AND o.asset_id IN (SELECT asset_id FROM llm1525_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525: % placed white pines are not on their variant', bad;
    END IF;

    -- The four rest alike.
    SELECT count(*) INTO bad
      FROM llm1525_asset v
     WHERE (SELECT coalesce(jsonb_agg(to_jsonb(d) - 'id' - 'asset_id' ORDER BY d.attribute, d.gather_item), '[]') FROM asset_refresh_default d WHERE d.asset_id = v.asset_id)
           <> (SELECT coalesce(jsonb_agg(to_jsonb(d) - 'id' - 'asset_id' ORDER BY d.attribute, d.gather_item), '[]') FROM asset_refresh_default d WHERE d.asset_id = pine);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525: % white pines rest differently from the first', bad;
    END IF;
END $$;

COMMIT;
