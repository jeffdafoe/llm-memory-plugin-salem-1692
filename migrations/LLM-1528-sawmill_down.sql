-- LLM-1528 down: the Archery Range back, from what the up recorded, the stream and the
-- yard back to the ground they were; then the sawmill's assets go.
--
-- Every row comes back as it was, but for two marks of the save system: the rows'
-- snapshot_gen, and who changed the land last and when.
--
-- It refuses if the mill, a stack or the bridge was moved or taken away, if the mill has
-- an owner, a room or somebody who lives, works or is there (the people's own down goes
-- first), or if something else uses the new assets. A tile that was painted since is left
-- as it is. Whoever stands where the Range comes back is put on the road. The Range's
-- picture must still be on the server (LLM-1559 removes it).

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    range_  CONSTANT uuid := '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
    mill    CONSTANT uuid := '7d0e4b52-1528-5a11-9c01-5a3711d00001';
    bridge  CONSTANT uuid := '35c7f051-266c-42a9-8650-f4f7ad4dc6a6';
    ours    CONSTANT uuid[] := ARRAY['7d0e4b52-1528-5a11-9c01-5a3711d00001', '7d0e4b52-1528-5a11-9c01-5a3711d00002',
                                     '7d0e4b52-1528-5a11-9c01-5a3711d00003', '7d0e4b52-1528-5a11-9c01-5a3711d00004']::uuid[];
    things  CONSTANT uuid[] := ARRAY['7d0e4b52-1528-5b22-9c01-5a3711d00001', '7d0e4b52-1528-5b22-9c01-5a3711d00002',
                                     '7d0e4b52-1528-5b22-9c01-5a3711d00003', '7d0e4b52-1528-5b22-9c01-5a3711d00004']::uuid[];
    land bytea;
    wide integer;
    high integer;
    spot integer;
    object_gen bigint;
    structure_gen bigint;
    bad integer;
    tile record;
BEGIN
    IF to_regclass('llm1528_removed') IS NOT NULL THEN
        SELECT count(*) INTO bad FROM village_object o
         WHERE (o.id, o.asset_id, o.x, o.y) IN ((range_, mill, -848, -496), (things[1], ours[2], -1136, -464), (things[2], ours[3], -1040, -304),
                                                (things[3], ours[4], -1232, -336), (things[4], bridge, -720, -240));
        IF bad <> 5 THEN
            RAISE EXCEPTION 'LLM-1528 down: only % of the mill, the three stacks and the bridge are where the up put them', bad;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE id = range_ AND COALESCE(owner_actor_id, '') <> '')
           OR EXISTS (SELECT 1 FROM village_object WHERE attached_to = range_ OR attached_to = ANY (things))
           OR EXISTS (SELECT 1 FROM structure_room WHERE structure_id::text = range_::text)
           OR EXISTS (SELECT 1 FROM actor WHERE range_::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
            RAISE EXCEPTION 'LLM-1528 down: the Sawmill is somebody''s, or something is attached to it, or someone works or is there';
        END IF;
        -- The Range's footprint, tiles (-49, -14) to (-39, -6), must be free for it.
        SELECT count(*) INTO bad FROM village_object o JOIN asset a ON a.id = o.asset_id
         WHERE o.attached_to IS NULL AND o.id <> range_ AND o.id <> ALL (things)
           AND floor(o.x / 32) - a.footprint_left <= -39 AND floor(o.x / 32) + a.footprint_right >= -49
           AND floor(o.y / 32) - a.footprint_top <= -6 AND floor(o.y / 32) + a.footprint_bottom >= -14;
        IF bad > 0 THEN
            RAISE EXCEPTION 'LLM-1528 down: % thing(s) stand where the Archery Range was', bad;
        END IF;
        SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
        IF NOT FOUND OR (wide, high) <> (260, 204) OR length(land) <> wide * high THEN
            RAISE EXCEPTION 'LLM-1528 down: the land is % by %, not one this knows', wide, high;
        END IF;

        SELECT max(snapshot_gen) INTO object_gen FROM village_object;
        SELECT COALESCE(max(snapshot_gen), 0) INTO structure_gen FROM structure;
        DELETE FROM structure WHERE id::text = range_::text;
        DELETE FROM village_object WHERE id = range_ OR id = ANY (things);
        FOR tile IN SELECT * FROM llm1528_ground LOOP
            spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
            IF get_byte(land, spot) = tile.now THEN
                land := set_byte(land, spot, tile.was);
            ELSE
                DELETE FROM llm1528_ground WHERE x = tile.x AND y = tile.y;     -- not put back
            END IF;
        END LOOP;
        UPDATE village_terrain SET data = land, updated_by = 'LLM-1528 down', updated_at = now() WHERE id = 1;

        INSERT INTO asset SELECT (jsonb_populate_record(NULL::asset, row_data)).* FROM llm1528_removed WHERE what = 'asset';
        INSERT INTO asset_state SELECT (jsonb_populate_record(NULL::asset_state, row_data)).* FROM llm1528_removed WHERE what = 'asset_state';
        INSERT INTO village_object SELECT (jsonb_populate_record(NULL::village_object, row_data)).* FROM llm1528_removed WHERE what = 'village_object';
        INSERT INTO structure SELECT (jsonb_populate_record(NULL::structure, row_data)).* FROM llm1528_removed WHERE what = 'structure';
        -- The rows are older than the last checkpoint: bring them up to it, or the next
        -- one would sweep them away.
        UPDATE village_object SET snapshot_gen = object_gen WHERE id = range_;
        UPDATE structure SET snapshot_gen = structure_gen WHERE id::text = range_::text;
        -- The Range's footprint is tiles (-49, -14) to (-39, -6).
        UPDATE actor SET current_x = -37, current_y = -5
         WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN -49 AND -39 AND floor(current_y) BETWEEN -14 AND -6;
        DROP TABLE llm1528_removed;
        DROP TABLE llm1528_ground;
    END IF;

    SELECT count(*) INTO bad FROM village_object WHERE asset_id = ANY (ours);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1528 down: % other thing(s) in the village use its assets', bad;
    END IF;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = ANY (ours);
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = ANY (ours);
    DELETE FROM asset_state WHERE asset_id = ANY (ours);
    DELETE FROM asset WHERE id = ANY (ours);
END $$;

COMMIT;
