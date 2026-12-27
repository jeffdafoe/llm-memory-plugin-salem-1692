-- LLM-1541 down, by hand only. The texts of the story say "Salem" again. village_id
-- stays: it does no harm, and a new one later would make this another village.

BEGIN;

UPDATE public.story_mission
   SET offer_text   = replace(offer_text, '{village}', 'Salem'),
       done_text    = replace(done_text, '{village}', 'Salem'),
       already_text = replace(already_text, '{village}', 'Salem')
 WHERE offer_text || done_text || coalesce(already_text, '') LIKE '%{village}%';

COMMIT;
