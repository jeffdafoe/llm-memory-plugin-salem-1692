-- LLM-1623: what a shock of corn holds. A state tagged harvest-<n> gives n baskets when it is
-- husked (sim/corn_harvest.go). Moses James's field has twenty shocks: 480 baskets, one crib.

BEGIN;

INSERT INTO asset_state_tag (state_id, tag)
SELECT s.id, 'harvest-24' FROM asset_state s
 WHERE s.asset_id IN ('16230000-0000-4000-8000-000000000001', '16230000-0000-4000-8000-000000000002') AND s.state = 'autumn'
ON CONFLICT DO NOTHING;

COMMIT;
