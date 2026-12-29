-- LLM-1546 down: the saves have no number any more. Apply with the engine stopped.

BEGIN;

ALTER TABLE public.world_state DROP COLUMN IF EXISTS save_number;

COMMIT;
