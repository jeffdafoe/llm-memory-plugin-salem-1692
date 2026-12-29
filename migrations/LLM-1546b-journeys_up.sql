-- LLM-1546: people travel between villages.
--
-- WHY. Two villages must agree where one person is, also after a crash of either of them.
-- Each says something to the other only after it has saved it. So what a journey needs is
-- saved with the person: one row for each of our own people who is in another village, and
-- one for each guest, here or gone home.
--
-- Of our own person (actor.presence = 'away'):
--   trip, village_id, village  which journey, and where to
--   carries                    the number of the last word from there of what he has. An
--                              older word that comes later is not taken
--   heard_at                   when that village last said anything of him
-- Of a guest (actor.guest_* are set, the trip is there):
--   arrived_at                 when this visit began
--   settled                    his home knows that he has left. Until then we tell it again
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
    carries    bigint NOT NULL DEFAULT 0,
    heard_at   timestamptz,
    arrived_at timestamptz,
    settled    boolean NOT NULL DEFAULT false,
    CONSTRAINT actor_journey_one_kind CHECK (
           (num_nonnulls(trip, village_id, village, heard_at) = 4 AND arrived_at IS NULL)
        OR (num_nonnulls(trip, village_id, village, heard_at) = 0 AND arrived_at IS NOT NULL)
    )
);

-- A guest from before this migration. There is none in a real village: until now only the
-- tests could make one.
INSERT INTO public.actor_journey (actor_id, arrived_at, settled)
SELECT id, COALESCE(away_since, now()), presence = 'left' FROM public.actor WHERE guest_trip IS NOT NULL
ON CONFLICT DO NOTHING;

COMMIT;
