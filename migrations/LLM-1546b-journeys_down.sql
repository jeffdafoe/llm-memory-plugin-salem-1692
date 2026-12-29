-- LLM-1546 down: nobody travels between villages any more. Apply with the engine stopped.
--
-- An older engine knows nothing of leases. So it stops while one of our own people is in
-- another village, who could be in both then, and while a guest is here or held, whom his
-- home could have back already. Before it: POST /umbilical/away/return for each of them, wait
-- until GET /umbilical/away shows nobody with a trip and nobody who is held, then stop the
-- engine.

BEGIN;

DO $$
DECLARE
    who text;
BEGIN
    SELECT string_agg(a.display_name, ', ' ORDER BY a.display_name) INTO who
      FROM public.actor a LEFT JOIN public.actor_journey j ON j.actor_id = a.id
     WHERE j.trip IS NOT NULL OR (a.guest_trip IS NOT NULL AND a.presence IN ('here', 'held'));
    IF who IS NOT NULL THEN
        RAISE EXCEPTION 'between two villages: %. Send everybody home first', who;
    END IF;
END $$;

DROP TABLE IF EXISTS public.actor_journey;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_presence_since;
ALTER TABLE public.actor ADD CONSTRAINT actor_presence_since CHECK (
       (presence = 'here' AND away_since IS NULL AND away_coins = 0)
    OR (presence IN ('away', 'left') AND away_since IS NOT NULL)
);

COMMIT;
