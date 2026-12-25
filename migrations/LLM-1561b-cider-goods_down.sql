-- LLM-1561, part 3, down: the twenty trees, the buy lines and the goods go; Prudence
-- Ward's apple line and the ground come back.
--
-- It refuses, by the foreign keys, while anybody holds cider or a keg or the ledger
-- names one, and if a line of somebody's own still makes or buys them (the people's own
-- down goes first). A tile painted since is left as it is, and so is a line whose
-- number somebody has changed: that one then stops the goods from going.

BEGIN;

LOCK TABLE actor, actor_attribute, asset, asset_state_tag, item_kind, item_recipe, item_satisfies, object_refresh, setting, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    line record;
    tile record;
    land bytea;
    wide integer;
    high integer;
    spot integer;
    trees CONSTANT uuid[] := ARRAY[
        '1d6513ee-ea05-56fc-b63c-74e19925f03b',
        'deb90a48-d595-58f8-91f0-19677d765016',
        '2536730c-d29d-5564-a5af-28081213e9ba',
        'ba347ae3-cab3-526d-b231-ef8e51b41931',
        '9a6e5e1f-f5f5-5055-8d4d-1dd91f780cce',
        'bed65767-b75e-5d98-902b-3815e351e756',
        '45ee201b-952f-5d6b-892d-779532484595',
        '0b5c4dc3-545d-53be-9153-10c8c964d350',
        'd553e616-68ad-5262-854e-b7eb046095fd',
        'fa37a9bf-0abb-5b6c-bdfd-34a7a4f91c50',
        'd35a91c0-6b8e-5963-a246-05a961e62c5a',
        'de0992ab-ec37-508d-8042-737312a76eaa',
        '90cd52b9-b8ce-52e6-865d-df663032de1a',
        '5f67628c-6ec8-5ea5-a00c-299db4ec4007',
        '6f691a97-faea-51d9-9bbb-c4b3d57becdf',
        'a55996c7-b52d-511b-94e5-d64ed5879f35',
        'b384f1b6-fd22-52c1-89a3-5a5950033e1d',
        '27d19e99-e5af-5492-b49a-bb2189034342',
        '7440582b-697c-5007-9df7-5a131893bf4d',
        'fca103f2-085e-5ce6-a40a-5e7f862e17d7']::uuid[];
BEGIN
    FOR line IN SELECT * FROM (VALUES
        ('70419d0c-3668-428c-8bd8-633993c3aa60'::uuid, 'innkeeper', 8),        -- Hannah Boggs, the Inn
        ('019da6b2-7074-7b19-ab19-89b6fc3a29a1'::uuid, 'tavernkeeper', 6),     -- John Ellis, the Tavern
        ('019dcac2-e78a-715e-91b7-101f339b0891'::uuid, 'merchant', 8)          -- Josiah Thorne, the General Store
    ) v (actor, slug, cap) LOOP
        UPDATE actor_attribute SET params = jsonb_set(params, '{restock}', COALESCE((
                   SELECT jsonb_agg(e ORDER BY i) FROM jsonb_array_elements(params->'restock') WITH ORDINALITY v (e, i)
                    WHERE e <> jsonb_build_object('item', 'cider', 'source', 'buy', 'max', line.cap)), '[]'))
         WHERE actor_id = line.actor AND slug = line.slug AND params->'restock' @> '[{"item": "cider"}]';
    END LOOP;
    IF EXISTS (SELECT 1 FROM actor_attribute WHERE params->'restock' @> '[{"item": "cider"}]' OR params->'restock' @> '[{"item": "cider_keg"}]') THEN
        RAISE EXCEPTION 'LLM-1561 down: somebody still makes or buys cider';
    END IF;

    IF to_regclass('llm1561b_ground') IS NOT NULL THEN
        DELETE FROM object_refresh WHERE object_id = ANY (trees);
        DELETE FROM village_object WHERE id = ANY (trees);
        UPDATE actor_attribute SET params = jsonb_set(params, '{restock}', (
                   SELECT jsonb_agg(CASE WHEN e->>'item' = 'apples' AND e->>'source' = 'forage' AND e->>'max' = '40' THEN e || '{"max": 10}' ELSE e END ORDER BY i)
                     FROM jsonb_array_elements(params->'restock') WITH ORDINALITY v (e, i)))
         WHERE actor_id = '019dbcec-1149-7149-8a49-2cdb54680b86' AND slug = 'herbalist' AND jsonb_array_length(params->'restock') > 0;
        SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
        FOR tile IN SELECT * FROM llm1561b_ground LOOP
            spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
            IF get_byte(land, spot) = 1 THEN
                land := set_byte(land, spot, tile.was);
            END IF;
        END LOOP;
        UPDATE village_terrain SET data = land, updated_by = 'LLM-1561b down', updated_at = now() WHERE id = 1;
        DROP TABLE llm1561b_ground;
    END IF;
END $$;

DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = '4a10a8f7-bc02-5dba-ae9f-2c4a814f5fa5' AND t.tag LIKE 'stock-apples-%';
UPDATE setting SET value = (value::jsonb - 'cider_keg')::text WHERE key = 'pricing_overrides';
DELETE FROM item_recipe WHERE output_item IN ('cider', 'cider_keg');
DELETE FROM item_satisfies WHERE item_kind = 'cider';
DELETE FROM item_kind WHERE name IN ('cider', 'cider_keg');

COMMIT;
