-- LLM-1623 down: corn and the corn crib leave the catalog. Refuses while one is placed.

BEGIN;

LOCK TABLE village_object, asset, asset_state, asset_state_tag IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id::text LIKE '16230000-0000-4000-8000-00000000000_') THEN
        RAISE EXCEPTION 'LLM-1623: corn or a corn crib still stands in the village';
    END IF;
END $$;

DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id::text LIKE '16230000-0000-4000-8000-00000000000_';
DELETE FROM asset_state WHERE asset_id::text LIKE '16230000-0000-4000-8000-00000000000_';
DELETE FROM asset WHERE id::text LIKE '16230000-0000-4000-8000-00000000000_';

COMMIT;
