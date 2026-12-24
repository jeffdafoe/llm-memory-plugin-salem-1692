-- LLM-1527 down: every forest tree, the seven kinds and the good `log` go. Refuses while
-- somebody holds a log or one was traded: that is history to settle by hand first. Run it
-- with the engine stopped, before the engine is taken back: an older one shows only the
-- summer looks.

BEGIN;

DO $$
BEGIN
    CREATE TEMP TABLE llm1527_asset ON COMMIT DROP AS
    SELECT ('019e5f00-c401-7a10-9e00-0000015270' || lpad(v::text, 2, '0'))::uuid AS id FROM generate_series(1, 21) v;
    IF EXISTS (SELECT 1 FROM actor_inventory WHERE item_kind = 'log')
       OR EXISTS (SELECT 1 FROM pay_ledger WHERE item_kind = 'log')
       OR EXISTS (SELECT 1 FROM scene_quote WHERE item_kind = 'log')
       OR EXISTS (SELECT 1 FROM item_recipe WHERE inputs @> '[{"item": "log"}]')
       OR EXISTS (SELECT 1 FROM object_refresh r JOIN village_object o ON o.id = r.object_id
                   WHERE r.gather_item = 'log' AND o.asset_id NOT IN (SELECT id FROM llm1527_asset)) THEN
        RAISE EXCEPTION 'LLM-1527: logs are in use';
    END IF;
    DELETE FROM village_object WHERE asset_id IN (SELECT id FROM llm1527_asset);
    DELETE FROM asset_state_tag WHERE state_id IN (SELECT s.id FROM asset_state s JOIN llm1527_asset a ON a.id = s.asset_id);
    DELETE FROM asset_state WHERE asset_id IN (SELECT id FROM llm1527_asset);
    DELETE FROM asset WHERE id IN (SELECT id FROM llm1527_asset);
    DELETE FROM item_kind WHERE name = 'log';
END $$;

COMMIT;
