-- LLM-1544 down. Same engine-stopped caveat as the up.
--
-- Guests are deleted, those in the village and those who have gone home: without the mark
-- an engine would keep them as scenery with the name of somebody from elsewhere. What
-- people here remember of them goes with them. The purse and the pack of a guest who is
-- here are lost in this village; his own village knows what he had.

BEGIN;

DELETE FROM public.actor WHERE guest_village_id IS NOT NULL;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_person_name_excl;
ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_guest_whole;
ALTER TABLE public.actor
    DROP COLUMN IF EXISTS guest_village_id,
    DROP COLUMN IF EXISTS guest_village,
    DROP COLUMN IF EXISTS guest_home_id,
    DROP COLUMN IF EXISTS guest_trip;

COMMIT;
