-- LLM-1683: what one of our own people has brought from another village and cannot have yet.
--
-- WHY. A good that only another village has gets an entry in item_kind when somebody brings it.
-- There is a limit for these entries, and the other village must describe the good in words that
-- can stand in a prompt. When that fails, the good must not be lost: he has paid for it. It cannot
-- be a row of `thing`, whose kind must be in item_kind. So the line waits here as it came, and
-- goes into his pack when there is an entry.
--
--   on_journey   he is still in the other village: the last word of what he has there
--   n            the order
--   good         sim.KeptGood
--
-- Each save writes the whole table, which is nearly always empty.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard deploy
-- order).

BEGIN;

CREATE TABLE IF NOT EXISTS public.kept_good (
    actor_id   uuid    NOT NULL REFERENCES public.actor(id) ON DELETE CASCADE,
    on_journey boolean NOT NULL,
    n          integer NOT NULL,
    good       jsonb   NOT NULL,
    PRIMARY KEY (actor_id, on_journey, n)
);

COMMIT;
