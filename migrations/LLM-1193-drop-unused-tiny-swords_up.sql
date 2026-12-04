-- LLM-1193: drop the 48 Tiny Swords assets the village does not use.
--
-- Jeff (2026-12-04): delete the Tiny Swords art we do not use. None of these is
-- placed, and no code names them; the village editor offered them because it
-- lists the whole catalog. Their images leave the private tiles repo and the
-- server after this is deployed.
--
-- village_object has no foreign key to asset, so a placement of a dropped asset
-- would be left pointing at nothing. The migration fails if there is one (or a
-- slot or refresh default), and unless all 48 are here as the down restores
-- them: one 'default' state each, no tags or lights. A fresh database has no
-- catalog, and a rerun finds the rows gone: both delete nothing.
--
-- ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs stop ->
-- migrate -> start.

BEGIN;

CREATE TEMP TABLE llm1193_asset (id uuid PRIMARY KEY, name text NOT NULL) ON COMMIT DROP;
INSERT INTO llm1193_asset VALUES
    ('21ca1996-9612-4e65-99cf-83ce9842f293', 'Bush 1'),
    ('65f61fd4-e664-4a3d-b3d3-06e5c26a93a2', 'Bush 2'),
    ('a4e6e1f5-b893-40bc-ab0b-07e2dfc9735a', 'Bush 3'),
    ('87af5b15-036e-4bab-921f-f964a41e2177', 'Bush 4'),
    ('43107d7e-a7ec-4f93-b8b2-d41ff4d68799', 'Gold Resource'),
    ('5f14ecfb-bfa8-43cd-8699-f21cda4eb80a', 'Gold Stone 1'),
    ('8f968242-1dd0-48d9-97e1-9ee0c9b5e091', 'Gold Stone 2'),
    ('61ddb73a-b554-4c5e-8362-354cd1ddd79f', 'Gold Stone 3'),
    ('2923a099-cfdd-4d1a-afd8-2a835d8f688a', 'Gold Stone 4'),
    ('437ebbfe-e853-45b2-b4ac-1be1131d6cf2', 'Gold Stone 5'),
    ('655a7f84-a5f7-4f10-9140-2fafe11673a0', 'Gold Stone 6'),
    ('6bee01b1-5d17-45b1-ba49-1399c0c142aa', 'Meat Resource'),
    ('d8ab12c7-6e7a-4a40-be45-c056c2d01c2a', 'Tool 1'),
    ('165938fc-4d3c-41fe-afcd-b6d799a508f9', 'Tool 2'),
    ('4ef21d39-d146-4b1d-96d0-64259088f268', 'Tool 3'),
    ('e9427c91-c902-4891-aab8-e31eb1670739', 'Tool 4'),
    ('77c99ecc-7b8f-4ff2-a2ed-2bf2e5bae27d', 'Rock 1'),
    ('e1fdd79c-0dd6-44ef-b4c1-c2cecb1c1743', 'Rock 2'),
    ('11627ead-5d04-4648-aad9-96d47c4e2d8a', 'Rock 3'),
    ('7da030bb-f37d-4e94-9adb-a0e15e522686', 'Rock 4'),
    ('7823820b-8986-4d60-b1e1-a19b0558c660', 'Black Archery Range'),
    ('02d68f55-0ac6-486a-950b-80045cfd6917', 'Black Barracks'),
    ('9864e1b7-c671-408e-a297-67b9e2747a34', 'Black Castle'),
    ('73bf8847-fbc6-44bc-9bc0-c0782229d382', 'Black House (Small)'),
    ('6df104f2-4ee7-4ac4-a288-8ddcc86b4213', 'Black House (Tiny)'),
    ('1fa87f82-fc42-425c-8fbf-6630d05e4be6', 'Black Monastery'),
    ('078ad5a9-e551-4793-8d75-c7d631e1abeb', 'Black Tower'),
    ('af84fbe7-e8e9-439b-91bb-c27a9c3e4cf6', 'Blue Tower'),
    ('65dc4756-3855-40ec-9ea2-ca1368ad75db', 'Red Archery Range'),
    ('c73697c6-14fc-4b68-a333-5d2707485282', 'Red Barracks'),
    ('fa476192-1418-46fd-97e3-515c740aaab3', 'Red Castle'),
    ('88485324-1f28-4c8b-9523-4a73fa34c2f5', 'Red Tower'),
    ('eff04501-58b5-4699-8dc1-6e7cc60e964f', 'Yellow Archery Range'),
    ('b754d906-39cb-410d-af75-45bf3d1d3ebc', 'Yellow Barracks'),
    ('3306d875-e383-4f9e-8758-a1fa3b288bc0', 'Yellow Castle'),
    ('44ca120d-db8f-43de-9527-ba181b8fe96a', 'Yellow House (Medium)'),
    ('98ea427b-319e-4ef9-8297-cba2804fd54f', 'Yellow House (Small)'),
    ('7679cc80-f3c3-42da-9eb3-fe98c4929ebc', 'Yellow House (Tiny)'),
    ('979fbce8-a7aa-4e12-81cf-89c4885e0e0a', 'Yellow Monastery'),
    ('d73977b4-f8da-43cc-90df-15c2c2459f95', 'Stump 1'),
    ('2636213a-c620-4abe-bce8-2c151656186b', 'Stump 2'),
    ('21c31e10-4b94-432c-a4e9-011e4f39c4bd', 'Stump 3'),
    ('28cea586-6bc5-438b-a64f-5d3001be567c', 'Stump 4'),
    ('94c0ec4e-dbf9-414c-aa7d-79feb90bd03a', 'Wood Resource'),
    ('80c4131b-6eff-4dd2-8718-f9d22e8f038b', 'Water Rock 1'),
    ('5614f430-d768-49dc-a405-ad52f8338155', 'Water Rock 2'),
    ('a31396dd-e93c-4182-b948-674f7be49785', 'Water Rock 3'),
    ('0e6be259-3b36-499e-9b26-7389f3a145bc', 'Water Rock 4');

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
BEGIN
    SELECT count(*) INTO bad FROM village_object WHERE asset_id IN (SELECT id FROM llm1193_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1193: % placement(s) of an asset this drops', bad;
    END IF;
    SELECT count(*) INTO bad FROM asset_slot WHERE asset_id IN (SELECT id FROM llm1193_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1193: % slot(s) on an asset this drops', bad;
    END IF;
    SELECT count(*) INTO bad FROM asset_refresh_default WHERE asset_id IN (SELECT id FROM llm1193_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1193: % refresh default(s) on an asset this drops', bad;
    END IF;
    -- A pinned id must still be the asset it was when this was written.
    SELECT count(*) INTO bad
      FROM asset a JOIN llm1193_asset d ON d.id = a.id
     WHERE a.name <> d.name OR a.pack_id IS DISTINCT FROM 'tiny-swords';
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1193: % asset(s) are not the Tiny Swords piece expected', bad;
    END IF;

    SELECT count(*) INTO bad FROM asset WHERE id IN (SELECT id FROM llm1193_asset);
    IF bad NOT IN (0, 48) THEN
        RAISE EXCEPTION 'LLM-1193: only % of the 48 assets are here', bad;
    END IF;
    SELECT count(*) INTO bad
      FROM asset_state s
     WHERE s.asset_id IN (SELECT id FROM llm1193_asset)
       AND (s.state <> 'default'
            OR EXISTS (SELECT 1 FROM asset_state_tag t WHERE t.state_id = s.id)
            OR EXISTS (SELECT 1 FROM asset_state_light l WHERE l.state_id = s.id));
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1193: % state(s) the down could not restore', bad;
    END IF;

    DELETE FROM asset_state WHERE asset_id IN (SELECT id FROM llm1193_asset);
    DELETE FROM asset WHERE id IN (SELECT id FROM llm1193_asset);
END $$;

COMMIT;
