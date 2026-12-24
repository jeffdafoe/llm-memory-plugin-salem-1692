-- LLM-1537 down: chapter 1 is one fixed chain again, camp first. Players keep
-- their progress. One who began by day has no row for "Make Camp", and the old
-- engine offers it to them at the next load.
BEGIN;

UPDATE public.story_mission SET seq = v.seq, next_mission_id = v.next
  FROM (VALUES
    ('arrival-1', 1, 'arrival-2'),
    ('arrival-2', 2, 'arrival-3'),
    ('arrival-3', 3, 'arrival-4'),
    ('arrival-4', 4, 'arrival-5'),
    ('arrival-5', 5, 'signs-1')
  ) AS v (id, seq, next)
 WHERE story_mission.id = v.id;

UPDATE public.story_mission
   SET offer_text = 'No one in Salem knows who you are yet. Find one of the villagers and talk with them.'
 WHERE id = 'arrival-5'
   AND offer_text = 'No one in Salem knows who you are yet. Find one of the villagers and talk with them. By day the shops keep their doors open, and whoever keeps one will hear you out.';

-- next_mission_id is a deferred FK; fire its checks now, since ALTER TABLE
-- refuses a table with pending trigger events.
SET CONSTRAINTS ALL IMMEDIATE;

ALTER TABLE public.story_mission DROP COLUMN IF EXISTS part_of_day;

COMMIT;
