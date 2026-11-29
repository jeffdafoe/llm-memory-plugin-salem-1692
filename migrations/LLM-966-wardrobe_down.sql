-- LLM-966-wardrobe down: puts every converted outfit row back on the Mana
-- Seed farmer base as it was, restores the goods' LLM-710 names, and gives
-- the distributor back its buy lines for the frilly skirt, frilly dress and
-- knee socks. The inventory fold is not undone: the frilly dresses and knee
-- socks it moved stay long dresses and stockings.

BEGIN;

UPDATE public.item_kind AS k
   SET display_label = v.label, display_label_singular = v.singular,
       display_label_plural = v.plural, description = v.descr
  FROM (VALUES
    ('vest',          'Vest',          'vest',               'vests',
     'A sleeveless wool vest, the stout layer of the working day.'),
    ('suspenders',    'Suspenders',    'pair of suspenders', 'pairs of suspenders',
     'Cloth straps over the shoulders to hold up breeches or a skirt.'),
    ('headscarf',     'Headscarf',     'headscarf',          'headscarves',
     'A square of cloth tied over the hair.'),
    ('scarf',         'Scarf',         'scarf',              'scarves',
     'A length of wool wound about the neck.'),
    ('mantle',        'Mantle',        'mantle',             'mantles',
     'A short cape worn over the shoulders.'),
    ('mantled_cloak', 'Mantled cloak', 'mantled cloak',      'mantled cloaks',
     'A heavy wool cloak with a shoulder mantle, long against the wind and the rain.'),
    ('long_dress',    'Long dress',    'long dress',         'long dresses',
     'A plain dress to the ankle.')
  ) AS v(name, label, singular, plural, descr)
 WHERE k.name = v.name;

-- The distributor's buy lines, as LLM-710 added them (resolved from the
-- distributor tag).
UPDATE public.actor_attribute aa
   SET params = jsonb_set(aa.params, '{restock}',
         COALESCE(aa.params->'restock', '[]'::jsonb) || (
           SELECT COALESCE(jsonb_agg(jsonb_build_object('item', g, 'source', 'buy', 'max', 2) ORDER BY g), '[]'::jsonb)
             FROM unnest(ARRAY['frilly_dress', 'frilly_skirt', 'knee_socks']) AS g
            WHERE NOT (COALESCE(aa.params->'restock', '[]'::jsonb) @> jsonb_build_array(jsonb_build_object('item', g)))))
 WHERE aa.slug = 'merchant'
   AND aa.actor_id::text IN (SELECT vo.owner_actor_id FROM public.village_object vo
                              WHERE 'distributor' = ANY(vo.tags) AND vo.owner_actor_id IS NOT NULL);

-- Abraham Warren (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 19}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"hair": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 3, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_boaterhat_00d.png"}
  ]'::jsonb
 WHERE id = '691f0c01-0000-4000-8000-000000000001' AND rig = 'salem_base';

-- Anne Walker
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirtboobs_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_longskirt_00a.png"},
    {"ramps": {"c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_mantleplain_00b.png"},
    {"ramps": {"hair": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_longbound_00.png"}
  ]'::jsonb
 WHERE id = 'ac6bf420-1855-5fc6-909e-19bf26e9e109' AND rig = 'salem_base';

-- Constable Gideon Marsh (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/00undr/fbas_00undr_cloakwithmantleplain_00b.png", "behind": true},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_cuffedboots_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_cloakwithmantleplain_00b.png"},
    {"ramps": {"hair": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 3, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb
 WHERE id = '809f0c01-0000-4000-8000-000000000001' AND rig = 'salem_base';

-- Constance Scott
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirtboobs_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_longskirt_00a.png"},
    {"ramps": {"c4": 27}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_mantleplain_00b.png"},
    {"ramps": {"hair": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bob1_00.png"}
  ]'::jsonb
 WHERE id = '8f422b91-9b0a-5078-8231-01fc98379090' AND rig = 'salem_base';

-- Elizabeth Ellis
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirtboobs_00a.png"},
    {"ramps": {"c3": 5}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_longdressboobs_00a.png"},
    {"ramps": {"c4": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_headscarf_00b_e.png"}
  ]'::jsonb
 WHERE id = 'b8d9a608-5a39-5c7a-b75d-31a8bb02bf18' AND rig = 'salem_base';

-- Ezekiel Crane
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 5}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 29}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"hair": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_flattop_00.png"}
  ]'::jsonb
 WHERE id = 'd54929e0-d2c7-55bd-b507-ee05caa515e7' AND rig = 'salem_base';

-- Jefferey
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 22}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"hair": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"}
  ]'::jsonb
 WHERE id = '963953d1-8ce6-514a-ac95-12c87c05a81a' AND rig = 'salem_base';

-- Lewis Walker
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 11}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 23}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 6}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 24}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"}
  ]'::jsonb
 WHERE id = 'ab11ce96-73b2-5b11-89e9-f7d32a4f4cd7' AND rig = 'salem_base';

-- Moses James
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 23}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 20}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 28}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_suspenders_00a.png"},
    {"ramps": {"hair": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bushy_00.png"},
    {"ramps": {"c3": 26, "c4": 29}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_strawhat_00d.png"}
  ]'::jsonb
 WHERE id = 'fa63bb9c-1b39-569f-9ee3-e5710743a88b' AND rig = 'salem_base';

-- Nathaniel Cole
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"hair": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 32, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_floppyhat_00d.png"}
  ]'::jsonb
 WHERE id = '792e31d5-885d-5d11-b498-2399556bb4a9' AND rig = 'salem_base';

-- Patience Walker
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirtboobs_00a.png"},
    {"ramps": {"c3": 28}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_longdressboobs_00a.png"},
    {"ramps": {"c4": 25}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 24}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_longbound_00.png"}
  ]'::jsonb
 WHERE id = 'c9d7363e-40c3-5b3c-84ce-e581ba8797b5' AND rig = 'salem_base';

-- Silence Walker
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 28}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_suspenders_00a.png"},
    {"ramps": {"hair": 27}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bushy_00.png"}
  ]'::jsonb
 WHERE id = '4257a681-3f1b-57f1-98b9-aa6b04d6951c' AND rig = 'salem_base';

-- Visitor factor (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/00undr/fbas_00undr_cloakwithmantleplain_00b.png", "behind": true},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_cuffedboots_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 41}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_cloakwithmantleplain_00b.png"},
    {"ramps": {"hair": 36}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 41, "c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000001' AND rig = 'salem_base';

-- Visitor messenger (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3, "c4": 22}, "sheet": "/tilesets/mana-seed/farmer/sheets/00undr/fbas_00undr_cloakplain_00d.png", "behind": true},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 20}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 3, "c4": 22}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_cloakplain_00d.png"},
    {"ramps": {"hair": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_flattop_00.png"},
    {"ramps": {"c3": 33, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000006' AND rig = 'salem_base';

-- Visitor musician (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 8}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_sockshigh_00a.png"},
    {"ramps": {"c3": 13}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 41}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 36}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 41}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 34}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_longwavy_00.png"},
    {"ramps": {"c3": 36, "c4": 8}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_floppyhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000007' AND rig = 'salem_base';

-- Visitor preacher (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_stockings_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_mantleplain_00b.png"},
    {"ramps": {"hair": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bushy_00.png"},
    {"ramps": {"c3": 3, "c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000008' AND rig = 'salem_base';

-- Visitor scholar (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 4}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_stockings_00a.png"},
    {"ramps": {"c3": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 42}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 8}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_mantleplain_00b.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/12face/fbas_12face_glasses_00a.png"},
    {"ramps": {"hair": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000009' AND rig = 'salem_base';

-- Visitor surgeon (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 5}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 42, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/00undr/fbas_00undr_cloakplain_00d.png", "behind": true},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_cuffedboots_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c3": 42, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_cloakplain_00d.png"},
    {"ramps": {"hair": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_flattop_00.png"},
    {"ramps": {"c3": 3, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_floppyhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000010' AND rig = 'salem_base';

-- Visitor trader blue (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_stockings_00a.png"},
    {"ramps": {"c3": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 13}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 8}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 31}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_longbound_00.png"},
    {"ramps": {"c3": 13, "c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_boaterhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000002' AND rig = 'salem_base';

-- Visitor trader green (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 7}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 17}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 12}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 29}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bushy_00.png"},
    {"ramps": {"c3": 16, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_floppyhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000003' AND rig = 'salem_base';

-- Visitor trader orange (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 31}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 31}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 41}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 39}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 36, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000005' AND rig = 'salem_base';

-- Visitor trader purple (farmer)
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 6}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_stockings_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 44}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 44}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 50}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 34}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_flattop_00.png"},
    {"ramps": {"c3": 44, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_boaterhat_00d.png"}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000004' AND rig = 'salem_base';

-- Wendy
UPDATE public.npc_sprite
   SET sheet = '/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png', frame_width = 64, frame_height = 64, pack_id = 'mana-seed-farmer',
       render_scale = 2, anchor_y = 0.9, rig = 'farmer_base',
       layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_frillydress_00a.png"},
    {"ramps": {"hair": 39}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bob2_00.png"}
  ]'::jsonb
 WHERE id = 'e874a43d-67ba-5bbd-9c3a-bf377ef18eba' AND rig = 'salem_base';


COMMIT;
