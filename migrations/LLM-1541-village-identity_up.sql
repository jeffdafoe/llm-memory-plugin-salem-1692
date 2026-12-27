-- LLM-1541: a village has a name and an id.
--
-- 1. village_id, a random id that says which village this is. A migration runs once in
--    the life of a database, so each village gets its own here and keeps it: the engine
--    never writes this row, no route sets it, and a backup brings it back. A village
--    that has one already keeps that one.
-- 2. The texts of the story get a place for the village's name. The engine fills it in
--    when it shows them (villagePlaceholder in village_name.go), so in our village they
--    read as before. "Salem Town" is another place and stays. The titles are not filled
--    in, and none names the village. A later migration that adds such a text writes
--    {village} too.
--
-- The name itself, village_name, needs no row: the engine starts with "Salem" and saves it.

BEGIN;

INSERT INTO public.setting (key, value, description) VALUES
    ('village_id', gen_random_uuid()::text, 'Which village this is. Made once, never changed (LLM-1541).')
ON CONFLICT (key) DO NOTHING;

-- \m and \M are the start and the end of a word, and (?!...) is "not followed by".
UPDATE public.story_mission
   SET offer_text   = regexp_replace(offer_text, '\mSalem\M(?! Town\M)', '{village}', 'g'),
       done_text    = regexp_replace(done_text, '\mSalem\M(?! Town\M)', '{village}', 'g'),
       already_text = regexp_replace(already_text, '\mSalem\M(?! Town\M)', '{village}', 'g')
 WHERE offer_text || done_text || coalesce(already_text, '') LIKE '%Salem%';

COMMIT;
