-- LLM-1525: red oaks and white ashes in place of the last two Tiny Swords trees.
--
-- Tree 3 and Tree 4 drew purchased round trees. Three red oaks and three white
-- ashes replace them: client/assets/trees/red-oak-1..3.png and
-- white-ash-1..3.png, made by tools/landscape-art/broadleaves.py from large
-- paintings. This file sorts after LLM-1525b-hemlock.
--
-- Sheet layout (broadleaves.py): four rows. The first three are the leafy looks'
-- wind loops; the fourth holds the five still looks side by side, so their
-- src_x is not 0.
--
-- WHAT this does, for each of the two trees that exists (a fresh database has no
-- catalog, and the starter village has neither; then it does nothing):
--   1. Tree 3 becomes Red Oak and Tree 4 White Ash: name, anchor (0.93, the other
--      big trees'), no pack. Their four looks become the eight of the maples,
--      each with its season tag.
--   2. <Tree> 2 and <Tree> 3 (pinned ids) are their copies: every asset column
--      but id and name, the looks on their own sheet, and the rest default
--      (neither has one, so the copy is empty).
--   3. The 7 and 8 placed trees (pinned ids) are spread over the three, no two
--      nearest ones alike. A placed tree that stands in a look that is gone
--      (autumn, winter) takes the nearest one; the engine sets the season's own
--      at its next look.
-- Then every one of those must hold exactly, or the migration fails.
--
-- ENGINE-OWNED data (catalog and village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent: rerunning ends in the same place.

BEGIN;

DO $$
DECLARE
    oak CONSTANT uuid := 'f4376700-2b88-4a0e-8d4b-700063068c04';     -- was Tree 3
    ash CONSTANT uuid := 'a726d5fd-a740-4f39-b9f8-dc9651609b09';     -- was Tree 4
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1525c_asset (asset_id uuid PRIMARY KEY, base_id uuid NOT NULL, kind text NOT NULL, variant integer NOT NULL,
                                      name text NOT NULL, sheet text NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525c_asset
    SELECT v.* FROM (VALUES
        (oak,                                          oak, 'red-oak',   1, 'Red Oak',     'res://assets/trees/red-oak-1.png'),
        ('019e5f00-c401-7a10-9e00-000001525022'::uuid, oak, 'red-oak',   2, 'Red Oak 2',   'res://assets/trees/red-oak-2.png'),
        ('019e5f00-c401-7a10-9e00-000001525023'::uuid, oak, 'red-oak',   3, 'Red Oak 3',   'res://assets/trees/red-oak-3.png'),
        (ash,                                          ash, 'white-ash', 1, 'White Ash',   'res://assets/trees/white-ash-1.png'),
        ('019e5f00-c401-7a10-9e00-000001525032'::uuid, ash, 'white-ash', 2, 'White Ash 2', 'res://assets/trees/white-ash-2.png'),
        ('019e5f00-c401-7a10-9e00-000001525033'::uuid, ash, 'white-ash', 3, 'White Ash 3', 'res://assets/trees/white-ash-3.png')
    ) AS v(asset_id, base_id, kind, variant, name, sheet)
     WHERE EXISTS (SELECT 1 FROM asset WHERE id = v.base_id);
    IF NOT EXISTS (SELECT 1 FROM llm1525c_asset) THEN
        RETURN;
    END IF;

    -- Where each look lies on a sheet: src_x, src_y, src_w, src_h, frames, fps.
    CREATE TEMP TABLE llm1525c_look (kind text NOT NULL, state text NOT NULL, src_x integer NOT NULL, src_y integer NOT NULL, src_w integer NOT NULL,
                                 src_h integer NOT NULL, frame_count integer NOT NULL, frame_rate double precision NOT NULL,
                                 PRIMARY KEY (kind, state)) ON COMMIT DROP;
    INSERT INTO llm1525c_look VALUES
        ('red-oak', 'default',             0,   0, 144, 152, 28, 5),
        ('red-oak', 'autumn-clean',        0, 152, 144, 152, 28, 5),
        ('red-oak', 'autumn-leaves',       0, 304, 144, 152, 28, 5),
        ('red-oak', 'autumn-bare',         0, 456, 144, 152,  1, 0),
        ('red-oak', 'winter-clean',      144, 456, 144, 152,  1, 0),
        ('red-oak', 'winter-leaves',     288, 456, 144, 152,  1, 0),
        ('red-oak', 'winter-snowy-top',  432, 456, 144, 152,  1, 0),
        ('red-oak', 'winter-snowy',      576, 456, 144, 152,  1, 0),
        ('white-ash', 'default',             0,   0, 112, 144, 36, 6),
        ('white-ash', 'autumn-clean',        0, 144, 112, 144, 36, 6),
        ('white-ash', 'autumn-leaves',       0, 288, 112, 144, 36, 6),
        ('white-ash', 'autumn-bare',         0, 432, 112, 144,  1, 0),
        ('white-ash', 'winter-clean',      112, 432, 112, 144,  1, 0),
        ('white-ash', 'winter-leaves',     224, 432, 112, 144,  1, 0),
        ('white-ash', 'winter-snowy-top',  336, 432, 112, 144,  1, 0),
        ('white-ash', 'winter-snowy',      448, 432, 112, 144,  1, 0);
    CREATE TEMP TABLE llm1525c_want ON COMMIT DROP AS
    SELECT v.asset_id, l.state::varchar(30) AS state, v.sheet::varchar(200) AS sheet, l.src_x, l.src_y, l.src_w, l.src_h, l.frame_count, l.frame_rate
      FROM llm1525c_asset v JOIN llm1525c_look l ON l.kind = v.kind;

    -- 1. The old trees are the first oak and the first ash.
    UPDATE asset a
       SET name = v.name, anchor_x = 0.5, anchor_y = 0.93, render_scale = 2, pack_id = NULL, source_file = NULL
      FROM llm1525c_asset v
     WHERE a.id = v.asset_id AND v.variant = 1;

    -- 2. The copies: their base's columns, their own id and name.
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT v.asset_id, v.name, m.category, m.default_state, m.anchor_x, m.anchor_y, m.layer, m.pack_id, m.interior, m.fits_slot,
           m.source_file, m.rotation_algo, m.transition_spread_seconds, m.is_obstacle, m.is_passage, m.z_index,
           m.footprint_left, m.footprint_right, m.footprint_top, m.footprint_bottom, m.door_offset_x, m.door_offset_y,
           m.visible_when_inside, m.stand_offset_x, m.stand_offset_y, m.occupied_min_count, m.occupied_night_only, m.render_scale
      FROM llm1525c_asset v JOIN asset m ON m.id = v.base_id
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

    -- The looks: the old autumn and winter go (their tags with them), the eight come.
    DELETE FROM asset_state s USING llm1525c_asset v
     WHERE s.asset_id = v.asset_id AND s.state NOT IN (SELECT l.state FROM llm1525c_look l WHERE l.kind = v.kind);
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT * FROM llm1525c_want
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- A look other than default shows by its season tag, as the maples' do.
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'season-' || s.state
      FROM asset_state s JOIN llm1525c_asset v ON v.asset_id = s.asset_id
     WHERE s.state <> 'default'
    ON CONFLICT DO NOTHING;

    DELETE FROM asset_refresh_default WHERE asset_id IN (SELECT asset_id FROM llm1525c_asset WHERE variant <> 1);
    INSERT INTO asset_refresh_default (asset_id, attribute, amount, available_quantity, max_quantity, refresh_mode,
                                       refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)
    SELECT v.asset_id, d.attribute, d.amount, d.available_quantity, d.max_quantity, d.refresh_mode,
           d.refresh_period_hours, d.dwell_amount, d.dwell_period_minutes, d.gather_item
      FROM asset_refresh_default d JOIN llm1525c_asset v ON v.base_id = d.asset_id
     WHERE v.variant <> 1;

    -- 3. The placed trees, each to its variant. West to east.
    CREATE TEMP TABLE llm1525c_place (object_id uuid PRIMARY KEY, kind text NOT NULL, variant integer NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525c_place VALUES
        ('019da6c9-4929-775f-a7ac-02bf5a757438', 'red-oak', 1),  -- 62, -2215
        ('019da6ea-ea5a-7b23-8726-4aef0a9cc370', 'red-oak', 2),  -- 119, 347
        ('019da6c8-9fd2-72ca-9fab-8da4c834b5aa', 'red-oak', 3),  -- 1162, -2445
        ('019da6c9-c0a1-755a-828a-d785fa4c98a8', 'red-oak', 2),  -- 1276, -2323
        ('019da6eb-1976-73d0-92ba-61bfa806f71d', 'red-oak', 3),  -- 1806, 1170
        ('019da6c9-99e5-7ea2-abdb-fdff186801ae', 'red-oak', 3),  -- 1835, -1812
        ('019d98cb-c032-7481-b015-76f7ba4b1314', 'red-oak', 1),  -- 4095, 234
        ('019da6eb-5cf2-7979-bce9-2778332ac0d8', 'white-ash', 1),  -- 27, 521
        ('019da6c9-e179-75b6-bbd5-7b42657cf887', 'white-ash', 2),  -- 118, -2196
        ('019da6eb-3711-7231-8c61-37e59b9fb599', 'white-ash', 3),  -- 176, 1366
        ('019dc1c4-898c-781c-ac72-b8103ff852a2', 'white-ash', 2),  -- 291, 53
        ('019da6eb-8eb5-7e9a-8f15-9f2537fc85f8', 'white-ash', 1),  -- 833, 1447
        ('019da6c9-2bd7-7c89-a1be-93f98573d169', 'white-ash', 3),  -- 1731, -1744
        ('019da6c9-7133-7d86-85de-80343662bec4', 'white-ash', 1),  -- 1875, -1671
        ('019d98cb-df84-7a60-862c-e33f9b3cc165', 'white-ash', 2);  -- 4429, 336

    -- Only a tree still of its kind moves (a placed id hand-switched to some
    -- other asset is left alone). An unlisted one stays the first of its kind.
    UPDATE village_object o
       SET asset_id = v.asset_id
      FROM llm1525c_place p JOIN llm1525c_asset v ON v.kind = p.kind AND v.variant = p.variant
     WHERE o.id = p.object_id AND o.asset_id IN (SELECT asset_id FROM llm1525c_asset WHERE kind = p.kind);
    UPDATE village_object o
       SET current_state = CASE o.current_state WHEN 'autumn' THEN 'autumn-leaves' WHEN 'winter' THEN 'winter-clean' ELSE 'default' END
      FROM llm1525c_asset v
     WHERE o.asset_id = v.asset_id AND o.current_state NOT IN (SELECT l.state FROM llm1525c_look l WHERE l.kind = v.kind);

    -- Every look of every tree, exactly, and only those.
    SELECT count(*) INTO bad FROM (
        (SELECT * FROM llm1525c_want
         EXCEPT
         SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525c_asset v ON v.asset_id = s.asset_id)
        UNION ALL
        (SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525c_asset v ON v.asset_id = s.asset_id
         EXCEPT
         SELECT * FROM llm1525c_want)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525c: % state rows differ from the authored values', bad;
    END IF;

    SELECT count(*) INTO bad
      FROM asset_state s JOIN llm1525c_asset v ON v.asset_id = s.asset_id
     WHERE ARRAY(SELECT t.tag::text FROM asset_state_tag t WHERE t.state_id = s.id)
           <> CASE WHEN s.state = 'default' THEN ARRAY[]::text[] ELSE ARRAY['season-' || s.state] END;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525c: % oak/ash looks have other tags than their season tag', bad;
    END IF;

    SELECT count(*) INTO bad
      FROM llm1525c_place p JOIN village_object o ON o.id = p.object_id JOIN llm1525c_asset v ON v.kind = p.kind AND v.variant = p.variant
     WHERE o.asset_id <> v.asset_id AND o.asset_id IN (SELECT asset_id FROM llm1525c_asset WHERE kind = p.kind);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525c: % placed oaks/ashes are not on their variant', bad;
    END IF;
END $$;

COMMIT;
