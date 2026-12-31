-- LLM-1626 down: the Road Sign leaves the catalog. Those that stand become Wood Sign Posts, so
-- no village loses a connection. Run with the engine stopped.

BEGIN;

LOCK TABLE village_object, asset, asset_state, asset_state_tag IN SHARE ROW EXCLUSIVE MODE;

UPDATE village_object SET asset_id = '796d76b4-9a3b-4541-9852-98d389c1906a' WHERE asset_id = '16260000-0000-4000-8000-000000000001';

DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = '16260000-0000-4000-8000-000000000001';
DELETE FROM asset_state WHERE asset_id = '16260000-0000-4000-8000-000000000001';
DELETE FROM asset WHERE id = '16260000-0000-4000-8000-000000000001';

COMMIT;
