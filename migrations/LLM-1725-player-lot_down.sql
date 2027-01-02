-- LLM-1725 down: "Signs" is the last chapter again. The new one is gone with the players' records
-- of it, the Standing that they earned by it (or a later up would let them earn it twice), and
-- their lots. A tent on a lot stays where it is. Manual rollback only, with the engine stopped.
-- Rerun-safe.

BEGIN;

UPDATE public.story_mission SET next_mission_id = NULL
 WHERE id = 'signs-4' AND next_mission_id = 'ground-1';
UPDATE public.actor a SET standing = greatest(0, a.standing - done.earned)
  FROM (SELECT p.actor_id, sum(m.standing_reward) AS earned
          FROM public.pc_story_mission p JOIN public.story_mission m ON m.id = p.mission_id
         WHERE p.mission_id IN ('ground-1', 'ground-2') AND p.finished_at IS NOT NULL GROUP BY p.actor_id) done
 WHERE a.id::text = done.actor_id;
DELETE FROM public.pc_story_mission WHERE mission_id IN ('ground-1', 'ground-2');
DELETE FROM public.story_mission WHERE id IN ('ground-1', 'ground-2');
SET CONSTRAINTS ALL IMMEDIATE;

UPDATE public.village_object SET owner_actor_id = NULL
 WHERE asset_id = '4c983a73-be4c-5dc9-ac23-b03e01bebc5e' AND owner_actor_id IS NOT NULL;

ALTER TABLE public.story_mission DROP CONSTRAINT IF EXISTS story_mission_trigger_kind_check;
ALTER TABLE public.story_mission ADD CONSTRAINT story_mission_trigger_kind_check CHECK (trigger_kind IN
    ('camp_pitched', 'camp_fire_lit', 'slept_at_home', 'meal_at', 'spoke_with_villager',
     'omen_witnessed', 'item_acquired', 'ward_placed',
     'watch_kept', 'thing_mended', 'animal_fed', 'note_left', 'lots_visited'));

COMMIT;
