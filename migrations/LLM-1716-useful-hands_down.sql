-- LLM-1716 down: "Arrival" leads to "Signs" again, and the chapter is gone with the players'
-- records of it, the Standing that they earned by it (or a later up would let them earn it
-- twice), and the letters on the posts. Manual rollback only, with the engine stopped.
-- Rerun-safe.

BEGIN;

UPDATE public.story_mission SET next_mission_id = 'signs-1'
 WHERE id LIKE 'arrival-%' AND next_mission_id = 'useful-1';
UPDATE public.actor a SET standing = greatest(0, a.standing - done.earned)
  FROM (SELECT p.actor_id, sum(m.standing_reward) AS earned
          FROM public.pc_story_mission p JOIN public.story_mission m ON m.id = p.mission_id
         WHERE p.mission_id LIKE 'useful-%' AND p.finished_at IS NOT NULL GROUP BY p.actor_id) done
 WHERE a.id::text = done.actor_id;
DELETE FROM public.pc_story_mission WHERE mission_id LIKE 'useful-%';
DELETE FROM public.story_mission WHERE id LIKE 'useful-%';
SET CONSTRAINTS ALL IMMEDIATE;

UPDATE public.village_object
   SET tags = ARRAY(SELECT tag FROM unnest(tags) WITH ORDINALITY AS t (tag, place) WHERE tag NOT LIKE 'lot-mark:%' ORDER BY place)
 WHERE EXISTS (SELECT 1 FROM unnest(tags) AS tag WHERE tag LIKE 'lot-mark:%');

ALTER TABLE public.story_mission DROP CONSTRAINT IF EXISTS story_mission_trigger_kind_check;
ALTER TABLE public.story_mission ADD CONSTRAINT story_mission_trigger_kind_check CHECK (trigger_kind IN
    ('camp_pitched', 'camp_fire_lit', 'slept_at_home', 'meal_at', 'spoke_with_villager',
     'omen_witnessed', 'item_acquired', 'ward_placed'));

COMMIT;
