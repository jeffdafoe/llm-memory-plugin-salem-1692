-- LLM-1462: who a carried good was bought of, and when.
--
-- bought_from is the seller's name, not an actor id: a visitor who sold the good is
-- gone from the actor table later. NULL in both = the engine does not know, or the
-- units came from more than one place (engine Actor.BoughtFrom). Written by the
-- checkpoint, like worn_spares. Starts empty; it fills as villagers buy.
--
-- Engine-checkpointed -> deploy stop -> migrate -> start. Rerun-safe.
BEGIN;

ALTER TABLE actor_inventory ADD COLUMN IF NOT EXISTS bought_from TEXT;
ALTER TABLE actor_inventory ADD COLUMN IF NOT EXISTS bought_at TIMESTAMPTZ;

COMMIT;
