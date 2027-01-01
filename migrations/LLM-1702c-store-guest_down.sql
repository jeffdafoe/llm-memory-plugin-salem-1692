-- Takes back LLM-1702c-store-guest. What he has told each player is lost. Run it with the engine
-- stopped, when the guest is not in the village (/umbilical/visitor/depart), and only after going back to an engine that does not read the two columns.

BEGIN;

ALTER TABLE public.recurring_visitor_acquaintance
    DROP COLUMN IF EXISTS tales_told,
    DROP COLUMN IF EXISTS all_told;

DELETE FROM public.npc_sprite WHERE id = '783f0c01-0000-4000-8000-00000000000b';

COMMIT;
