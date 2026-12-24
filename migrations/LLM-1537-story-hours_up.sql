-- LLM-1537: a new player's first story steps follow the hour.
--
-- Chapter 1 ("Arrival", LLM-892) was one fixed chain that began with "Make Camp"
-- at any hour. A tent and a fire make sense toward evening; by day the first
-- thing is to find somebody and talk.
--
-- WHAT:
--   1. story_mission.part_of_day: 'day' or 'evening' for a beat that is best begun
--      then, NULL for a beat with a fixed place in the chain. The engine offers the
--      chapter's first undone beat that fits the hour (pickStoryBeat, story.go).
--   2. The camp, the fire and the night are evening beats; the talk and the meal
--      are day beats, the talk now before the meal (seq).
--   3. next_mission_id of all five is chapter 2's first beat: for a beat with a
--      part of the day it says what follows when the chapter has none left.
--   4. The talk's offer says where to find somebody, as it is now often the first
--      thing they read. It must be true at any hour: it can be read at night too. Only the text LLM-892 wrote is replaced.
--
-- Players' progress rows are not touched: a player in the middle of the chapter
-- keeps the open beat. ENGINE-OWNED reference data, read at boot; deploy.sh runs
-- stop -> migrate -> start. Rerunning ends in the same place.

BEGIN;

ALTER TABLE public.story_mission ADD COLUMN IF NOT EXISTS part_of_day text;
ALTER TABLE public.story_mission DROP CONSTRAINT IF EXISTS story_mission_part_of_day_check;
ALTER TABLE public.story_mission ADD CONSTRAINT story_mission_part_of_day_check
    CHECK (part_of_day IN ('day', 'evening'));

UPDATE public.story_mission SET part_of_day = v.part, seq = v.seq, next_mission_id = 'signs-1'
  FROM (VALUES
    ('arrival-1', 'evening', 1),
    ('arrival-2', 'evening', 2),
    ('arrival-3', 'evening', 3),
    ('arrival-5', 'day', 4),
    ('arrival-4', 'day', 5)
  ) AS v (id, part, seq)
 WHERE story_mission.id = v.id;

UPDATE public.story_mission
   SET offer_text = 'No one in Salem knows who you are yet. Find one of the villagers and talk with them. By day the shops keep their doors open, and whoever keeps one will hear you out.'
 WHERE id = 'arrival-5'
   AND offer_text = 'No one in Salem knows who you are yet. Find one of the villagers and talk with them.';

COMMIT;
