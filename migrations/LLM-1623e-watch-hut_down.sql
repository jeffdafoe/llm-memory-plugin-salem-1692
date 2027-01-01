-- LLM-1623e down: the watch hut is gone. It refuses while one that somebody placed in the editor
-- still stands. Manual rollback only, with the engine stopped.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, village_object IN SHARE ROW EXCLUSIVE MODE;

DELETE FROM village_object WHERE id = '16230000-0000-4000-8000-0000000000d1';
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = '16230000-0000-4000-8000-000000000007') THEN
        RAISE EXCEPTION 'LLM-1623: other watch huts stand in the village: take them away first';
    END IF;
END $$;
DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = '16230000-0000-4000-8000-000000000007';
DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = '16230000-0000-4000-8000-000000000007';
DELETE FROM asset_state WHERE asset_id = '16230000-0000-4000-8000-000000000007';
DELETE FROM asset WHERE id = '16230000-0000-4000-8000-000000000007';

COMMIT;
