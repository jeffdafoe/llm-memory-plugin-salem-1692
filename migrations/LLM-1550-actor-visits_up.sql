-- LLM-1550: a villager who comes home knows where he was.
--
-- WHY. The host sends the days of a visit home, for his memory. Both villages keep how far
-- they are, so that a day is taken once, also when a message comes twice or an engine dies:
--
--   actor_id             one of our own villagers, or a guest
--   trip                 which journey
--   village_id, village  the other village: where he was. For a guest his own one
--   began_at, ended_at   when he left home and came back. For a guest his stay here.
--                        ended_at is NULL while it goes on
--   let_in_at            at home: when it first allowed the other village to have him. That
--                        village has no day before it
--   told                 the last day (UTC) that is saved at his home. NULL: none yet
--   met                  at home: whom he met there, by actor.id. No foreign key: somebody who
--                        is forgotten is only left out
--
-- For three days after ended_at his prompt says that he came home, and a row goes after seven.
--
-- The people whom he met there get a row in actor like a guest who has gone home, with
-- guest_trip 00000000-0000-0000-0000-000000000000: they were never here. So relationships with
-- them have their foreign key, and need nothing new here.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard deploy
-- order).

BEGIN;

CREATE TABLE IF NOT EXISTS public.actor_visit (
    actor_id   uuid NOT NULL REFERENCES public.actor(id) ON DELETE CASCADE,
    trip       uuid NOT NULL,
    village_id uuid NOT NULL,
    village    varchar(40) NOT NULL,
    began_at   timestamptz NOT NULL,
    ended_at   timestamptz,
    told       date,
    met        uuid[] NOT NULL DEFAULT '{}',
    let_in_at  timestamptz,
    PRIMARY KEY (actor_id, trip)
);

COMMIT;
