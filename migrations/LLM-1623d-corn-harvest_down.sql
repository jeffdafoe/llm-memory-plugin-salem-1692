-- LLM-1623 down: a shock of corn gives nothing.

BEGIN;

DELETE FROM asset_state_tag t USING asset_state s
 WHERE s.id = t.state_id AND t.tag = 'harvest-24' AND s.asset_id IN ('16230000-0000-4000-8000-000000000001', '16230000-0000-4000-8000-000000000002');

COMMIT;
