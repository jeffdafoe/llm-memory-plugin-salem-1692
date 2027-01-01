-- LLM-1623 down: nobody knows any more who was paid for a watch today. The coins that were paid
-- and the corn that is gone stay as they are. Manual rollback only, with the engine stopped.
-- Rerun-safe.

BEGIN;

ALTER TABLE public.world_state DROP COLUMN IF EXISTS watch_day;

COMMIT;
