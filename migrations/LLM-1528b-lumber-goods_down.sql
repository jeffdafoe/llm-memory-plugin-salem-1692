-- LLM-1528, part 2, down: a repair takes nails alone again, firewood is made of nothing
-- again (unless somebody has changed the recipe since), the stacks have one look, and
-- boards go. A village that got firewood from the up keeps it.
--
-- It refuses, by the foreign keys, while anybody holds a board or the ledger names one,
-- and if somebody still makes or buys one (the people's own down goes first). `log` stays:
-- it is the forest's (LLM-1527), whose own down takes it.

BEGIN;

LOCK TABLE actor_attribute, asset_state, asset_state_tag, item_kind, item_recipe, setting, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM actor_attribute WHERE params->'restock' @> '[{"item": "board"}]') THEN
        RAISE EXCEPTION 'LLM-1528b down: somebody still makes or buys boards';
    END IF;
END $$;

DELETE FROM setting WHERE key = 'stall_boards_per_repair';
UPDATE item_recipe SET retail_price = 16, updated_at = now() WHERE output_item = 'business_repair' AND retail_price = 22;
UPDATE item_recipe SET output_qty = 1, rate_qty = 2, rate_per_hours = 1, inputs = '[]', updated_at = now()
 WHERE output_item = 'firewood' AND output_qty = 6 AND rate_qty = 6 AND inputs = '[{"item": "log", "qty": 2}]';

UPDATE village_object o SET current_state = 'default' FROM asset a WHERE a.id = o.asset_id AND a.id IN ('7d0e4b52-1528-5a11-9c01-5a3711d00002', '7d0e4b52-1528-5a11-9c01-5a3711d00003', '7d0e4b52-1528-5a11-9c01-5a3711d00004') AND o.current_state IN ('low', 'empty');
DELETE FROM asset_state_tag t USING asset_state s, asset a WHERE s.id = t.state_id AND a.id = s.asset_id AND a.id IN ('7d0e4b52-1528-5a11-9c01-5a3711d00002', '7d0e4b52-1528-5a11-9c01-5a3711d00003', '7d0e4b52-1528-5a11-9c01-5a3711d00004')
   AND (t.tag LIKE 'stock-log-%' OR t.tag LIKE 'stock-board-%' OR t.tag LIKE 'stock-firewood-%');
DELETE FROM asset_state s USING asset a WHERE a.id = s.asset_id AND a.id IN ('7d0e4b52-1528-5a11-9c01-5a3711d00002', '7d0e4b52-1528-5a11-9c01-5a3711d00003', '7d0e4b52-1528-5a11-9c01-5a3711d00004') AND s.state IN ('low', 'empty');

DELETE FROM item_recipe WHERE output_item = 'board';
DELETE FROM item_kind WHERE name = 'board';

COMMIT;
