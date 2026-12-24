-- LLM-1561 down: the Mansion back in the Blue Barracks, from what the up recorded, the
-- yard's cobbles back to what they were; then the mill's assets go.
--
-- Every row comes back as it was, but for two marks of the save system: the rows'
-- snapshot_gen, and who changed the land last and when.
--
-- It refuses if the mill, the press, the grinder or the heap was moved or taken away,
-- if the mill has an owner, a room or somebody who lives, works or is there (the
-- people's own down goes first), or if something else uses the new assets. A tile that
-- was painted since is left as it is. Whoever stands where the Mansion comes back is
-- put on the street. The Mansion's picture must still be on the server (LLM-1559
-- removes it).

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    mansion CONSTANT uuid := '019d98b1-5e4d-73fa-9fd3-21b119c37965';
    mill    CONSTANT uuid := '2e739404-6b32-573a-b431-b9bc4314ca06';
    ours    CONSTANT uuid[] := ARRAY['2e739404-6b32-573a-b431-b9bc4314ca06', '5a5b85b4-1303-5925-a48a-4cff52b5f264',
                                     '616534d9-2b36-59e3-ba01-8665d098de0c', '4a10a8f7-bc02-5dba-ae9f-2c4a814f5fa5']::uuid[];
    things  CONSTANT uuid[] := ARRAY['315091ed-275c-5fe1-9fe5-9b015b35efa6', 'c94b6517-c8a1-52c9-8f70-0a21a8a9e5d7', '3e3d1586-d0e1-5840-bc8a-094b3f185355']::uuid[];
    land bytea;
    wide integer;
    high integer;
    spot integer;
    object_gen bigint;
    structure_gen bigint;
    bad integer;
    tile record;
BEGIN
    IF to_regclass('llm1561_removed') IS NOT NULL THEN
        SELECT count(*) INTO bad FROM village_object o
         WHERE (o.id, o.asset_id, o.x, o.y) IN ((mansion, mill, 2320, 80), (things[1], ours[2], 2352, 112), (things[2], ours[3], 2544, 176), (things[3], ours[4], 2224, 144));
        IF bad <> 4 THEN
            RAISE EXCEPTION 'LLM-1561 down: only % of the mill, press, grinder and heap are where the up put them', bad;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = mansion AND COALESCE(owner_actor_id, '') <> '')
           OR EXISTS (SELECT 1 FROM village_object WHERE attached_to = mansion OR attached_to = ANY (things))
           OR EXISTS (SELECT 1 FROM structure_room WHERE structure_id::text = mansion::text)
           OR EXISTS (SELECT 1 FROM actor WHERE mansion::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
            RAISE EXCEPTION 'LLM-1561 down: the Cider Mill is somebody''s, or something is attached to it, or someone works or is there';
        END IF;
        SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
        IF NOT FOUND OR (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
            RAISE EXCEPTION 'LLM-1561 down: the land is % by %, not one this knows', wide, high;
        END IF;

        SELECT max(snapshot_gen) INTO object_gen FROM village_object;
        SELECT COALESCE(max(snapshot_gen), 0) INTO structure_gen FROM structure;
        DELETE FROM structure WHERE id::text = mansion::text;
        DELETE FROM village_object WHERE id = mansion OR id = ANY (things);
        FOR tile IN SELECT * FROM llm1561_ground LOOP
            spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
            IF get_byte(land, spot) = 4 THEN
                land := set_byte(land, spot, tile.was);
            ELSE
                DELETE FROM llm1561_ground WHERE x = tile.x AND y = tile.y;     -- not put back
            END IF;
        END LOOP;
        UPDATE village_terrain SET data = land, updated_by = 'LLM-1561 down', updated_at = now() WHERE id = 1;

        INSERT INTO asset SELECT (jsonb_populate_record(NULL::asset, row_data)).* FROM llm1561_removed WHERE what = 'asset';
        INSERT INTO asset_state SELECT (jsonb_populate_record(NULL::asset_state, row_data)).* FROM llm1561_removed WHERE what = 'asset_state';
        INSERT INTO village_object SELECT (jsonb_populate_record(NULL::village_object, row_data)).* FROM llm1561_removed WHERE what = 'village_object';
        INSERT INTO structure SELECT (jsonb_populate_record(NULL::structure, row_data)).* FROM llm1561_removed WHERE what = 'structure';
        -- The rows are older than the last checkpoint: bring them up to it, or the next
        -- one would sweep them away.
        UPDATE village_object SET snapshot_gen = object_gen WHERE id = mansion;
        UPDATE structure SET snapshot_gen = structure_gen WHERE id::text = mansion::text;
        -- The Mansion's footprint is tiles (66, -9) to (77, 2).
        UPDATE actor SET current_x = 72, current_y = 6
         WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN 66 AND 77 AND floor(current_y) BETWEEN -9 AND 2;
        DROP TABLE llm1561_removed;
        DROP TABLE llm1561_ground;
    END IF;

    SELECT count(*) INTO bad FROM village_object WHERE asset_id = ANY (ours);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1561 down: % other thing(s) in the village use its assets', bad;
    END IF;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = ANY (ours);
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = ANY (ours);
    DELETE FROM asset_state WHERE asset_id = ANY (ours);
    DELETE FROM asset WHERE id = ANY (ours);
END $$;

COMMIT;
