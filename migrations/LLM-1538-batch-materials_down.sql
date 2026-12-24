-- LLM-1538 down: a batch no longer keeps what was taken for it. Manual rollback only;
-- apply with the engine stopped. The `produced` rows in agent_action_log stay, and an
-- engine without the type shows no line for them. But it takes such a row, which has no
-- huddle, for a sign that the villager left the conversation: for the day of the rollback
-- the day note can miss some speech that she overheard.
--
-- Rerun-safe via IF EXISTS.

BEGIN;

ALTER TABLE actor DROP COLUMN IF EXISTS production_inputs;

COMMIT;
