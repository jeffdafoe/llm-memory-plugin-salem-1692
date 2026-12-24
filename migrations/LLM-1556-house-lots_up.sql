-- LLM-1556: house lots where the Large Mansion and its moat were.
--
-- Jeff (2026-12-24): the mansion is not repainted. Four lots take its place, two on
-- each side of a lane, marked by survey stakes and cleared to the earth, ready for
-- the day somebody builds. The mansion was the Tiny Swords Blue Castle, bought art.
--
-- THE CATALOG, on every database: a survey post and three stakes, our own art,
-- made by tools/landscape-art/house_lots.py (its --check compares this file's rows
-- with the art). They have no display_name on purpose: a named thing is a place to
-- the villagers. What a player reads on one is in the client, by the category.
--
-- THE PLACE, only where the mansion stands.
--   * The lots are 10 wide by 9 deep, their top left tiles at world tiles (67, 25),
--     (79, 25), (67, 39) and (79, 39). A LOT IS ITS POST, the placement at its corner by
--     the lane, with a fixed id, so an owner can be tied to it later. The three
--     stakes are only its other corners. House West (Medium), the largest house,
--     stands with its anchor on the lot's tile (4, 6).
--   * The High Stone Gate comes up from the mansion's bridge to the road, to be the
--     lane's entrance. It takes the name "House Lots" and a structure row, which
--     makes the place common knowledge, as with the burying ground's gate stone.
--     Its pin (0, 4) is on the lane, where people who walk there stand. The policy
--     is closed: nobody "enters" a gate.
--   * The raspberry bushes, the birches and the rocks stay as they are.
--
-- THE GROUND: 314 tiles. The moat's 63 (one lies in the road, three were under the
-- building) become grass, lane or lot, the old way round it becomes grass, and
-- 193 are cleared ground (terrain 9, new in this version of the engine and the
-- client). The river on the west side is not touched. The old ground is kept in
-- llm1556_ground. Tiles are counted from world (0, 0), and their place in the grid
-- is worked out from its size: 220x180 has (0, 0) at tile (60, 112), 260x204 at
-- (100, 136).
--
-- A duck that swims on the moat goes to the river: a duck finds water only within 8
-- tiles. Whoever stands where a stake comes steps one tile south.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. The
-- engine before this one refuses land with a tile 9, so going back to it needs the
-- down first. Convergent: a rerun writes the catalog back as authored and leaves
-- the place alone.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    mansion CONSTANT uuid := '019d98b1-0a77-7f6b-81ee-39fd9350f62f';
    castle  CONSTANT uuid := 'fa40c8ce-1494-480c-b7b8-7314ff068c3d';
    gate    CONSTANT uuid := '019d98c9-a0f8-72fc-94b7-208641bcbf13';
    arch    CONSTANT uuid := '6841e98c-4f59-4fff-b3dc-cfff6a222a44';
    land bytea;
    wide integer;
    high integer;
    spot integer;
    old integer;
    object_gen bigint;
    structure_gen bigint;
    bad integer;
    tile record;
BEGIN
    CREATE TEMP TABLE llm1556_asset (id uuid PRIMARY KEY, name text UNIQUE) ON COMMIT DROP;
    INSERT INTO llm1556_asset VALUES
        ('4c983a73-be4c-5dc9-ac23-b03e01bebc5e', 'Survey Post'),
        ('3cf313a8-2794-51c7-8751-f1a53273d8e0', 'Survey Stake 1'),
        ('b08e5a4c-90f4-5968-b308-e551d330d58f', 'Survey Stake 2'),
        ('eecab24f-f5cf-57b9-8214-954ea235a1bc', 'Survey Stake 3');

    -- One row a state: the piece, its state, where the frame is on the sheet, its
    -- size, and the pixel that stands on the placement's spot.
    CREATE TEMP TABLE llm1556_state (name text, state text, x integer, y integer, w integer, h integer,
                                     anchor_px integer, anchor_py integer, PRIMARY KEY (name, state)) ON COMMIT DROP;
    INSERT INTO llm1556_state VALUES
        ('Survey Post', 'default', 0, 0, 60, 64, 24, 54), ('Survey Post', 'autumn', 0, 64, 60, 64, 24, 54),
        ('Survey Post', 'winter-clean', 0, 128, 60, 64, 24, 54), ('Survey Post', 'winter-snowy', 0, 192, 60, 64, 24, 54),
        ('Survey Stake 1', 'default', 60, 15, 60, 49, 24, 39), ('Survey Stake 1', 'autumn', 60, 79, 60, 49, 24, 39),
        ('Survey Stake 1', 'winter-clean', 60, 143, 60, 49, 24, 39), ('Survey Stake 1', 'winter-snowy', 60, 207, 60, 49, 24, 39),
        ('Survey Stake 2', 'default', 120, 15, 60, 49, 24, 39), ('Survey Stake 2', 'autumn', 120, 79, 60, 49, 24, 39),
        ('Survey Stake 2', 'winter-clean', 120, 143, 60, 49, 24, 39), ('Survey Stake 2', 'winter-snowy', 120, 207, 60, 49, 24, 39),
        ('Survey Stake 3', 'default', 180, 15, 60, 49, 24, 39), ('Survey Stake 3', 'autumn', 180, 79, 60, 49, 24, 39),
        ('Survey Stake 3', 'winter-clean', 180, 143, 60, 49, 24, 39), ('Survey Stake 3', 'winter-snowy', 180, 207, 60, 49, 24, 39);

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT a.id, a.name, 'survey', 'default', s.anchor_px::double precision / s.w, s.anchor_py::double precision / s.h, 'objects', NULL, false, NULL,
           NULL, 'random_per_object', 0, true, false, 10,
           0, 0, 0, 0, NULL, NULL,
           false, NULL, NULL, 1, false, 1
      FROM llm1556_asset a JOIN llm1556_state s ON s.name = a.name AND s.state = 'default'
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
           anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle,
           footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
           footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom,
           render_scale = EXCLUDED.render_scale;
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT a.id, s.state, 'res://assets/house-lots/survey-stakes.png', s.x, s.y, s.w, s.h, 1, 0
      FROM llm1556_state s JOIN llm1556_asset a ON a.name = s.name
     ORDER BY a.name, s.state
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    DELETE FROM asset_state_tag t USING asset_state s, llm1556_asset a WHERE s.id = t.state_id AND s.asset_id = a.id;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'season-' || s.state FROM asset_state s JOIN llm1556_asset a ON a.id = s.asset_id WHERE s.state <> 'default';

    SELECT count(*) INTO bad FROM asset_state s JOIN llm1556_asset a ON a.id = s.asset_id;
    IF bad <> 16 THEN
        RAISE EXCEPTION 'LLM-1556: % states on the new assets, want 16', bad;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mansion) THEN
        RETURN;     -- a village without the mansion, or a rerun: the catalog is all
    END IF;

    -- The mansion and the gate as they were when this was written.
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mansion AND asset_id = castle
                    AND floor(x / 32) = 76 AND floor(y / 32) = 35) THEN
        RAISE EXCEPTION 'LLM-1556: the Large Mansion is not where it stood, or not in the Blue Castle';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = gate AND asset_id = arch AND COALESCE(display_name, '') = ''
                    AND floor(x / 32) = 77 AND floor(y / 32) = 38)
       OR EXISTS (SELECT 1 FROM structure WHERE id::text = gate::text) THEN
        RAISE EXCEPTION 'LLM-1556: the High Stone Gate is not where it stood, or is a place already';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = castle AND id <> mansion)
       OR EXISTS (SELECT 1 FROM asset_refresh_default WHERE asset_id = castle)
       OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = castle)
       OR (SELECT count(*) FROM asset_state WHERE asset_id = castle) <> 1
       OR EXISTS (SELECT 1 FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = castle)
       OR EXISTS (SELECT 1 FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = castle) THEN
        RAISE EXCEPTION 'LLM-1556: the Blue Castle has more on it than one state and one placement';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE attached_to IN (mansion, gate))
       OR EXISTS (SELECT 1 FROM structure_room WHERE structure_id::text = mansion::text)
       OR EXISTS (SELECT 1 FROM actor WHERE mansion::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
        RAISE EXCEPTION 'LLM-1556: something is attached to the Large Mansion, or someone lives, works or is in it';
    END IF;

    CREATE TEMP TABLE llm1556_place (id uuid PRIMARY KEY, name text, x double precision, y double precision) ON COMMIT DROP;
    INSERT INTO llm1556_place VALUES
        ('9852ac45-6555-5f13-98fe-b4d045854dce', 'Survey Post', 2456, 1094.4),  -- lot 1
        ('fc6b044a-7e8d-5b78-9437-da0084af4177', 'Survey Stake 1', 2174.4, 838.4),  -- its corners
        ('1777e02e-a950-5411-b5c3-70b7af851829', 'Survey Stake 2', 2456, 838.4),
        ('783fbe92-5c1d-5e3b-af8f-73c282e8b605', 'Survey Stake 3', 2174.4, 1094.4),
        ('b8bae680-fc95-5e05-a691-46f6269b1a8e', 'Survey Post', 2566.4, 1094.4),  -- lot 2
        ('0a25b9dd-42d1-51d8-bc1b-d743c591334e', 'Survey Stake 2', 2566.4, 838.4),  -- its corners
        ('d26947e4-c752-509d-a3eb-28d3f54497b2', 'Survey Stake 3', 2846.4, 838.4),
        ('a17d7690-ffbc-5189-8a24-8757061d6b46', 'Survey Stake 1', 2846.4, 1094.4),
        ('42530921-f89f-53b1-8568-f863dbe76f39', 'Survey Post', 2456, 1542.4),  -- lot 3
        ('97c37484-6276-54af-a458-9fe986f3b676', 'Survey Stake 3', 2174.4, 1286.4),  -- its corners
        ('b8eacb61-033d-50ff-b562-ddf30fa48972', 'Survey Stake 1', 2456, 1286.4),
        ('90d39e7d-83a0-50e9-b7b0-a847d6435986', 'Survey Stake 2', 2174.4, 1542.4),
        ('17a629f6-0f65-5b27-8804-fde5525366a2', 'Survey Post', 2566.4, 1542.4),  -- lot 4
        ('f60f767c-b978-511e-8a7f-a21774207663', 'Survey Stake 1', 2566.4, 1286.4),  -- its corners
        ('8e1635a0-17ee-5b26-92dc-9963accd817c', 'Survey Stake 2', 2846.4, 1286.4),
        ('36241b79-69af-51ed-8de3-aaca54204188', 'Survey Stake 3', 2846.4, 1542.4);

    SELECT max(snapshot_gen) INTO object_gen FROM village_object;
    SELECT COALESCE(max(snapshot_gen), 0) INTO structure_gen FROM structure;

    CREATE TABLE llm1556_removed (what text NOT NULL, row_data jsonb NOT NULL);
    INSERT INTO llm1556_removed SELECT 'village_object', to_jsonb(o) FROM village_object o WHERE o.id = mansion;
    INSERT INTO llm1556_removed SELECT 'gate', to_jsonb(o) FROM village_object o WHERE o.id = gate;
    INSERT INTO llm1556_removed SELECT 'structure', to_jsonb(s) FROM structure s WHERE s.id::text = mansion::text;
    INSERT INTO llm1556_removed SELECT 'asset', to_jsonb(a) FROM asset a WHERE a.id = castle;
    INSERT INTO llm1556_removed SELECT 'asset_state', to_jsonb(s) FROM asset_state s WHERE s.asset_id = castle;
    -- What stands on the site already, by any part of it, and stays: the bushes, the
    -- birches, the rocks. The down measures the same way.
    INSERT INTO llm1556_removed SELECT 'stays', jsonb_build_object('id', o.id, 'asset_id', o.asset_id, 'x', o.x, 'y', o.y)
      FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL AND o.id NOT IN (mansion, gate)
       AND floor(o.x / 32) - a.footprint_left <= 88 AND floor(o.x / 32) + a.footprint_right >= 66
       AND floor(o.y / 32) - a.footprint_top <= 48 AND floor(o.y / 32) + a.footprint_bottom >= 22;
    DELETE FROM structure WHERE id::text = mansion::text;
    DELETE FROM village_object WHERE id = mansion;
    DELETE FROM asset_state WHERE asset_id = castle;
    DELETE FROM asset WHERE id = castle;

    -- The lots with their stakes, the lane between them and the gate's spot must be
    -- clear, of a thing's whole footprint.
    CREATE TEMP TABLE llm1556_thing ON COMMIT DROP AS
    SELECT o.id, floor(o.x / 32) - a.footprint_left AS x1, floor(o.x / 32) + a.footprint_right AS x2,
           floor(o.y / 32) - a.footprint_top AS y1, floor(o.y / 32) + a.footprint_bottom AS y2
      FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL AND o.id <> gate;
    SELECT count(DISTINCT t.id) INTO bad
      FROM llm1556_thing t
      JOIN (VALUES (67, 25, 88, 34), (67, 39, 88, 48), (77, 23, 78, 48), (76, 23, 80, 24)) s (x1, y1, x2, y2)
        ON t.x1 <= s.x2 AND t.x2 >= s.x1 AND t.y1 <= s.y2 AND t.y2 >= s.y1;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1556: % other thing(s) stand on the site', bad;
    END IF;

    -- An unnamed thing has an empty name, never NULL: the engine will not start on
    -- one. snapshot_gen rides the newest, so the first checkpoint keeps the rows.
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, entry_policy, snapshot_gen)
    SELECT p.id, p.x, p.y, 'home', 'default', '', a.id, 'closed', object_gen
      FROM llm1556_place p JOIN llm1556_asset a ON a.name = p.name;
    GET DIAGNOSTICS bad = ROW_COUNT;
    IF bad <> 16 THEN
        RAISE EXCEPTION 'LLM-1556: placed % stakes, want 16', bad;
    END IF;
    UPDATE village_object
       SET x = 2512, y = 755.2, display_name = 'House Lots', entry_policy = 'closed', loiter_offset_x = 0, loiter_offset_y = 4, snapshot_gen = object_gen
     WHERE id = gate;
    INSERT INTO structure (id, display_name, tags, leads_to_realm, snapshot_gen)
    VALUES (gate, 'House Lots', '{}', '', structure_gen);

    -- The ground.
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1556: the land is % by %, not one this knows', wide, high;
    END IF;
    CREATE TABLE llm1556_ground (x integer NOT NULL, y integer NOT NULL, was integer NOT NULL, now integer NOT NULL, PRIMARY KEY (x, y));
    -- (row, first tile, last tile, was it the moat, the ground now)
    FOR tile IN SELECT r.y, x, r.moat, r.ground FROM (VALUES
        (22, 76, 76, true, 1), (23, 68, 72, true, 2), (23, 76, 77, true, 1), (23, 79, 79, true, 1), (23, 80, 81, true, 2),
        (24, 66, 68, true, 2), (24, 73, 76, true, 2), (24, 77, 78, true, 1), (24, 82, 86, true, 2), (24, 87, 87, false, 2),
        (25, 66, 66, true, 2), (25, 77, 77, true, 1), (25, 78, 78, false, 1), (25, 85, 86, true, 2), (25, 87, 87, false, 2),
        (26, 70, 74, false, 9), (26, 77, 78, false, 1), (26, 81, 84, false, 9), (26, 86, 86, true, 2), (26, 87, 87, false, 2),
        (27, 68, 75, false, 9), (27, 77, 77, true, 1), (27, 78, 78, false, 1), (27, 80, 86, false, 9), (27, 87, 87, true, 2),
        (28, 68, 75, false, 9), (28, 77, 78, false, 1), (28, 80, 86, false, 9), (28, 87, 87, true, 9), (28, 88, 88, false, 2),
        (29, 68, 75, false, 9), (29, 77, 77, true, 1), (29, 78, 78, false, 1), (29, 80, 86, false, 9), (29, 87, 87, true, 9),
        (29, 88, 88, false, 2), (30, 68, 75, false, 9), (30, 77, 77, false, 1), (30, 78, 78, true, 1), (30, 80, 86, false, 9),
        (30, 87, 87, true, 9), (30, 88, 88, false, 2), (31, 69, 75, false, 9), (31, 77, 78, false, 1), (31, 80, 86, false, 9),
        (31, 87, 87, true, 9), (31, 88, 88, false, 2), (32, 70, 74, false, 9), (32, 77, 78, false, 1), (32, 81, 86, false, 9),
        (32, 87, 87, true, 2), (32, 88, 88, false, 2), (33, 77, 78, false, 1), (33, 86, 86, true, 2), (33, 87, 87, false, 2),
        (34, 77, 78, false, 1), (34, 86, 86, true, 2), (34, 87, 87, false, 2), (35, 77, 78, false, 1), (35, 86, 86, true, 2),
        (35, 87, 87, false, 2), (36, 66, 66, true, 2), (36, 75, 76, false, 2), (36, 77, 78, false, 1), (36, 85, 86, true, 2),
        (37, 66, 68, true, 2), (37, 75, 76, false, 2), (37, 77, 78, false, 1), (37, 83, 85, true, 2), (37, 86, 86, false, 2),
        (38, 68, 74, true, 2), (38, 75, 76, false, 2), (38, 79, 83, true, 2), (38, 85, 85, false, 2), (39, 75, 76, false, 2),
        (39, 78, 78, false, 1), (39, 84, 84, false, 2), (40, 69, 73, false, 9), (40, 75, 76, false, 2), (40, 78, 78, false, 1),
        (40, 82, 82, false, 2), (40, 83, 86, false, 9), (41, 68, 75, false, 9), (41, 76, 76, false, 2), (41, 79, 80, false, 2),
        (41, 81, 87, false, 9), (42, 68, 75, false, 9), (42, 77, 78, false, 1), (42, 80, 87, false, 9), (43, 69, 75, false, 9),
        (43, 77, 78, false, 1), (43, 80, 87, false, 9), (44, 68, 75, false, 9), (44, 77, 78, false, 1), (44, 80, 87, false, 9),
        (45, 68, 74, false, 9), (45, 77, 78, false, 1), (45, 80, 87, false, 9), (46, 69, 73, false, 9), (46, 77, 78, false, 1),
        (46, 81, 82, false, 9), (46, 85, 86, false, 9)
    ) r (y, first, last, moat, ground), generate_series(r.first, r.last) x LOOP
        spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
        old := get_byte(land, spot);
        IF old <> ALL (CASE WHEN tile.moat THEN ARRAY[5, 6] ELSE ARRAY[1, 2, 3] END) THEN
            RAISE EXCEPTION 'LLM-1556: tile (%, %) is %, not %', tile.x, tile.y, old, CASE WHEN tile.moat THEN 'the moat' ELSE 'dry land' END;
        END IF;
        INSERT INTO llm1556_ground VALUES (tile.x, tile.y, old, tile.ground);
        land := set_byte(land, spot, tile.ground);
    END LOOP;
    IF (SELECT count(*) FROM llm1556_ground) <> 314 THEN
        RAISE EXCEPTION 'LLM-1556: not 314 tiles of ground';
    END IF;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1556', updated_at = now() WHERE id = 1;

    -- Nobody is left on dry land that was his pond (only a duck can be on water), or
    -- in a stake. Tile (63, y) is the river from the bridge's south side, y 24, down
    -- past the moat. An actor's saved tile counts from world (0, 0).
    UPDATE actor a SET current_x = 63, current_y = GREATEST(floor(a.current_y), 24) FROM llm1556_ground g
     WHERE floor(a.current_x) = g.x AND floor(a.current_y) = g.y AND g.was IN (5, 6) AND a.inside_structure_id IS NULL;
    UPDATE actor a SET current_y = floor(a.current_y) + 1 FROM llm1556_place p
     WHERE floor(a.current_x) = floor(p.x / 32) AND floor(a.current_y) = floor(p.y / 32) AND a.inside_structure_id IS NULL;
END $$;

COMMIT;
