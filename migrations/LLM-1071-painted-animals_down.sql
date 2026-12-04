-- LLM-1071 down: the animals back on the pack sheets they drew before.

BEGIN;

UPDATE public.npc_sprite s
   SET sheet = v.sheet, frame_width = v.fw, frame_height = v.fh, pack_id = v.pack, render_scale = v.scale, anchor_y = v.anchor
  FROM (VALUES
    ('639d0c01-0000-4000-8000-000000000001'::uuid, '/tilesets/mana-seed/livestock/livestock-cattle-cow-a-v01.png', 64, 64, 'mana-seed-livestock'::varchar, 2::double precision, 0.71875::double precision),  -- Cow (white)
    ('639d0c04-0000-4000-8000-000000000004'::uuid, '/tilesets/mana-seed/livestock/livestock-cattle-cow-a-v06.png', 64, 64, 'mana-seed-livestock'::varchar, 2::double precision, 0.71875::double precision),  -- Cow (grey)
    ('639d0c07-0000-4000-8000-000000000007'::uuid, '/tilesets/mana-seed/livestock/livestock-cattle-heifer-a-v02.png', 64, 64, 'mana-seed-livestock'::varchar, 2::double precision, 0.71875::double precision),  -- Heifer (golden)
    ('639d0c08-0000-4000-8000-000000000008'::uuid, '/tilesets/mana-seed/livestock/livestock-cattle-heifer-a-v04.png', 64, 64, 'mana-seed-livestock'::varchar, 2::double precision, 0.71875::double precision),  -- Heifer (russet)
    ('579d0c01-0000-4000-8000-000000000001'::uuid, '/tilesets/mana-seed/livestock/livestock_duck_v01.png', 32, 32, 'mana-seed-livestock'::varchar, 1.4::double precision, 0.9::double precision),  -- Duck (mallard)
    ('579d0c02-0000-4000-8000-000000000002'::uuid, '/tilesets/mana-seed/livestock/livestock_duck_v02.png', 32, 32, 'mana-seed-livestock'::varchar, 1.4::double precision, 0.9::double precision),  -- Duck (brown pied)
    ('579d0c05-0000-4000-8000-000000000005'::uuid, '/tilesets/mana-seed/livestock/livestock_duck_v05.png', 32, 32, 'mana-seed-livestock'::varchar, 1.4::double precision, 0.9::double precision),  -- Duck (silver)
    ('579d0c06-0000-4000-8000-000000000006'::uuid, '/tilesets/mana-seed/livestock/livestock_duck_v06.png', 32, 32, 'mana-seed-livestock'::varchar, 1.4::double precision, 0.9::double precision),  -- Duck (yellow)
    ('641c0003-0000-4000-8000-000000000003'::uuid, '/tilesets/mana-seed/livestock/livestock-chicken-aba-v01.png', 64, 64, 'mana-seed-livestock'::varchar, 1.4::double precision, 0.703125::double precision),  -- Hen (cream)
    ('641c0006-0000-4000-8000-000000000006'::uuid, '/tilesets/mana-seed/livestock/livestock-chicken-bbb-v03.png', 64, 64, 'mana-seed-livestock'::varchar, 1.4::double precision, 0.703125::double precision),  -- Rooster (speckled)
    ('689d0c01-0000-4000-8000-000000000001'::uuid, '/tilesets/tiny-swords/livestock/sheep.png', 32, 32, 'tiny-swords'::varchar, 2::double precision, 0.65625::double precision)  -- Sheep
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
    ('south', 'walk', 0, 6, 7.0),
    ('north', 'walk', 1, 6, 7.0),
    ('east', 'walk', 2, 6, 7.0),
    ('west', 'walk', 3, 6, 7.0),
    ('south', 'idle', 4, 5, 3.0),
    ('north', 'idle', 5, 5, 3.0),
    ('east', 'idle', 6, 5, 3.0),
    ('west', 'idle', 7, 5, 3.0)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('639d0c01-0000-4000-8000-000000000001', '639d0c04-0000-4000-8000-000000000004', '639d0c07-0000-4000-8000-000000000007', '639d0c08-0000-4000-8000-000000000008');

-- Duck (mallard)
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'walk', 0, 6, 8.0),
    ('south', 'idle', 0, 1, 1.0),
    ('north', 'walk', 1, 6, 8.0),
    ('north', 'idle', 1, 1, 1.0),
    ('east', 'idle', 2, 1, 1.0),
    ('east', 'walk', 2, 6, 8.0),
    ('west', 'walk', 3, 6, 8.0),
    ('west', 'idle', 3, 1, 1.0),
    ('south', 'swim', 7, 1, 1.0),
    ('north', 'swim', 8, 1, 1.0),
    ('east', 'swim', 9, 1, 1.0),
    ('west', 'swim', 10, 1, 1.0)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('579d0c01-0000-4000-8000-000000000001');

-- Duck (brown pied)
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'idle', 0, 1, 1.0),
    ('south', 'walk', 0, 6, 8.0),
    ('north', 'idle', 1, 1, 1.0),
    ('north', 'walk', 1, 6, 8.0),
    ('east', 'idle', 2, 1, 1.0),
    ('east', 'walk', 2, 6, 8.0),
    ('west', 'walk', 3, 6, 8.0),
    ('west', 'idle', 3, 1, 1.0),
    ('south', 'swim', 7, 1, 1.0),
    ('north', 'swim', 8, 1, 1.0),
    ('east', 'swim', 9, 1, 1.0),
    ('west', 'swim', 10, 1, 1.0)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('579d0c02-0000-4000-8000-000000000002');

-- Duck (silver)
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'idle', 0, 1, 1.0),
    ('south', 'walk', 0, 6, 8.0),
    ('north', 'walk', 1, 6, 8.0),
    ('north', 'idle', 1, 1, 1.0),
    ('east', 'idle', 2, 1, 1.0),
    ('east', 'walk', 2, 6, 8.0),
    ('west', 'walk', 3, 6, 8.0),
    ('west', 'idle', 3, 1, 1.0),
    ('south', 'swim', 7, 1, 1.0),
    ('north', 'swim', 8, 1, 1.0),
    ('east', 'swim', 9, 1, 1.0),
    ('west', 'swim', 10, 1, 1.0)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('579d0c05-0000-4000-8000-000000000005');

-- Duck (yellow)
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'idle', 0, 1, 1.0),
    ('south', 'walk', 0, 6, 8.0),
    ('north', 'idle', 1, 1, 1.0),
    ('north', 'walk', 1, 6, 8.0),
    ('east', 'walk', 2, 6, 8.0),
    ('east', 'idle', 2, 1, 1.0),
    ('west', 'walk', 3, 6, 8.0),
    ('west', 'idle', 3, 1, 1.0),
    ('south', 'swim', 7, 1, 1.0),
    ('north', 'swim', 8, 1, 1.0),
    ('east', 'swim', 9, 1, 1.0),
    ('west', 'swim', 10, 1, 1.0)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('579d0c06-0000-4000-8000-000000000006');

-- Hen (cream), Rooster (speckled)
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'walk', 0, 6, 7.0),
    ('north', 'walk', 1, 6, 7.0),
    ('east', 'walk', 2, 6, 7.0),
    ('west', 'walk', 3, 6, 7.0),
    ('south', 'idle', 4, 3, 3.0),
    ('north', 'idle', 5, 3, 3.0),
    ('east', 'idle', 6, 3, 3.0),
    ('west', 'idle', 7, 3, 3.0)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('641c0003-0000-4000-8000-000000000003', '641c0006-0000-4000-8000-000000000006');

-- Sheep
INSERT INTO public.npc_sprite_animation (sprite_id, direction, animation, row_index, frame_count, frame_rate)
SELECT s.id, a.direction, a.animation, a.row_index, a.frame_count, a.frame_rate
  FROM public.npc_sprite s, (VALUES
    ('south', 'walk', 0, 4, 6.0),
    ('north', 'walk', 1, 4, 6.0),
    ('east', 'walk', 2, 4, 6.0),
    ('west', 'walk', 3, 4, 6.0),
    ('south', 'idle', 4, 12, 5.0),
    ('north', 'idle', 5, 12, 5.0),
    ('east', 'idle', 6, 12, 5.0),
    ('west', 'idle', 7, 12, 5.0)
  ) AS a(direction, animation, row_index, frame_count, frame_rate)
 WHERE s.id IN ('689d0c01-0000-4000-8000-000000000001');

COMMIT;
