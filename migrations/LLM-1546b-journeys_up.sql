-- LLM-1546: people travel between villages.
--
-- WHY. Two villages must agree where one person is, also after a crash of either of them.
-- Each says something to the other only after it has saved it. So what a journey needs is
-- saved with the person, in one row for each of these two:
--
-- One of our own people who is in another village (actor.presence = 'away'):
--   trip, village_id, village  which journey, and where to
--   nights                     how long he means to stay
--   carries                    the number of the last word from there of what he has. An
--                              older word that comes later is not taken
--   heard_at                   when that village last said anything of him
-- A guest who has gone home (actor.presence = 'left'), and his home knows it. All of these
-- are NULL then. A guest without a row is told of until his home has answered.
--
-- A person who is sent away by an operator, without another village, has no row.
--
-- actor.presence gets the value 'held': a guest whose home has not said for ten minutes that
-- he may be here. He is out of the village until it does, and has all that is his.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order). An older engine cannot save a guest who is held, so run the down before a
-- rollback.

BEGIN;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_presence_since;
ALTER TABLE public.actor ADD CONSTRAINT actor_presence_since CHECK (
       (presence = 'here' AND away_since IS NULL AND away_coins = 0)
    OR (presence IN ('away', 'left') AND away_since IS NOT NULL)
    OR (presence = 'held' AND away_since IS NOT NULL AND away_coins = 0 AND guest_trip IS NOT NULL)
);

CREATE TABLE IF NOT EXISTS public.actor_journey (
    actor_id   uuid PRIMARY KEY REFERENCES public.actor(id) ON DELETE CASCADE,
    trip       uuid,
    village_id uuid,
    village    varchar(40),
    nights     integer,
    carries    bigint NOT NULL DEFAULT 0,
    heard_at   timestamptz,
    CONSTRAINT actor_journey_whole CHECK (num_nonnulls(trip, village_id, village, nights, heard_at) IN (0, 5))
);

COMMIT;
