-- LLM-1623: Moses James's corn field, west of his carrots: 59 plants in eight rows, on earth
-- of its own, with the trees that stand there left standing.
--
-- The plants show the month (sim/calendar_art.go) and have no stock: his corn is in the crib
-- (LLM-1623b). They have no name, so nobody takes one for a place, and they are no obstacle.
-- They lie as in the picture that Jeff approved on 2026-12-29. Every third one is a "Corn" or
-- a "Corn 2", which are the shocks in autumn. "Corn 4" is new here: the other plant of the
-- sheet, with stubble in autumn as "Corn 3" has.
--
-- Plants and crib carry one tag, field:<id>, so that they can be handled as one thing
-- (LLM-1635). The grass that became earth is kept in llm1623_ground, for the down.
--
-- A village without Moses gets "Corn 4" only. A rerun does nothing where the field lies.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle, render_scale)
SELECT '16230000-0000-4000-8000-000000000006', 'Corn 4', category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle, render_scale
  FROM asset WHERE id = '16230000-0000-4000-8000-000000000003'
ON CONFLICT (id) DO NOTHING;
INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
SELECT '16230000-0000-4000-8000-000000000006', state, sheet, src_x, 76, src_w, src_h, frame_count, frame_rate
  FROM asset_state WHERE asset_id = '16230000-0000-4000-8000-000000000003' ORDER BY id
ON CONFLICT (asset_id, state) DO NOTHING;
INSERT INTO asset_state_tag (state_id, tag)
SELECT mine.id, t.tag
  FROM asset_state s JOIN asset_state_tag t ON t.state_id = s.id
  JOIN asset_state mine ON mine.asset_id = '16230000-0000-4000-8000-000000000006' AND mine.state = s.state
 WHERE s.asset_id = '16230000-0000-4000-8000-000000000003'
ON CONFLICT DO NOTHING;

DO $$
DECLARE
    moses CONSTANT uuid := '019da6ae-3376-73fc-8872-1cbb3ada1c78';
    tile record;
    land village_terrain%ROWTYPE;
    spot integer;
    was integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM actor WHERE id = moses) OR to_regclass('llm1623_ground') IS NOT NULL THEN
        RETURN;
    END IF;
    SELECT * INTO land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR land.corner_x > -68 OR land.corner_y > -41 OR land.corner_x + land.width <= -61 OR land.corner_y + land.height <= -25 THEN
        RAISE EXCEPTION 'LLM-1623: the village has no land where the field goes';
    END IF;
    CREATE TABLE llm1623_ground (x integer NOT NULL, y integer NOT NULL, was integer NOT NULL, PRIMARY KEY (x, y));
    -- The earth, with a ragged edge as the old field has.
    FOR tile IN SELECT x, y FROM generate_series(-68, -61) x, generate_series(-41, -25) y
                 WHERE (x, y) NOT IN ((-68, -41), (-67, -41), (-68, -36), (-68, -35), (-68, -29), (-68, -25), (-67, -25)) LOOP
        spot := (tile.y - land.corner_y) * land.width + tile.x - land.corner_x;
        was := get_byte(land.data, spot);
        IF was IN (2, 3, 7, 9) THEN
            INSERT INTO llm1623_ground VALUES (tile.x, tile.y, was);
            land.data := set_byte(land.data, spot, 1);
        ELSIF was <> 1 THEN
            RAISE EXCEPTION 'LLM-1623: tile (%, %) is %, not open ground', tile.x, tile.y, was;
        END IF;
    END LOOP;
    UPDATE village_terrain SET data = land.data, updated_by = 'LLM-1623c', updated_at = now() WHERE id = 1;

    -- snapshot_gen rides the newest, so the first checkpoint keeps the rows.
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, tags, snapshot_gen)
    SELECT ('16230000-0000-4000-8000-0000000001' || lpad(v.n::text, 2, '0'))::uuid, v.x, v.y, 'home', 'stubble', '',
           ('16230000-0000-4000-8000-00000000000' || v.kind)::uuid, moses, 'closed', '{field:16230000-0000-4000-8000-0000000000f1}',
           (SELECT max(snapshot_gen) FROM village_object)
      FROM (VALUES      -- number, which corn, and where
        (1, 2, -2142, -1262), (2, 6, -2099, -1255), (3, 3, -2069, -1260), (4, 1, -2039, -1259), (5, 6, -1979, -1257), (6, 1, -1949, -1256),
        (7, 6, -1906, -1258), (8, 6, -2129, -1196), (9, 6, -2086, -1198), (10, 2, -2056, -1194), (11, 6, -2026, -1193), (12, 6, -1996, -1195),
        (13, 1, -1966, -1191), (14, 6, -1936, -1190), (15, 6, -1906, -1192), (16, 1, -2103, -1132), (17, 3, -2060, -1128), (18, 6, -2030, -1127),
        (19, 2, -2000, -1129), (20, 6, -1970, -1134), (21, 3, -1940, -1133), (22, 1, -1910, -1126), (23, 1, -2137, -1064), (24, 6, -2107, -1066),
        (25, 6, -2064, -1062), (26, 1, -2034, -1070), (27, 6, -2004, -1063), (28, 6, -1974, -1068), (29, 2, -1944, -1067), (30, 6, -1914, -1069),
        (31, 3, -2124, -998), (32, 1, -2064, -1005), (33, 6, -2021, -1004), (34, 3, -1991, -1006), (35, 1, -1961, -1002), (36, 3, -1931, -1001),
        (37, 6, -1901, -1003), (38, 6, -2128, -941), (39, 1, -2098, -934), (40, 6, -2068, -939), (41, 6, -2025, -938), (42, 6, -1965, -936),
        (43, 1, -1905, -937), (44, 2, -2132, -875), (45, 6, -2102, -877), (46, 3, -2072, -873), (47, 1, -2042, -872), (48, 3, -1999, -874),
        (49, 6, -1969, -870), (50, 1, -1939, -878), (51, 6, -1909, -871), (52, 6, -2119, -809), (53, 6, -2089, -811), (54, 2, -2059, -807),
        (55, 6, -2029, -806), (56, 6, -1986, -808), (57, 1, -1956, -813), (58, 6, -1926, -812), (59, 6, -1896, -814)
           ) v (n, kind, x, y);
END $$;

COMMIT;
