-- LLM-1067: the last twelve villagers in our own art.
--
-- Everyone else is already drawn on the salem_base rig (LLM-966). These twelve
-- still wore Mana Seed one-sheet sprites. Each gets a sprite row of their own,
-- dressed from the rig's pieces for who they are (the widow innkeeper in dark
-- wool, the old miller with a white beard, the crier in a red cape), and their
-- actor is pointed at it. Their old rows are left for the down migration;
-- LLM-971 removes them with the rest of the pack art.
--
-- What they put on for work (an apron) is not here: the client adds it in
-- working hours by the trade of their workplace (engine appearance.go).
--
-- actor is engine-owned, but deploy.sh runs stop -> migrate -> start. On a fresh
-- replay there are no such actors and the switch matches zero rows. Rerun-safe:
-- the insert sets a row that is already there, and only an actor still on the old
-- sprite is moved.

BEGIN;

INSERT INTO public.npc_sprite (id, name, sheet, frame_width, frame_height, pack_id, behaviors, render_scale, anchor_y, rig, layers)
VALUES
    ('10670f01-0000-4000-8000-000000000001', 'Grace Edwards', 'res://assets/characters/layers/body_curved.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 4}},
          {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 59}},
          {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 3}},
          {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 3}},
          {"sheet": "res://assets/characters/layers/cape_curved.png", "ramps": {"c3": 34}},
          {"sheet": "res://assets/characters/layers/hair_bound.png", "ramps": {"hair": 36}},
          {"sheet": "res://assets/characters/layers/hat_low.png", "ramps": {"c4": 59, "c3": 34}}
     ]'),
    ('10670f02-0000-4000-8000-000000000002', 'Hannah Boggs', 'res://assets/characters/layers/body_curved.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 2}},
          {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 37}},
          {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 3}},
          {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 3}},
          {"sheet": "res://assets/characters/layers/neckerchief_curved.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/coif.png", "ramps": {"c4": 25}}
     ]'),
    ('10670f03-0000-4000-8000-000000000003', 'Hope James', 'res://assets/characters/layers/body_curved.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 3}},
          {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 36}},
          {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 26}},
          {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 2}},
          {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 28}},
          {"sheet": "res://assets/characters/layers/apron_curved.png", "ramps": {"c4": 26}},
          {"sheet": "res://assets/characters/layers/coif.png", "ramps": {"c4": 26}}
     ]'),
    ('10670f04-0000-4000-8000-000000000004', 'Joseph Scott', 'res://assets/characters/layers/body.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 3}},
          {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 0}},
          {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 37}},
          {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 48}},
          {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 26}},
          {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 1}},
          {"sheet": "res://assets/characters/layers/beard.png", "ramps": {"hair": 58}},
          {"sheet": "res://assets/characters/layers/hair_balding.png", "ramps": {"hair": 58}}
     ]'),
    ('10670f05-0000-4000-8000-000000000005', 'Josiah Thorne', 'res://assets/characters/layers/body.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 2}},
          {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 0}},
          {"sheet": "res://assets/characters/layers/buckled_shoes.png", "ramps": {"c4": 59, "tool_metal": 1}},
          {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
          {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 14}},
          {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/hair_balding.png", "ramps": {"hair": 37}},
          {"sheet": "res://assets/characters/layers/spectacles.png", "ramps": {"tool_metal": 3}}
     ]'),
    ('10670f06-0000-4000-8000-000000000006', 'Prudence Ward', 'res://assets/characters/layers/body_curved.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 6}},
          {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 37}},
          {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 26}},
          {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 23}},
          {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 32}},
          {"sheet": "res://assets/characters/layers/neckerchief_curved.png", "ramps": {"c4": 24}},
          {"sheet": "res://assets/characters/layers/hair_bound.png", "ramps": {"hair": 37}}
     ]'),
    ('10670f07-0000-4000-8000-000000000007', 'Purity Fox', 'res://assets/characters/layers/body_curved.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 0}},
          {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 37}},
          {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 26}},
          {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 48}},
          {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 2}},
          {"sheet": "res://assets/characters/layers/coif.png", "ramps": {"c4": 25}}
     ]'),
    ('10670f08-0000-4000-8000-000000000008', 'Ruth Colby', 'res://assets/characters/layers/body_curved.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 1}},
          {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 37}},
          {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 14}},
          {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 1}},
          {"sheet": "res://assets/characters/layers/neckerchief_curved.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/hair_bound.png", "ramps": {"hair": 3}}
     ]'),
    ('10670f09-0000-4000-8000-000000000009', 'Sarah Warren', 'res://assets/characters/layers/body_curved.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 8}},
          {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 36}},
          {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 29}},
          {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 32}},
          {"sheet": "res://assets/characters/layers/hair_bob.png", "ramps": {"hair": 37}}
     ]'),
    ('10670f10-0000-4000-8000-000000000010', 'Solomon Colby', 'res://assets/characters/layers/body.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 1}},
          {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 28}},
          {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 37}},
          {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 22}},
          {"sheet": "res://assets/characters/layers/beard_short.png", "ramps": {"hair": 3}},
          {"sheet": "res://assets/characters/layers/hair_cropped.png", "ramps": {"hair": 3}}
     ]'),
    ('10670f11-0000-4000-8000-000000000011', 'Trinity Fox', 'res://assets/characters/layers/body_curved.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 0}},
          {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 36}},
          {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 22}},
          {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 22}},
          {"sheet": "res://assets/characters/layers/neckerchief_curved.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/hair_long_curved.png", "ramps": {"hair": 27}}
     ]'),
    ('10670f12-0000-4000-8000-000000000012', 'Zechariah Fox', 'res://assets/characters/layers/body.png',
     128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
     '[
          {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 5}},
          {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 2}},
          {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 37}},
          {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 32}},
          {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 26}},
          {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 3}},
          {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 36}},
          {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 36}},
          {"sheet": "res://assets/characters/layers/hat_soft.png", "ramps": {"c4": 37, "c3": 32}}
     ]')
ON CONFLICT (id) DO UPDATE SET sheet = EXCLUDED.sheet, layers = EXCLUDED.layers;

UPDATE public.actor a
   SET sprite_id = v.now
  FROM (VALUES
    ('019da72e-9300-791e-a3a9-2d460013a669'::uuid, 'b4e7c23a-348f-4293-84c5-ebcde87a9f94'::uuid, '10670f01-0000-4000-8000-000000000001'::uuid),
    ('70419d0c-3668-428c-8bd8-633993c3aa60'::uuid, '22222222-3333-4444-5555-666666666666'::uuid, '10670f02-0000-4000-8000-000000000002'::uuid),
    ('019da6a7-2306-7d57-8747-0a49581d0467'::uuid, 'b4e7c23a-348f-4293-84c5-ebcde87a9f94'::uuid, '10670f03-0000-4000-8000-000000000003'::uuid),
    ('019da6b7-a853-79fb-91eb-645e5d9915c1'::uuid, '3c795a66-e27d-450d-b027-6643feee3af6'::uuid, '10670f04-0000-4000-8000-000000000004'::uuid),
    ('019dcac2-e78a-715e-91b7-101f339b0891'::uuid, '81d97d76-ad50-4445-ab79-d17a36fc71d1'::uuid, '10670f05-0000-4000-8000-000000000005'::uuid),
    ('019dbcec-1149-7149-8a49-2cdb54680b86'::uuid, 'abe96ba2-a2cf-46cf-9fde-5fe10da7be31'::uuid, '10670f06-0000-4000-8000-000000000006'::uuid),
    ('019da739-6d4d-7f80-bd58-eef4d5f83a31'::uuid, '6b24bbc1-c9ef-4ec1-9296-7502d3a70cbe'::uuid, '10670f07-0000-4000-8000-000000000007'::uuid),
    ('019da6c5-209a-79eb-89a9-d154569ea579'::uuid, '9fa44b59-a490-4eeb-a358-9e840903bf90'::uuid, '10670f08-0000-4000-8000-000000000008'::uuid),
    ('019da6b4-57cb-714d-a35a-27457d37c938'::uuid, '6b24bbc1-c9ef-4ec1-9296-7502d3a70cbe'::uuid, '10670f09-0000-4000-8000-000000000009'::uuid),
    ('019da6c5-ee74-7206-9662-5795f9c0cd56'::uuid, 'fcf8239a-e33f-410a-ae78-3240f15e1ae8'::uuid, '10670f10-0000-4000-8000-000000000010'::uuid),
    ('019da738-b31f-72da-b4dd-dd0a382cfc07'::uuid, 'd701cdd6-e6f4-4902-87da-3690f98b32f8'::uuid, '10670f11-0000-4000-8000-000000000011'::uuid),
    ('019da73b-4820-7700-9a77-de8ef9123803'::uuid, '991045bf-4ee6-44eb-9e1d-5c20f8a61d56'::uuid, '10670f12-0000-4000-8000-000000000012'::uuid)
  ) AS v(id, was, now)
 WHERE a.id = v.id AND a.sprite_id = v.was;

COMMIT;
