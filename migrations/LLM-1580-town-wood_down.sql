-- LLM-1580 down: the woodpile goes, the Meeting House is no hearth any more, and the town
-- has no wood. What it had is gone with the column; the coins for it stay with the sawyer.
-- An older engine does not read the town's wood on a cart (world_state.carts).
-- Apply with the engine stopped.

BEGIN;

DELETE FROM public.village_object WHERE id = '15800000-0000-4000-8000-0000000000a1';
UPDATE public.village_object SET tags = array_remove(tags, 'hearth'), hearth_lit_until = NULL
 WHERE id = '019d9dd0-27db-728f-843a-5c9276b340d1' AND 'hearth' = ANY (tags);
DELETE FROM public.setting WHERE key IN ('town_wood_low', 'town_wood_full');
ALTER TABLE public.world_state DROP COLUMN IF EXISTS town_wood;

COMMIT;
