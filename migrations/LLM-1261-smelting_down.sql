-- LLM-1261 slice 3, down: the ironmaster's trade comes out again.
--
-- Reverses LLM-1261-smelting_up.sql: factor iron back to 10, Malcolm back to
-- an unlinked villager with no trade, the pit's stock rows gone, the iron recipe
-- back to no inputs at 1 a hour, and bog_ore gone. The placements and Malcolm
-- himself were made live and stay (remove them through the umbilical if wanted).
--
-- bog_ore is deleted only if nothing still records it. Its inventory rows are
-- cleared here, but a pay_ledger or scene_quote row that names bog_ore is trade
-- history: the down refuses rather than lose it.
--
-- Like the up, this must run with the engine stopped.

BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pay_ledger WHERE item_kind = 'bog_ore')
       OR EXISTS (SELECT 1 FROM scene_quote WHERE item_kind = 'bog_ore') THEN
        RAISE EXCEPTION 'LLM-1261 down: bog_ore has been traded (pay_ledger / scene_quote rows); refusing to delete the item';
    END IF;
END
$$;

UPDATE setting SET value = '10'
 WHERE key = 'visitor_factor_iron_units' AND value = '4';

DELETE FROM actor_attribute
 WHERE actor_id = '5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f'
   AND slug IN ('merchant', 'businessowner');

UPDATE actor
   SET llm_memory_agent = NULL,
       role             = NULL
 WHERE id = '5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f';

-- Every bog_ore row, whoever holds it, so the item can go.
DELETE FROM actor_inventory WHERE item_kind = 'bog_ore';

DELETE FROM object_refresh WHERE gather_item = 'bog_ore' AND attribute IS NULL;
DELETE FROM asset_refresh_default WHERE gather_item = 'bog_ore' AND attribute IS NULL;

UPDATE item_recipe
   SET inputs         = '[]'::jsonb,
       output_qty     = 1,
       rate_qty       = 1,
       rate_per_hours = 1,
       updated_at     = now()
 WHERE output_item = 'iron';

-- item_recipe and item_satisfies cascade from item_kind.
DELETE FROM item_kind WHERE name = 'bog_ore';

COMMIT;
