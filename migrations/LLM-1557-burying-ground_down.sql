-- LLM-1557 down: the Church back where it stood, in the Blue Monastery, with the
-- two plants and the old ground, from what the up recorded; then the burying
-- ground's assets go. Run it before going back to the engine before this one,
-- which refuses land with rough grass (tile 7).
--
-- Every row comes back as it was, but for two marks of the save system: the
-- rows' snapshot_gen, and who changed the land last and when.
--
-- A new name, policy or pin given to a piece of the yard in the editor goes with
-- the yard, on purpose: the down takes the place away, whatever it is called.
--
-- It refuses if a piece of the yard was moved, swapped for another or taken away, if anything else in
-- the village uses the new assets, or if rough grass was painted anywhere else:
-- that is somebody's work, to be cleared by hand first. A tile of the yard that
-- was painted since is left as it is. The Church's picture must still be on the
-- server (LLM-1559 removes it).

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    gate CONSTANT uuid := 'a04cf6ee-e695-5b68-8de2-ad2c771f1b14';
    land bytea;
    wide integer;
    high integer;
    spot integer;
    object_gen bigint;
    structure_gen bigint;
    bad integer;
    tile record;
BEGIN
    CREATE TEMP TABLE llm1557_asset (id uuid PRIMARY KEY) ON COMMIT DROP;
    INSERT INTO llm1557_asset VALUES
        ('a150469d-6414-5b13-b542-8ac276f9c6e5'),
        ('ac0630a9-3018-5eee-bd74-886feca0897a'),
        ('3ae3fa07-6786-5aee-a7c5-7282b4544856'),
        ('183471e5-ed7a-5650-97d1-ecfc3c980b74'),
        ('97f41596-dddb-5c50-a131-65e1f9cdeb14'),
        ('38050350-ae7f-5859-9f1c-0e207fa8ef32'),
        ('2e9972f6-3505-5278-80dd-5f402f722ca6'),
        ('fda2d477-c1f5-570a-8cea-94a96dd42857'),
        ('b00923f9-0d0b-5f03-992e-e4eb810f8cf9'),
        ('77760865-7603-5a24-a650-939e852f8e61'),
        ('98f1f477-fb8d-5445-819e-731977238257'),
        ('6448dca0-9664-5bef-ba3a-a306d195f043'),
        ('97cc91b0-86c8-5597-98e9-02c6e5486373'),
        ('4bf2e6a4-7920-5eb6-9bb1-0418e30e9867'),
        ('d146ff8e-d8c7-562b-8e75-143f864ab5ad'),
        ('a13825db-5490-5408-af3d-d9d7036ad8a7'),
        ('d43a6524-10f9-5071-8154-8cb8aab09e3e'),
        ('f0349702-87a2-5379-ae1b-67cffb7539bc'),
        ('28524111-309c-5499-908e-945bffd774a8'),
        ('d7621c60-5d53-55b9-9546-3e5af6716d7d'),
        ('f56c9817-b705-59e3-b4b2-fed02a170fa1'),
        ('79a7ec4e-6b8d-5b17-a1f5-6ec85ea1090c'),
        ('e912a05f-ee9e-5457-ace7-7a768865328b'),
        ('292e8a31-0d08-5762-94e7-3b44290ce951'),
        ('644a3c09-0eeb-5a53-a01b-87c1f23e0914'),
        ('14721ac8-d35f-5c20-8dec-09a8432ddb60'),
        ('4ada23a3-59fd-56c1-883f-89f469356b52'),
        ('58b5e814-cd4e-5d33-a1f9-3ca2ef789bf1');
    CREATE TEMP TABLE llm1557_place (id uuid PRIMARY KEY, asset_id uuid, x double precision, y double precision) ON COMMIT DROP;
    INSERT INTO llm1557_place VALUES
        ('9ee80317-9064-5951-8179-e29707f1704c', 'd43a6524-10f9-5071-8154-8cb8aab09e3e', 4112, 378),
        ('dfb88cce-e84c-58e0-bcc1-adc2f45ac1f9', 'a13825db-5490-5408-af3d-d9d7036ad8a7', 4208, 378),
        ('247830b2-3b91-5d11-9a1c-46ed6993a3d9', '28524111-309c-5499-908e-945bffd774a8', 4304, 378),
        ('b0c1aa45-fa44-5687-b66a-e22e3cc9b3fd', 'd43a6524-10f9-5071-8154-8cb8aab09e3e', 4432, 378),
        ('933a4299-3ea9-5c84-a662-d35ab11e17a1', 'a13825db-5490-5408-af3d-d9d7036ad8a7', 4528, 378),
        ('b1e526f1-ae97-563f-96ac-e6e8100beacf', 'a13825db-5490-5408-af3d-d9d7036ad8a7', 4112, 686),
        ('d94fc277-da43-551c-8918-216e70c95173', 'd43a6524-10f9-5071-8154-8cb8aab09e3e', 4208, 686),
        ('75d3fb8f-dd28-5519-a841-ce70e52795f5', 'f0349702-87a2-5379-ae1b-67cffb7539bc', 4432, 686),
        ('736041ae-69d0-5b63-a828-8ca1dadeaf9d', 'a13825db-5490-5408-af3d-d9d7036ad8a7', 4528, 686),
        ('f9ed74e4-a42a-50ca-aa7f-1fe8cb9366a5', 'd7621c60-5d53-55b9-9546-3e5af6716d7d', 4072, 432),
        ('51a5838b-94a7-5501-bdeb-16d590ea46f4', 'f56c9817-b705-59e3-b4b2-fed02a170fa1', 4568, 432),
        ('6b69642f-26f1-559b-b1ed-34d4c2cf94b1', 'f56c9817-b705-59e3-b4b2-fed02a170fa1', 4072, 528),
        ('939d9af6-2c36-55f7-8745-5f0eaf8b2731', 'd7621c60-5d53-55b9-9546-3e5af6716d7d', 4568, 528),
        ('19f69645-4444-5320-853b-2ea3c767b3e0', 'd7621c60-5d53-55b9-9546-3e5af6716d7d', 4072, 624),
        ('88b4c3fa-7d57-59de-aeb4-4321e5cf9334', 'f56c9817-b705-59e3-b4b2-fed02a170fa1', 4568, 624),
        ('a04cf6ee-e695-5b68-8de2-ad2c771f1b14', '4bf2e6a4-7920-5eb6-9bb1-0418e30e9867', 4271, 689),
        ('7f3c0db9-e31a-52fb-91f3-fec557c59f52', 'd146ff8e-d8c7-562b-8e75-143f864ab5ad', 4368, 689),
        ('0cfabe95-374d-549a-808e-a9fe9ef73122', '79a7ec4e-6b8d-5b17-a1f5-6ec85ea1090c', 4176, 494),
        ('dc12fc3b-7cd2-5de3-b174-2311001b44a1', 'a150469d-6414-5b13-b542-8ac276f9c6e5', 4272.0, 465.6),
        ('95a53f79-cad2-567c-b640-08a5f85d1912', 'ac0630a9-3018-5eee-bd74-886feca0897a', 4334.4, 460.8),
        ('ad38b0bb-b707-5b15-a998-beefc5ba7ed8', 'b00923f9-0d0b-5f03-992e-e4eb810f8cf9', 4371.2, 472.0),
        ('35703eef-8ffb-5e3c-ad3f-0333f8e2466e', '97f41596-dddb-5c50-a131-65e1f9cdeb14', 4433.6, 464.0),
        ('ce74dd17-d9cf-5cab-bad7-2e80a56c1c61', '38050350-ae7f-5859-9f1c-0e207fa8ef32', 4521.6, 467.2),
        ('dded07ec-5635-5443-a1c3-3c5990eb4918', '2e9972f6-3505-5278-80dd-5f402f722ca6', 4116.8, 563.2),
        ('b1466f60-7df1-57ce-90f5-c252ebe25afd', '3ae3fa07-6786-5aee-a7c5-7282b4544856', 4179.2, 558.4),
        ('7da5e2c9-aee4-52b8-869d-def3cda6e077', '77760865-7603-5a24-a650-939e852f8e61', 4240.0, 566.4),
        ('928054f0-d416-5cf5-8d07-4e510f350038', '183471e5-ed7a-5650-97d1-ecfc3c980b74', 4400.0, 560.0),
        ('7376bd74-36b3-5221-b779-ded86516c607', '98f1f477-fb8d-5445-819e-731977238257', 4460.8, 566.4),
        ('450de215-1597-50b1-b169-3aef8e245c0d', 'fda2d477-c1f5-570a-8cea-94a96dd42857', 4523.2, 558.4),
        ('0e6ee418-7277-5609-99ee-b02161fe971d', '97cc91b0-86c8-5597-98e9-02c6e5486373', 4128.0, 651.2),
        ('028d9ee7-6694-5ec9-b353-2a55aa272176', '6448dca0-9664-5bef-ba3a-a306d195f043', 4209.6, 630.4),
        ('f2b74e1a-ce2b-5fb8-b7dc-30a5b85d024e', '77760865-7603-5a24-a650-939e852f8e61', 4467.2, 646.4),
        ('efd7c740-adc1-52e5-bf16-e88233aa8d91', 'e912a05f-ee9e-5457-ace7-7a768865328b', 4118.4, 419.2),
        ('c97117c6-86da-5a16-947d-472faad6320a', '14721ac8-d35f-5c20-8dec-09a8432ddb60', 4230.4, 416.0),
        ('38756eac-3290-55a6-b396-ed420191e6fd', '292e8a31-0d08-5762-94e7-3b44290ce951', 4480.0, 416.0),
        ('a882f4a3-0265-580b-a4c3-0fc098bb1119', '4ada23a3-59fd-56c1-883f-89f469356b52', 4396.8, 508.8),
        ('784ee6ab-e936-5929-a49f-fc35f8d7c4a7', '58b5e814-cd4e-5d33-a1f9-3ca2ef789bf1', 4544.0, 518.4),
        ('b627b34d-59c1-510b-b33a-b7e0541b9341', '644a3c09-0eeb-5a53-a01b-87c1f23e0914', 4284.8, 515.2),
        ('7340fc2a-002a-5eb6-959c-c1f36d1cf882', '14721ac8-d35f-5c20-8dec-09a8432ddb60', 4147.2, 595.2),
        ('ff4d75c3-8a7c-54a7-bf3e-2bb36a96503f', 'e912a05f-ee9e-5457-ace7-7a768865328b', 4422.4, 611.2),
        ('f903a91a-9099-5a15-8b71-73b3816497e4', '292e8a31-0d08-5762-94e7-3b44290ce951', 4515.2, 608.0),
        ('95a193d3-b7f4-542a-b32c-07c2d59d277a', '58b5e814-cd4e-5d33-a1f9-3ca2ef789bf1', 4105.6, 614.4),
        ('5e0fcf95-2b65-50c7-8055-3b6e0c096281', '4ada23a3-59fd-56c1-883f-89f469356b52', 4243.2, 665.6),
        ('a2442d3f-a628-512d-b688-9f37f702956a', '14721ac8-d35f-5c20-8dec-09a8432ddb60', 4521.6, 668.8),
        ('fa51af3b-b8aa-5b2a-b508-8e68bb4cd96c', '644a3c09-0eeb-5a53-a01b-87c1f23e0914', 4403.2, 668.8),
        ('5b882b56-7795-5b02-b038-cb0e3f910adc', '292e8a31-0d08-5762-94e7-3b44290ce951', 4038.4, 582.4),
        ('6529b849-8bf2-5efb-8f0d-7644ee3f82b2', '4ada23a3-59fd-56c1-883f-89f469356b52', 4595.2, 480.0),
        ('f1418d09-82b2-510c-93e6-567ff0191d1e', 'e912a05f-ee9e-5457-ace7-7a768865328b', 4601.6, 659.2),
        ('5483f13d-13dc-5160-a238-867f1b2631f5', '14721ac8-d35f-5c20-8dec-09a8432ddb60', 4198.4, 713.6);

    IF to_regclass('llm1557_removed') IS NOT NULL THEN
        SELECT count(*) INTO bad FROM llm1557_place p JOIN village_object o ON o.id = p.id AND o.asset_id = p.asset_id AND o.x = p.x AND o.y = p.y;
        IF bad <> 49 THEN
            RAISE EXCEPTION 'LLM-1557 down: % of the 49 pieces are as the up put them', bad;
        END IF;
        IF EXISTS (SELECT 1 FROM village_object WHERE attached_to IN (SELECT id FROM llm1557_place)) THEN
            RAISE EXCEPTION 'LLM-1557 down: something is attached to a piece of the burying ground';
        END IF;
        IF EXISTS (SELECT 1 FROM structure_room WHERE structure_id::text = gate::text)
           OR EXISTS (SELECT 1 FROM actor WHERE gate::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
            RAISE EXCEPTION 'LLM-1557 down: the Burying Ground has a room, or someone lives, works or is in it';
        END IF;
        SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
        IF NOT FOUND OR (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
            RAISE EXCEPTION 'LLM-1557 down: the land is % by %, not one this knows', wide, high;
        END IF;

        SELECT max(snapshot_gen) INTO object_gen FROM village_object;
        SELECT COALESCE(max(snapshot_gen), 0) INTO structure_gen FROM structure;
        DELETE FROM structure WHERE id::text = gate::text;
        DELETE FROM village_object WHERE id IN (SELECT id FROM llm1557_place);

        FOR tile IN SELECT * FROM llm1557_ground LOOP
            spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
            IF get_byte(land, spot) = tile.now THEN
                land := set_byte(land, spot, tile.was);
            END IF;
        END LOOP;
        UPDATE village_terrain SET data = land, updated_by = 'LLM-1557 down', updated_at = now() WHERE id = 1;

        INSERT INTO asset SELECT (jsonb_populate_record(NULL::asset, row_data)).* FROM llm1557_removed WHERE what = 'asset';
        INSERT INTO asset_state SELECT (jsonb_populate_record(NULL::asset_state, row_data)).* FROM llm1557_removed WHERE what = 'asset_state';
        INSERT INTO village_object SELECT (jsonb_populate_record(NULL::village_object, row_data)).* FROM llm1557_removed WHERE what = 'village_object';
        INSERT INTO structure SELECT (jsonb_populate_record(NULL::structure, row_data)).* FROM llm1557_removed WHERE what = 'structure';
        -- The rows are older than the last checkpoint: bring them up to it, or the
        -- next one would sweep them away.
        UPDATE village_object SET snapshot_gen = object_gen
         WHERE id IN (SELECT (row_data->>'id')::uuid FROM llm1557_removed WHERE what = 'village_object');
        UPDATE structure SET snapshot_gen = structure_gen
         WHERE id::text IN (SELECT row_data->>'id' FROM llm1557_removed WHERE what = 'structure');
        DROP TABLE llm1557_removed;
        DROP TABLE llm1557_ground;
    END IF;

    SELECT count(*) INTO bad FROM village_object WHERE asset_id IN (SELECT id FROM llm1557_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1557 down: % other thing(s) in the village use its assets', bad;
    END IF;
    IF EXISTS (SELECT 1 FROM village_terrain WHERE position('\x07'::bytea IN data) > 0) THEN
        RAISE EXCEPTION 'LLM-1557 down: there is rough grass elsewhere on the map';
    END IF;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id IN (SELECT id FROM llm1557_asset);
    DELETE FROM asset_state WHERE asset_id IN (SELECT id FROM llm1557_asset);
    DELETE FROM asset WHERE id IN (SELECT id FROM llm1557_asset);
END $$;

COMMIT;
