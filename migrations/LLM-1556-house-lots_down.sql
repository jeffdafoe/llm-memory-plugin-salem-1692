-- LLM-1556 down: the Large Mansion back in the Blue Castle, its moat round it and the
-- High Stone Gate at its bridge, from what the up recorded; then the stakes' assets
-- go. Run it before going back to the engine before this one, which refuses land
-- with cleared ground (tile 9).
--
-- Every row comes back as it was, but for two marks of the save system: the rows'
-- snapshot_gen, and who changed the land last and when.
--
-- A new name, policy or pin given to a stake or to the gate in the editor goes with
-- the lots, on purpose: the down takes the place away, whatever it is called.
--
-- It refuses if a stake or the gate was moved, swapped for another or taken away, if
-- a lot has an owner, if somebody lives or works at the place, if something else was
-- put on the site or uses the new assets, or if cleared ground was painted anywhere
-- else: that is somebody's work, to be cleared by hand first. A tile that was painted
-- since is left as it is. Whoever stands where the water or the building comes back
-- is put on the road. The mansion's picture must still be on the server (LLM-1559
-- removes it).

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    mansion CONSTANT uuid := '019d98b1-0a77-7f6b-81ee-39fd9350f62f';
    gate    CONSTANT uuid := '019d98c9-a0f8-72fc-94b7-208641bcbf13';
    arch    CONSTANT uuid := '6841e98c-4f59-4fff-b3dc-cfff6a222a44';
    land bytea;
    wide integer;
    high integer;
    spot integer;
    object_gen bigint;
    structure_gen bigint;
    bad integer;
    tile record;
BEGIN
    CREATE TEMP TABLE llm1556_asset (id uuid PRIMARY KEY, name text) ON COMMIT DROP;
    INSERT INTO llm1556_asset VALUES
        ('4c983a73-be4c-5dc9-ac23-b03e01bebc5e', 'Survey Post'),
        ('3cf313a8-2794-51c7-8751-f1a53273d8e0', 'Survey Stake 1'),
        ('b08e5a4c-90f4-5968-b308-e551d330d58f', 'Survey Stake 2'),
        ('eecab24f-f5cf-57b9-8214-954ea235a1bc', 'Survey Stake 3');
    CREATE TEMP TABLE llm1556_place (id uuid PRIMARY KEY, asset_id uuid, x double precision, y double precision) ON COMMIT DROP;
    INSERT INTO llm1556_place VALUES
        ('9852ac45-6555-5f13-98fe-b4d045854dce', '4c983a73-be4c-5dc9-ac23-b03e01bebc5e', 2456, 1094.4),  -- lot 1
        ('fc6b044a-7e8d-5b78-9437-da0084af4177', '3cf313a8-2794-51c7-8751-f1a53273d8e0', 2174.4, 838.4),  -- its corners
        ('1777e02e-a950-5411-b5c3-70b7af851829', 'b08e5a4c-90f4-5968-b308-e551d330d58f', 2456, 838.4),
        ('783fbe92-5c1d-5e3b-af8f-73c282e8b605', 'eecab24f-f5cf-57b9-8214-954ea235a1bc', 2174.4, 1094.4),
        ('b8bae680-fc95-5e05-a691-46f6269b1a8e', '4c983a73-be4c-5dc9-ac23-b03e01bebc5e', 2566.4, 1094.4),  -- lot 2
        ('0a25b9dd-42d1-51d8-bc1b-d743c591334e', 'b08e5a4c-90f4-5968-b308-e551d330d58f', 2566.4, 838.4),  -- its corners
        ('d26947e4-c752-509d-a3eb-28d3f54497b2', 'eecab24f-f5cf-57b9-8214-954ea235a1bc', 2846.4, 838.4),
        ('a17d7690-ffbc-5189-8a24-8757061d6b46', '3cf313a8-2794-51c7-8751-f1a53273d8e0', 2846.4, 1094.4),
        ('42530921-f89f-53b1-8568-f863dbe76f39', '4c983a73-be4c-5dc9-ac23-b03e01bebc5e', 2456, 1542.4),  -- lot 3
        ('97c37484-6276-54af-a458-9fe986f3b676', 'eecab24f-f5cf-57b9-8214-954ea235a1bc', 2174.4, 1286.4),  -- its corners
        ('b8eacb61-033d-50ff-b562-ddf30fa48972', '3cf313a8-2794-51c7-8751-f1a53273d8e0', 2456, 1286.4),
        ('90d39e7d-83a0-50e9-b7b0-a847d6435986', 'b08e5a4c-90f4-5968-b308-e551d330d58f', 2174.4, 1542.4),
        ('17a629f6-0f65-5b27-8804-fde5525366a2', '4c983a73-be4c-5dc9-ac23-b03e01bebc5e', 2566.4, 1542.4),  -- lot 4
        ('f60f767c-b978-511e-8a7f-a21774207663', '3cf313a8-2794-51c7-8751-f1a53273d8e0', 2566.4, 1286.4),  -- its corners
        ('8e1635a0-17ee-5b26-92dc-9963accd817c', 'b08e5a4c-90f4-5968-b308-e551d330d58f', 2846.4, 1286.4),
        ('36241b79-69af-51ed-8de3-aaca54204188', 'eecab24f-f5cf-57b9-8214-954ea235a1bc', 2846.4, 1542.4);

    IF to_regclass('llm1556_removed') IS NOT NULL THEN
        SELECT count(*) INTO bad FROM llm1556_place p JOIN village_object o ON o.id = p.id AND o.asset_id = p.asset_id AND o.x = p.x AND o.y = p.y;
        IF bad <> 16 OR NOT EXISTS (SELECT 1 FROM village_object WHERE id = gate AND asset_id = arch AND x = 2512 AND y = 755.2) THEN
            RAISE EXCEPTION 'LLM-1556 down: % of the 16 stakes, or the gate, are as the up put them', bad;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE (id IN (SELECT id FROM llm1556_place) OR id = gate) AND COALESCE(owner_actor_id, '') <> '') THEN
            RAISE EXCEPTION 'LLM-1556 down: a lot has an owner';
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE attached_to = gate OR attached_to IN (SELECT id FROM llm1556_place)) THEN
            RAISE EXCEPTION 'LLM-1556 down: something is attached to a stake or the gate';
        END IF;
        IF EXISTS (SELECT 1 FROM structure_room WHERE structure_id::text = gate::text)
           OR EXISTS (SELECT 1 FROM actor WHERE gate::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
            RAISE EXCEPTION 'LLM-1556 down: the House Lots have a room, or someone lives, works or is there';
        END IF;
        -- Any part of a thing on the site, from the moat's first row to the last stake,
        -- but for what stood there before the up and has not moved.
        SELECT count(*) INTO bad FROM village_object o JOIN asset a ON a.id = o.asset_id
         WHERE o.attached_to IS NULL AND o.id <> gate AND o.id NOT IN (SELECT id FROM llm1556_place)
           AND NOT EXISTS (SELECT 1 FROM llm1556_removed r WHERE r.what = 'stays' AND r.row_data->>'id' = o.id::text
                            AND r.row_data->>'asset_id' = o.asset_id::text
                            AND (r.row_data->>'x')::double precision = o.x AND (r.row_data->>'y')::double precision = o.y)
           AND floor(o.x / 32) - a.footprint_left <= 88 AND floor(o.x / 32) + a.footprint_right >= 66
           AND floor(o.y / 32) - a.footprint_top <= 48 AND floor(o.y / 32) + a.footprint_bottom >= 22;
        IF bad > 0 THEN
            RAISE EXCEPTION 'LLM-1556 down: % other thing(s) stand on the site', bad;
        END IF;
        SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
        IF NOT FOUND OR (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
            RAISE EXCEPTION 'LLM-1556 down: the land is % by %, not one this knows', wide, high;
        END IF;

        SELECT max(snapshot_gen) INTO object_gen FROM village_object;
        SELECT COALESCE(max(snapshot_gen), 0) INTO structure_gen FROM structure;
        DELETE FROM structure WHERE id::text = gate::text;
        DELETE FROM village_object WHERE id IN (SELECT id FROM llm1556_place) OR id = gate;

        FOR tile IN SELECT * FROM llm1556_ground LOOP
            spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
            IF get_byte(land, spot) = tile.now THEN
                land := set_byte(land, spot, tile.was);
            ELSE
                DELETE FROM llm1556_ground WHERE x = tile.x AND y = tile.y;     -- not put back
            END IF;
        END LOOP;
        UPDATE village_terrain SET data = land, updated_by = 'LLM-1556 down', updated_at = now() WHERE id = 1;

        INSERT INTO asset SELECT (jsonb_populate_record(NULL::asset, row_data)).* FROM llm1556_removed WHERE what = 'asset';
        INSERT INTO asset_state SELECT (jsonb_populate_record(NULL::asset_state, row_data)).* FROM llm1556_removed WHERE what = 'asset_state';
        INSERT INTO village_object SELECT (jsonb_populate_record(NULL::village_object, row_data)).* FROM llm1556_removed WHERE what IN ('village_object', 'gate');
        INSERT INTO structure SELECT (jsonb_populate_record(NULL::structure, row_data)).* FROM llm1556_removed WHERE what = 'structure';
        -- The rows are older than the last checkpoint: bring them up to it, or the
        -- next one would sweep them away.
        UPDATE village_object SET snapshot_gen = object_gen WHERE id IN (mansion, gate);
        UPDATE structure SET snapshot_gen = structure_gen WHERE id::text = mansion::text;
        -- The mansion's footprint is tiles (66, 24) to (85, 35).
        UPDATE actor SET current_x = 77, current_y = 21
         WHERE inside_structure_id IS NULL
           AND (floor(current_x) BETWEEN 66 AND 85 AND floor(current_y) BETWEEN 24 AND 35
                OR (floor(current_x), floor(current_y)) IN (SELECT x, y FROM llm1556_ground WHERE was IN (5, 6)));
        DROP TABLE llm1556_removed;
        DROP TABLE llm1556_ground;
    END IF;

    SELECT count(*) INTO bad FROM village_object WHERE asset_id IN (SELECT id FROM llm1556_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1556 down: % other thing(s) in the village use its assets', bad;
    END IF;
    IF EXISTS (SELECT 1 FROM village_terrain WHERE position('\x09'::bytea IN data) > 0) THEN
        RAISE EXCEPTION 'LLM-1556 down: there is cleared ground elsewhere on the map';
    END IF;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id IN (SELECT id FROM llm1556_asset);
    DELETE FROM asset_state WHERE asset_id IN (SELECT id FROM llm1556_asset);
    DELETE FROM asset WHERE id IN (SELECT id FROM llm1556_asset);
END $$;

COMMIT;
