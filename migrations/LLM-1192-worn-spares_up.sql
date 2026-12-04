-- LLM-1192: each garment or tool keeps its own wear when it changes hands.
--
-- worn_spares is the wear left on each worn unit of the kind that the actor
-- carries but does not use (engine Actor.WornSpares). NULL = none. Written by the
-- checkpoint, like uses_left and worn_minutes_left.
--
-- Engine-checkpointed -> deploy stop -> migrate -> start. Rerun-safe.
BEGIN;

ALTER TABLE actor_inventory ADD COLUMN IF NOT EXISTS worn_spares INTEGER[];

COMMIT;
