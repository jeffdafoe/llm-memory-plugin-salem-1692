-- LLM-1550 down: the days of a visit are not sent home any more. Apply with the engine stopped.
--
-- What is lost: which days of the last visits are told. An older engine does not ask. The
-- people of other villages who were never here go too, with what our villagers think of them:
-- an older engine would take them for guests who have been here.

BEGIN;

DELETE FROM public.actor WHERE guest_trip = '00000000-0000-0000-0000-000000000000';

DROP TABLE IF EXISTS public.actor_visit;

COMMIT;
