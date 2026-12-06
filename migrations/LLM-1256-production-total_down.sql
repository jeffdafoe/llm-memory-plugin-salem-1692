-- LLM-1256 down: a batch no longer keeps its total work; the smithy window
-- reads every batch as just begun. Manual rollback only; apply with the engine
-- stopped.
--
-- Rerun-safe via IF EXISTS.

BEGIN;

ALTER TABLE actor DROP COLUMN IF EXISTS production_total_seconds;

COMMIT;
