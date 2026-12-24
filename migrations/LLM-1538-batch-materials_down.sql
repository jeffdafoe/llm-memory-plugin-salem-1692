-- LLM-1538 down: a batch no longer keeps what was taken for it. Manual rollback only;
-- apply with the engine stopped. The `produced` rows in agent_action_log stay: an
-- engine without the type shows nothing for them.
--
-- Rerun-safe via IF EXISTS.

BEGIN;

ALTER TABLE actor DROP COLUMN IF EXISTS production_inputs;

COMMIT;
