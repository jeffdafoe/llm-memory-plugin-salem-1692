-- LLM-1261 slice 1 down: drop the distributor's iron line and put the iron
-- chain's price anchors back.
--
-- Each anchor is restored only where it still holds this migration's value, so
-- a later live reprice is kept. The iron entry is matched by its EXACT value
-- (item, source and cap together), the LLM-592 down rule: an operator who tuned
-- the cap keeps the entry. Exact-value matching bounds the blast radius; it does
-- not establish provenance (argued in full in
-- LLM-592-distributor-clothing-restock_down.sql).
--
-- actor_attribute is checkpoint-written; apply with the engine stopped.

BEGIN;

UPDATE item_recipe SET wholesale_price = 2, retail_price = 3, updated_at = now()
 WHERE output_item = 'iron' AND wholesale_price = 5 AND retail_price = 7;

UPDATE item_recipe SET wholesale_price = 2, retail_price = 4, updated_at = now()
 WHERE output_item = 'whetstone' AND wholesale_price = 5 AND retail_price = 8;

UPDATE item_recipe SET wholesale_price = 2, retail_price = 3, updated_at = now()
 WHERE output_item = 'horseshoe' AND wholesale_price = 3 AND retail_price = 5;

UPDATE item_recipe SET retail_price = 10, updated_at = now()
 WHERE output_item = 'equipment_service' AND wholesale_price = 6 AND retail_price = 14;

DO $$
DECLARE distributor_id uuid;
BEGIN
    SELECT vo.owner_actor_id::uuid INTO distributor_id
      FROM village_object vo
     WHERE 'distributor' = ANY(vo.tags)
       AND vo.owner_actor_id IS NOT NULL
     LIMIT 1;

    IF distributor_id IS NULL THEN
        RETURN;
    END IF;

    UPDATE actor_attribute aa
       SET params = jsonb_set(
               aa.params,
               '{restock}',
               COALESCE(
                   (SELECT jsonb_agg(entry ORDER BY ord)
                      FROM jsonb_array_elements(aa.params->'restock')
                           WITH ORDINALITY AS t(entry, ord)
                     WHERE entry <> jsonb_build_object('item', 'iron', 'source', 'buy', 'max', 20)),
                   '[]'::jsonb))
     WHERE aa.actor_id = distributor_id
       AND aa.slug = 'merchant'
       AND aa.params->'restock' IS NOT NULL;
END $$;

COMMIT;
