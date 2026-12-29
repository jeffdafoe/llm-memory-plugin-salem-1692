-- LLM-1546 down: nobody travels between villages any more. Apply with the engine stopped.
--
-- It stops while one of our own people is in another village: without his row that village
-- could still have him while he walks about here. Bring everybody home first
-- (POST /umbilical/away/return).

BEGIN;

DO $$
DECLARE
    who text;
BEGIN
    SELECT string_agg(a.display_name, ', ') INTO who
      FROM public.actor_journey j JOIN public.actor a ON a.id = j.actor_id WHERE j.trip IS NOT NULL;
    IF who IS NOT NULL THEN
        RAISE EXCEPTION 'on a journey to another village: %. Bring them home first', who;
    END IF;
END $$;

-- Whoever is held is a guest, and has all that is his in his own row.
UPDATE public.actor SET presence = 'here', away_since = NULL WHERE presence = 'held';

DROP TABLE IF EXISTS public.actor_journey;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_presence_since;
ALTER TABLE public.actor ADD CONSTRAINT actor_presence_since CHECK (
       (presence = 'here' AND away_since IS NULL AND away_coins = 0)
    OR (presence IN ('away', 'left') AND away_since IS NOT NULL)
);

COMMIT;
