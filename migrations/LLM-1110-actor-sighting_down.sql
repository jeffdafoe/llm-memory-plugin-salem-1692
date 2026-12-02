-- Revert LLM-1110: drop the last-sighting record and its coverage start.
--
-- Manual-rollback only (the runner never applies _down.sql). Data-clean: without
-- these rows the engine renders no sighting lines and an absent neighbor named
-- in conversation gets no fact line, the pre-LLM-1110 behavior. Roll back the
-- engine first: a build with LLM-1110 reads world_state.sightings_since.
BEGIN;

DROP TABLE IF EXISTS public.actor_sighting;
ALTER TABLE world_state DROP COLUMN IF EXISTS sightings_since;

COMMIT;
