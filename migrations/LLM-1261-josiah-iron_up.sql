-- LLM-1261 slice 1: the distributor stocks iron, and the iron chain's price
-- anchors move up to what the village actually pays.
--
-- Why now, ahead of the bloomery: bar iron has been import-only since LLM-442,
-- and the factor sells it to Josiah. But Josiah never had an `iron` restock
-- entry (LLM-442 only seeded six bars into his inventory), so no "## Restocking"
-- line ever told him to buy it and "## What your wares fetch" never priced it.
-- Imports fell from about 29 bars a week (Sep 7 - Oct 26) to about 13 (since
-- Nov 2) and the forge ran dry in late November. The entry gives him a standing
-- reason to take the factor's iron now, and it is the channel the bloomery will
-- sell through later.
--
-- CAP 20. Ezekiel draws 25-30 bars a week when he can get them; twenty on the
-- shelf covers most of a week without tying up the distributor's purse.
--
-- PRICE ANCHORS (item_recipe wholesale / retail). The iron anchor of 2 / 3 was a
-- placeholder: live, Josiah sells to Ezekiel at about 6 a bar and buys from the
-- factor at about 4 (agent_action_log, 28 days to 2026-12-06). The goods made
-- from iron sat below their own input: Ezekiel sold whetstones at about 5.4
-- while paying about 6 for the bar.
--
--     iron               2 / 3   ->  5 / 7
--     whetstone          2 / 4   ->  5 / 8    (1 iron each)
--     horseshoe          2 / 3   ->  3 / 5    (2 per iron)
--     equipment_service  6 / 10  ->  6 / 14
--
-- equipment_service moves WITH the whetstone. The wright's ask is built from the
-- catalog margin, service retail less the stone's retail
-- (perception/equipment_service.go, wrightServiceAsk): 10 - 4 = 6 as designed.
-- Raising the stone to 8 without the service would cut that to 2. Keeping the
-- margin at 6 passes the dearer stone through to the business owners, which is
-- the LLM-648 design ("a rise in the material's price passes through to the
-- owners").
--
-- The rows are updated only where they still hold the values this migration
-- replaces, so an operator reprice made live through umbilical recipe/set is
-- left alone. item_recipe is an engine-owned reference table read at boot, so
-- the deploy's post-migration restart picks the new anchors up.
--
-- actor_attribute is CHECKPOINT-WRITTEN. The deploy runs migrations with the
-- engine stopped, so the restock merge applies cleanly and the next boot derives
-- the new RestockPolicy. Same per-kind merge as LLM-592: an existing iron entry
-- (an operator's) is never rewritten.

BEGIN;

UPDATE item_recipe SET wholesale_price = 5, retail_price = 7, updated_at = now()
 WHERE output_item = 'iron' AND wholesale_price = 2 AND retail_price = 3;

UPDATE item_recipe SET wholesale_price = 5, retail_price = 8, updated_at = now()
 WHERE output_item = 'whetstone' AND wholesale_price = 2 AND retail_price = 4;

UPDATE item_recipe SET wholesale_price = 3, retail_price = 5, updated_at = now()
 WHERE output_item = 'horseshoe' AND wholesale_price = 2 AND retail_price = 3;

UPDATE item_recipe SET retail_price = 14, updated_at = now()
 WHERE output_item = 'equipment_service' AND wholesale_price = 6 AND retail_price = 10;

DO $$
DECLARE
    distributor_id uuid;
BEGIN
    SELECT vo.owner_actor_id::uuid INTO distributor_id
      FROM village_object vo
     WHERE 'distributor' = ANY(vo.tags)
       AND vo.owner_actor_id IS NOT NULL
     LIMIT 1;

    IF distributor_id IS NULL THEN
        -- Fresh schema-only database (the integration harness) - nothing to do.
        RETURN;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM actor_attribute
                    WHERE actor_id = distributor_id AND slug = 'merchant') THEN
        RAISE EXCEPTION 'LLM-1261: the distributor has no merchant actor_attribute row to hold the iron line';
    END IF;

    UPDATE actor_attribute aa
       SET params = jsonb_set(
               aa.params,
               '{restock}',
               COALESCE(aa.params->'restock', '[]'::jsonb)
                   || jsonb_build_array(jsonb_build_object('item', 'iron', 'source', 'buy', 'max', 20)))
     WHERE aa.actor_id = distributor_id
       AND aa.slug = 'merchant'
       AND NOT (COALESCE(aa.params->'restock', '[]'::jsonb)
                @> jsonb_build_array(jsonb_build_object('item', 'iron')));

    IF NOT EXISTS (SELECT 1 FROM actor_attribute aa
                    WHERE aa.actor_id = distributor_id
                      AND aa.slug = 'merchant'
                      AND aa.params->'restock' @> jsonb_build_array(jsonb_build_object('item', 'iron'))) THEN
        RAISE EXCEPTION 'LLM-1261: the distributor iron line is still missing after the merge';
    END IF;
END $$;

COMMIT;
