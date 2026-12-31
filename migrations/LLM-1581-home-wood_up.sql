-- LLM-1581: the homes burn firewood that was laid in for the winter (sim/home_wood.go), and
-- the town keeps some for the houses in want (sim/town_share.go).
--
-- village_object.home_wood: the wood of a villager's home, in hundredths of a minute of full
-- fire. NULL: never given any, as everything that is no home. The engine gives a house its
-- first wood by itself.
-- world_state.town_share: {"set_aside": bundles for the houses in want, "missing": bundles
-- taken beyond the share that the constable has not noticed yet, "loads": {house: when it
-- last had one}}.
--
-- It is all off until the setting home_wood_enabled is true.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start). A rerun changes
-- nothing. An older engine runs with the columns, so a rollback does not need the down.

BEGIN;

ALTER TABLE public.village_object ADD COLUMN IF NOT EXISTS home_wood integer;
ALTER TABLE public.village_object DROP CONSTRAINT IF EXISTS village_object_home_wood_check;
ALTER TABLE public.village_object ADD CONSTRAINT village_object_home_wood_check CHECK (home_wood >= 0);
ALTER TABLE public.world_state ADD COLUMN IF NOT EXISTS town_share jsonb NOT NULL DEFAULT '{}'::jsonb;

COMMIT;
