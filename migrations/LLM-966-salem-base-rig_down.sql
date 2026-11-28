-- LLM-966 down: John Ellis back on his Mana Seed sprite, his salem_base row
-- removed, and the rig check back to 'farmer_base' only (which fails while
-- any other salem_base row is left).

BEGIN;

UPDATE public.actor
   SET sprite_id = '6a957824-f788-5600-befe-c9b3be254b97'
 WHERE id = '019da6b2-7074-7b19-ab19-89b6fc3a29a1'
   AND sprite_id = '966f0c01-0000-4000-8000-000000000001';

DELETE FROM public.npc_sprite WHERE id = '966f0c01-0000-4000-8000-000000000001';

ALTER TABLE public.npc_sprite DROP CONSTRAINT IF EXISTS npc_sprite_rig_check;
ALTER TABLE public.npc_sprite ADD CONSTRAINT npc_sprite_rig_check
    CHECK (rig IS NULL OR rig IN ('farmer_base'));

COMMIT;
