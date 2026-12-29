-- LLM-1547: a guest from another village knows how long his visit is.
--
-- WHY. His prompt says since when he is here and until when, that his shop at home is shut,
-- and if he has been here before. An engine is restarted many times in one visit, so this
-- is saved with the mark of LLM-1544:
--   guest_since      when he came in
--   guest_leaves_on  daybreak of the morning on which he means to go home
--   guest_shop       the name of his shop at home, NULL when he has none
--   guest_visits     which visit this is, from 1
-- All four are NULL for everybody who lives here, and for a guest from before this
-- migration (nobody could come yet); his prompt then says less.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order). An older engine does not know the columns and leaves them as they are.

BEGIN;

ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_since timestamptz;
ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_leaves_on timestamptz;
ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_shop varchar(40);
ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_visits integer;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_guest_visit;
ALTER TABLE public.actor ADD CONSTRAINT actor_guest_visit CHECK (
    (guest_village_id IS NOT NULL OR num_nonnulls(guest_since, guest_leaves_on, guest_shop, guest_visits) = 0)
    AND (guest_visits IS NULL OR guest_visits >= 1)
);

COMMIT;
