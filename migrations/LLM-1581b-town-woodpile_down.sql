-- LLM-1581b down: the town's woodpile has no name again, and no place of its own to stand.
-- Apply with the engine stopped.

BEGIN;

UPDATE public.village_object SET display_name = '', loiter_offset_x = NULL, loiter_offset_y = NULL
 WHERE id = '15800000-0000-4000-8000-0000000000a1' AND display_name = 'Town Woodpile';

COMMIT;
