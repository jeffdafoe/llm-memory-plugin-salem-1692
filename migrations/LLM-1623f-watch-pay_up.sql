-- LLM-1623: what the night watches of a village day have paid and cost (sim/watch_pay.go).
--
-- world_state.watch_day: {"day": the date, "lost": baskets of corn gone from the crib that day,
-- "watched": the players who have had their first watch, the one that the town pays for}.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start). A rerun changes
-- nothing. An older engine runs with the column, so a rollback does not need the down.

BEGIN;

ALTER TABLE public.world_state ADD COLUMN IF NOT EXISTS watch_day jsonb NOT NULL DEFAULT '{}'::jsonb;

COMMIT;
