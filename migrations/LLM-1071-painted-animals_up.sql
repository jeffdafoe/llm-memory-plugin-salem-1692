-- LLM-1071: the village's animals in our own hand-drawn art.
--
-- The eleven animals placed in the village (four cattle, four ducks, a hen, a
-- rooster and the sheep) drew Mana Seed and Tiny Swords sheets. They now draw
-- sheets painted for the game (tools/char-art/animalpack.py), packed into the
-- client under res://assets/animals/, at twice the old detail: one sheet pixel
-- is one world pixel, so render_scale 1. The sprites keep their ids, names and
-- behaviours, so nothing placed changes but its look.
--
-- The values are animals.json's, written beside the sheets by that script: the
-- frame size, the feet's line (anchor_y) and each row's frames and speed. The
-- other livestock colours, which nothing in the village wears, are left as
-- they are; LLM-971 removes them with the rest of the pack art.
--
-- ENGINE-OWNED data (the sprite catalog), read at boot; deploy.sh runs stop ->
-- migrate -> start. Convergent: a rerun ends in the same place. A database
-- without these sprites takes no part.

BEGIN;

UPDATE public.npc_sprite s
   SET sheet = v.sheet, frame_width = v.fw, frame_height = v.fh, pack_id = v.pack, render_scale = v.scale, anchor_y = v.anchor
  FROM (VALUES
    ('639d0c01-0000-4000-8000-000000000001'::uuid, 'res://assets/animals/cow_white.png', 112, 72, NULL::varchar, 1::double precision, 0.95833::double precision),  -- Cow (white)
    ('639d0c04-0000-4000-8000-000000000004'::uuid, 'res://assets/animals/cow_grey.png', 112, 72, NULL::varchar, 1::double precision, 0.95833::double precision),  -- Cow (grey)
    ('639d0c07-0000-4000-8000-000000000007'::uuid, 'res://assets/animals/cow_golden.png', 112, 72, NULL::varchar, 1::double precision, 0.95833::double precision),  -- Heifer (golden)
    ('639d0c08-0000-4000-8000-000000000008'::uuid, 'res://assets/animals/cow_russet.png', 112, 72, NULL::varchar, 1::double precision, 0.95833::double precision),  -- Heifer (russet)
    ('579d0c01-0000-4000-8000-000000000001'::uuid, 'res://assets/animals/duck_mallard.png', 48, 40, NULL::varchar, 1::double precision, 0.925::double precision),  -- Duck (mallard)
    ('579d0c02-0000-4000-8000-000000000002'::uuid, 'res://assets/animals/duck_brown.png', 48, 40, NULL::varchar, 1::double precision, 0.925::double precision),  -- Duck (brown pied)
    ('579d0c05-0000-4000-8000-000000000005'::uuid, 'res://assets/animals/duck_silver.png', 48, 40, NULL::varchar, 1::double precision, 0.925::double precision),  -- Duck (silver)
    ('579d0c06-0000-4000-8000-000000000006'::uuid, 'res://assets/animals/duck_yellow.png', 48, 40, NULL::varchar, 1::double precision, 0.925::double precision),  -- Duck (yellow)
    ('641c0003-0000-4000-8000-000000000003'::uuid, 'res://assets/animals/hen.png', 56, 48, NULL::varchar, 1::double precision, 0.9375::double precision),  -- Hen (cream)
    ('641c0006-0000-4000-8000-000000000006'::uuid, 'res://assets/animals/rooster.png', 56, 48, NULL::varchar, 1::double precision, 0.9375::double precision),  -- Rooster (speckled)
    ('689d0c01-0000-4000-8000-000000000001'::uuid, 'res://assets/animals/sheep.png', 80, 60, NULL::varchar, 1::double precision, 0.95::double precision)  -- Sheep
  ) AS v(id, sheet, fw, fh, pack, scale, anchor)
 WHERE s.id = v.id;

DELETE FROM public.npc_sprite_animation WHERE sprite_id IN (
    '639d0c01-0000-4000-8000-000000000001',
    '639d0c04-0000-4000-8000-000000000004',
    '639d0c07-0000-4000-8000-000000000007',
    '639d0c08-0000-4000-8000-000000000008',
    '579d0c01-0000-4000-8000-000000000001',
    '579d0c02-0000-4000-8000-000000000002',
    '579d0c05-0000-4000-8000-000000000005',
    '579d0c06-0000-4000-8000-000000000006',
    '641c0003-0000-4000-8000-000000000003',
    '641c0006-0000-4000-8000-000000000006',
    '689d0c01-0000-4000-8000-000000000001'
);

-- Cow (white), Cow (grey), Heifer (golden), Heifer (russet)
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'walk', 0, 8, 8.0),
    ('north', 'walk', 1, 8, 8.0),
    ('east', 'walk', 2, 8, 8.0),
    ('west', 'walk', 3, 8, 8.0),
    ('south', 'idle', 4, 5, 3.03),
    ('north', 'idle', 5, 5, 3.03),
    ('east', 'idle', 6, 5, 3.03),
    ('west', 'idle', 7, 5, 3.03)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('639d0c01-0000-4000-8000-000000000001', '639d0c04-0000-4000-8000-000000000004', '639d0c07-0000-4000-8000-000000000007', '639d0c08-0000-4000-8000-000000000008');

-- Duck (mallard), Duck (brown pied), Duck (silver), Duck (yellow)
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'walk', 0, 6, 7.14),
    ('north', 'walk', 1, 6, 7.14),
    ('east', 'walk', 2, 6, 7.14),
    ('west', 'walk', 3, 6, 7.14),
    ('south', 'idle', 4, 1, 1.0),
    ('north', 'idle', 5, 1, 1.0),
    ('east', 'idle', 6, 1, 1.0),
    ('west', 'idle', 7, 1, 1.0),
    ('south', 'swim', 8, 4, 2.38),
    ('north', 'swim', 9, 4, 2.38),
    ('east', 'swim', 10, 4, 2.38),
    ('west', 'swim', 11, 4, 2.38)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('579d0c01-0000-4000-8000-000000000001', '579d0c02-0000-4000-8000-000000000002', '579d0c05-0000-4000-8000-000000000005', '579d0c06-0000-4000-8000-000000000006');

-- Hen (cream), Rooster (speckled)
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'walk', 0, 6, 7.14),
    ('north', 'walk', 1, 6, 7.14),
    ('east', 'walk', 2, 6, 7.14),
    ('west', 'walk', 3, 6, 7.14),
    ('south', 'idle', 4, 3, 2.59),
    ('north', 'idle', 5, 3, 2.59),
    ('east', 'idle', 6, 6, 4.11),
    ('west', 'idle', 7, 6, 4.11)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('641c0003-0000-4000-8000-000000000003', '641c0006-0000-4000-8000-000000000006');

-- Sheep
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'walk', 0, 6, 7.14),
    ('north', 'walk', 1, 6, 7.14),
    ('east', 'walk', 2, 6, 7.14),
    ('west', 'walk', 3, 6, 7.14),
    ('south', 'idle', 4, 5, 2.86),
    ('north', 'idle', 5, 5, 2.86),
    ('east', 'idle', 6, 5, 2.86),
    ('west', 'idle', 7, 5, 2.86)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('689d0c01-0000-4000-8000-000000000001');

COMMIT;
