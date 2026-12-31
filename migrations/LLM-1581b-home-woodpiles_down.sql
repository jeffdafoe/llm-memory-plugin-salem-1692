-- LLM-1581b down: the homes' woodpiles go, and the town's has no name again.
-- Apply with the engine stopped.

BEGIN;

DELETE FROM public.village_object WHERE id::text LIKE '15810000-0000-4000-8000-0000000000__' AND 'home-wood' = ANY (tags);
UPDATE public.village_object SET display_name = '', loiter_offset_x = NULL, loiter_offset_y = NULL
 WHERE id = '15800000-0000-4000-8000-0000000000a1' AND display_name = 'Town Woodpile';

COMMIT;
