-- LLM-1725: story chapter 4, "Ground of Your Own", after "Signs". The town gives a player who has
-- become an Inhabitant one of the house lots (LLM-1556), and they move their tent onto it.
--
-- Two beats of 10 Standing:
--   ground-1  ask the constable about the lot; it is theirs then
--   ground-2  pitch the tent on it
-- The lot is its survey post, and its owner is village_object.owner_actor_id, as LLM-1556 left
-- room for. A village without lots, without a free one or without a constable passes both over.
--
-- Two trigger kinds join the CHECK list (engine/sim/story.go). {constable} in a text is filled in
-- by the engine (house_lots.go).
--
-- "Signs" now leads here. A player who has finished it gets the first beat at the next load.
--
-- Rerun-safe: the rows insert ON CONFLICT DO NOTHING. ENGINE-OWNED reference data, read at boot;
-- deploy.sh runs stop -> migrate -> start.

BEGIN;

ALTER TABLE public.story_mission DROP CONSTRAINT IF EXISTS story_mission_trigger_kind_check;
ALTER TABLE public.story_mission ADD CONSTRAINT story_mission_trigger_kind_check CHECK (trigger_kind IN
    ('camp_pitched', 'camp_fire_lit', 'slept_at_home', 'meal_at', 'spoke_with_villager',
     'omen_witnessed', 'item_acquired', 'ward_placed',
     'watch_kept', 'thing_mended', 'animal_fed', 'note_left', 'lots_visited',
     'lot_asked', 'camp_on_lot'));

INSERT INTO public.story_mission
    (id, chapter, seq, title, offer_text, done_text, already_text, trigger_kind, trigger_args, standing_reward, next_mission_id, is_start, part_of_day)
VALUES
    ('ground-1', 'Ground of Your Own', 1, 'The Town Sets It Down',
     'You are an Inhabitant now, and there is a page with your name on it. Find {constable} and ask about the lot.',
     'It is on paper now: the lot is yours. Nobody in {village} can tell you to move along again.',
     'you have a lot of your own',
     'lot_asked', '{}', 10, 'ground-2', false, NULL),
    ('ground-2', 'Ground of Your Own', 2, 'Pull Up the Pegs',
     'Take down your tent, and pitch it on your own ground. Yours is the post with your name on it, south of the Inn.',
     'The same tent, the same hard ground. But this ground is yours.',
     'your tent stands on your own ground',
     'camp_on_lot', '{}', 10, NULL, false, NULL)
ON CONFLICT (id) DO NOTHING;

UPDATE public.story_mission SET next_mission_id = 'ground-1'
 WHERE id = 'signs-4' AND next_mission_id IS NULL;

COMMIT;
