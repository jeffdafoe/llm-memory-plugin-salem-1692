-- LLM-1326 down: drop the Magistrate's own look. The reverted code borrows the
-- preacher's again. Nobody else can wear this row, but an actor pointed at it by
-- hand is cleared first (actor.sprite_id has an FK).

BEGIN;

UPDATE public.actor SET sprite_id = NULL WHERE sprite_id = '13260c01-0000-4000-8000-000000000001';
DELETE FROM public.npc_sprite WHERE id = '13260c01-0000-4000-8000-000000000001';

COMMIT;
