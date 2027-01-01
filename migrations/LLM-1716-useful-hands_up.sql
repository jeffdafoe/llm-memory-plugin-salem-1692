-- LLM-1716: story chapter 2, "Useful Hands", between "Arrival" and "Signs".
--
-- Five beats of 10 Standing, so that "Signs" now ends at 150, Inhabitant:
--   useful-1  keep one night watch to its end, in the hut by the corn
--   useful-2  mend something for the town
--   useful-3  feed a cow
--   useful-4  leave a note on a door
--   useful-5  go and look at the house lots
-- The first and the last have their fixed places. The three between go by the hour (LLM-1537):
-- sage and parchment are sold by day.
--
-- Five trigger kinds join the CHECK list (engine/sim/story.go). Two new places in the texts are
-- filled by the engine: {broken}, what is broken and where, and {hut_owner}, whose hut it is
-- (story_useful_hands.go).
--
-- "Arrival" now leads here, and this leads to "Signs". A player who has finished "Arrival" gets
-- the first beat at the next load, also one who is in "Signs" already.
--
-- Rerun-safe: the rows insert ON CONFLICT DO NOTHING. ENGINE-OWNED reference data, read at boot;
-- deploy.sh runs stop -> migrate -> start.

BEGIN;

ALTER TABLE public.story_mission DROP CONSTRAINT IF EXISTS story_mission_trigger_kind_check;
ALTER TABLE public.story_mission ADD CONSTRAINT story_mission_trigger_kind_check CHECK (trigger_kind IN
    ('camp_pitched', 'camp_fire_lit', 'slept_at_home', 'meal_at', 'spoke_with_villager',
     'omen_witnessed', 'item_acquired', 'ward_placed',
     'watch_kept', 'thing_mended', 'animal_fed', 'note_left', 'lots_visited'));

INSERT INTO public.story_mission
    (id, chapter, seq, title, offer_text, done_text, trigger_kind, trigger_args, standing_reward, next_mission_id, is_start, part_of_day)
VALUES
    ('useful-1', 'Useful Hands', 1, 'The Watch Hut',
     '{hut_owner} has put up a hut beside the corn, and has nobody to sit in it. Climb up and keep one watch to its end.',
     'You climb down stiff and cold. The corn is where it was, or most of it. The lantern still burns. You do not remember filling it.',
     'watch_kept', '{}', 10, 'useful-2', false, NULL),
    ('useful-2', 'Useful Hands', 2, 'A Rail Down',
     'Something is always broken here: a rail, a crate, a sign. Find one and put it right. The town pays for it. {broken}',
     'It holds. Coins from the town chest, and somebody saw you do it.',
     'thing_mended', '{}', 10, 'useful-5', false, 'evening'),
    ('useful-3', 'Useful Hands', 3, 'Good Terms with a Cow',
     'The cows know everybody''s business, and they take sides. Buy a little sage and feed it to one of them.',
     'She chews, and looks at you for a long time. You believe that went well.',
     'animal_fed', '{}', 10, 'useful-5', false, 'day'),
    ('useful-4', 'Useful Hands', 4, 'Paper on the Door',
     'Somebody is never at home when you knock. Buy parchment, a quill and ink, and leave a note on the door.',
     'The note hangs on the door. You wonder who will read it first.',
     'note_left', '{}', 10, 'useful-5', false, 'day'),
    ('useful-5', 'Useful Hands', 5, 'A Stake in the Ground',
     'South of the Inn the town has marked out four lots, and nobody has built on one. Go and look at the stakes.',
     'One of the posts has a mark on it that was not there yesterday. It is the first letter of your name.',
     'lots_visited', '{}', 10, 'signs-1', false, NULL)
ON CONFLICT (id) DO NOTHING;

UPDATE public.story_mission SET next_mission_id = 'useful-1'
 WHERE id LIKE 'arrival-%' AND next_mission_id = 'signs-1';

COMMIT;
