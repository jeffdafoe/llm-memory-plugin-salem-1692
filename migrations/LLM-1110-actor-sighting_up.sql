-- LLM-1110: whom each villager last saw, where and when.
--
-- A witness asked about an absent neighbor had nothing true on his page and
-- invented what he "saw". The engine now keeps, per ordered (viewer, seen) pair,
-- the LAST sighting: the time and the place. Perception reads it when an absent
-- person is named in the viewer's conversation. The live record is in memory
-- (World.SightingLedger, engine/sim/sighting_ledger.go); these rows exist so it
-- survives a restart.
--
-- WHY DURABLE. The window is seven days and the village restarts several times
-- a day. An in-memory record would be empty most of the time, and an empty
-- record renders a FALSE "you have not seen her this past week". Same reasoning
-- as actor_contact (LLM-546/547). Nothing polls this table; the engine reads it
-- once at boot.
--
-- Written by the one-minute checkpoint (SaveWorld) as one batched upsert plus a
-- window-predicate DELETE (seen_at outside [now - 7 days, now + 5 minutes]).
-- The delete is the only reclamation path and it is needed: a transient visitor
-- gets a fresh actor id every visit, so pairs that have ever existed grow
-- without limit even though live actors do not.
--
-- world_state.sightings_since is when the record began (the first sweep). The
-- "have not seen" line claims only the span since then. NULL until the first
-- sweep after this migration.
--
-- Engine-checkpointed → deploy stop -> migrate -> start. Rerun-safe.
BEGIN;

-- actor_sighting — one row per ORDERED pair (viewer, seen).
--
--   * actor_id   — the viewer (an NPC; players keep no record).
--   * seen_id    — the actor seen (an NPC or a present player).
--   * seen_at    — the last minute they were in sight of each other.
--   * place_kind — 'inside' (place_id is a structure id), 'near' (place_id is
--                  a village object id), 'road' (place_id is ''). The engine
--                  drops the place of a kind it does not know at load.
--   * place_id   — see place_kind.
--
-- NO FOREIGN KEY on either id, the actor_contact posture: a visitor's actor row
-- is deleted at cleanup and its sightings must age out, not block the delete or
-- cascade away. A row naming a departed actor is never read (perception looks a
-- record up only for a name it matched against live actors).
CREATE TABLE IF NOT EXISTS public.actor_sighting (
    actor_id text NOT NULL,
    seen_id text NOT NULL,
    seen_at timestamp with time zone NOT NULL,
    place_kind text NOT NULL DEFAULT '',
    place_id text NOT NULL DEFAULT '',
    CONSTRAINT actor_sighting_pkey PRIMARY KEY (actor_id, seen_id),
    CONSTRAINT actor_sighting_not_self CHECK (actor_id <> seen_id)
);

ALTER TABLE world_state ADD COLUMN IF NOT EXISTS sightings_since timestamp with time zone;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_name = 'world_state' AND column_name = 'sightings_since') THEN
        RAISE EXCEPTION 'LLM-1110: world_state.sightings_since missing after ALTER';
    END IF;
END $$;

COMMIT;
