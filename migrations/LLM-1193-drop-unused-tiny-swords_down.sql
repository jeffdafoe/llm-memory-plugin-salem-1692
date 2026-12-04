-- LLM-1193 down: bring back the 48 Tiny Swords assets, with the values the
-- live catalog had on 2026-12-04 (GET /api/village/assets). That list leaves out
-- is_obstacle, so every one comes back blocking its footprint; the columns not
-- named here take their defaults. The images must be put back too (private tiles
-- repo history, then the server's tilesets folder).

BEGIN;

INSERT INTO asset (id, name, category, anchor_x, anchor_y, layer, z_index,
                   footprint_left, footprint_right, footprint_top, footprint_bottom,
                   door_offset_x, door_offset_y, render_scale, pack_id, is_obstacle)
SELECT v.id::uuid, v.name, v.category, v.anchor_x, v.anchor_y, v.layer, v.z_index,
       v.fl, v.fr, v.ft, v.fb, v.door_x::integer, v.door_y::integer, v.render_scale, 'tiny-swords', true
  FROM (VALUES
    ('21ca1996-9612-4e65-99cf-83ce9842f293', 'Bush 1', 'bush', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('65f61fd4-e664-4a3d-b3d3-06e5c26a93a2', 'Bush 2', 'bush', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('a4e6e1f5-b893-40bc-ab0b-07e2dfc9735a', 'Bush 3', 'bush', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('87af5b15-036e-4bab-921f-f964a41e2177', 'Bush 4', 'bush', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('43107d7e-a7ec-4f93-b8b2-d41ff4d68799', 'Gold Resource', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('5f14ecfb-bfa8-43cd-8699-f21cda4eb80a', 'Gold Stone 1', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('8f968242-1dd0-48d9-97e1-9ee0c9b5e091', 'Gold Stone 2', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('61ddb73a-b554-4c5e-8362-354cd1ddd79f', 'Gold Stone 3', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('2923a099-cfdd-4d1a-afd8-2a835d8f688a', 'Gold Stone 4', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('437ebbfe-e853-45b2-b4ac-1be1131d6cf2', 'Gold Stone 5', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('655a7f84-a5f7-4f10-9140-2fafe11673a0', 'Gold Stone 6', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('6bee01b1-5d17-45b1-ba49-1399c0c142aa', 'Meat Resource', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('d8ab12c7-6e7a-4a40-be45-c056c2d01c2a', 'Tool 1', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('165938fc-4d3c-41fe-afcd-b6d799a508f9', 'Tool 2', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('4ef21d39-d146-4b1d-96d0-64259088f268', 'Tool 3', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('e9427c91-c902-4891-aab8-e31eb1670739', 'Tool 4', 'prop', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('77c99ecc-7b8f-4ff2-a2ed-2bf2e5bae27d', 'Rock 1', 'rock', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('e1fdd79c-0dd6-44ef-b4c1-c2cecb1c1743', 'Rock 2', 'rock', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('11627ead-5d04-4648-aad9-96d47c4e2d8a', 'Rock 3', 'rock', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('7da030bb-f37d-4e94-9adb-a0e15e522686', 'Rock 4', 'rock', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('7823820b-8986-4d60-b1e1-a19b0558c660', 'Black Archery Range', 'structure', 0.5, 0.9, 'objects', 10, 6, 5, 15, 0, NULL, NULL, 2),
    ('02d68f55-0ac6-486a-950b-80045cfd6917', 'Black Barracks', 'structure', 0.5, 0.9, 'objects', 10, 6, 5, 15, 0, NULL, NULL, 2),
    ('9864e1b7-c671-408e-a297-67b9e2747a34', 'Black Castle', 'structure', 0.5, 0.9, 'objects', 10, 10, 9, 15, 0, NULL, NULL, 2),
    ('73bf8847-fbc6-44bc-9bc0-c0782229d382', 'Black House (Small)', 'structure', 0.5, 0.9, 'objects', 10, 4, 3, 11, 0, NULL, NULL, 2),
    ('6df104f2-4ee7-4ac4-a288-8ddcc86b4213', 'Black House (Tiny)', 'structure', 0.5, 0.9, 'objects', 10, 4, 3, 11, 0, NULL, NULL, 2),
    ('1fa87f82-fc42-425c-8fbf-6630d05e4be6', 'Black Monastery', 'structure', 0.5, 0.9, 'objects', 10, 6, 5, 19, 0, NULL, NULL, 2),
    ('078ad5a9-e551-4793-8d75-c7d631e1abeb', 'Black Tower', 'structure', 0.5, 0.9, 'objects', 10, 4, 3, 15, 0, 0, 0, 2),
    ('af84fbe7-e8e9-439b-91bb-c27a9c3e4cf6', 'Blue Tower', 'structure', 0.5, 0.9, 'objects', 10, 4, 3, 15, 0, 0, 0, 2),
    ('65dc4756-3855-40ec-9ea2-ca1368ad75db', 'Red Archery Range', 'structure', 0.5, 0.9, 'objects', 10, 6, 5, 15, 0, NULL, NULL, 2),
    ('c73697c6-14fc-4b68-a333-5d2707485282', 'Red Barracks', 'structure', 0.5, 0.9, 'objects', 10, 6, 5, 15, 0, NULL, NULL, 2),
    ('fa476192-1418-46fd-97e3-515c740aaab3', 'Red Castle', 'structure', 0.5, 0.9, 'objects', 10, 10, 9, 15, 0, NULL, NULL, 2),
    ('88485324-1f28-4c8b-9523-4a73fa34c2f5', 'Red Tower', 'structure', 0.5, 0.9, 'objects', 10, 4, 3, 15, 0, 0, 0, 2),
    ('eff04501-58b5-4699-8dc1-6e7cc60e964f', 'Yellow Archery Range', 'structure', 0.5, 0.9, 'objects', 10, 6, 5, 15, 0, NULL, NULL, 2),
    ('b754d906-39cb-410d-af75-45bf3d1d3ebc', 'Yellow Barracks', 'structure', 0.5, 0.9, 'objects', 10, 6, 5, 15, 0, NULL, NULL, 2),
    ('3306d875-e383-4f9e-8758-a1fa3b288bc0', 'Yellow Castle', 'structure', 0.5, 0.9, 'objects', 10, 10, 9, 15, 0, NULL, NULL, 2),
    ('44ca120d-db8f-43de-9527-ba181b8fe96a', 'Yellow House (Medium)', 'structure', 0.5, 0.9, 'objects', 10, 4, 3, 5, 0, -3, -1, 2),
    ('98ea427b-319e-4ef9-8297-cba2804fd54f', 'Yellow House (Small)', 'structure', 0.5, 0.9, 'objects', 10, 3, 3, 8, 0, 0, -1, 2),
    ('7679cc80-f3c3-42da-9eb3-fe98c4929ebc', 'Yellow House (Tiny)', 'structure', 0.5, 0.9, 'objects', 10, 4, 3, 6, 0, 0, -7, 2),
    ('979fbce8-a7aa-4e12-81cf-89c4885e0e0a', 'Yellow Monastery', 'structure', 0.5, 0.9, 'objects', 10, 6, 5, 19, 0, NULL, NULL, 2),
    ('d73977b4-f8da-43cc-90df-15c2c2459f95', 'Stump 1', 'stumps-and-logs', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('2636213a-c620-4abe-bce8-2c151656186b', 'Stump 2', 'stumps-and-logs', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('21c31e10-4b94-432c-a4e9-011e4f39c4bd', 'Stump 3', 'stumps-and-logs', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('28cea586-6bc5-438b-a64f-5d3001be567c', 'Stump 4', 'stumps-and-logs', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('94c0ec4e-dbf9-414c-aa7d-79feb90bd03a', 'Wood Resource', 'stumps-and-logs', 0.5, 0.9, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('80c4131b-6eff-4dd2-8718-f9d22e8f038b', 'Water Rock 1', 'water-features', 0.5, 0.7, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('5614f430-d768-49dc-a405-ad52f8338155', 'Water Rock 2', 'water-features', 0.5, 0.7, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('a31396dd-e93c-4182-b948-674f7be49785', 'Water Rock 3', 'water-features', 0.5, 0.7, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2),
    ('0e6be259-3b36-499e-9b26-7389f3a145bc', 'Water Rock 4', 'water-features', 0.5, 0.7, 'objects', 10, 0, 0, 0, 0, NULL, NULL, 2)
       ) AS v(id, name, category, anchor_x, anchor_y, layer, z_index, fl, fr, ft, fb, door_x, door_y, render_scale)
 -- A database without the pack has no catalog to restore into.
 WHERE EXISTS (SELECT 1 FROM tileset_pack WHERE id = 'tiny-swords')
ON CONFLICT (id) DO NOTHING;

INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
SELECT v.asset_id::uuid, v.state, v.sheet, v.src_x, v.src_y, v.src_w, v.src_h, v.frame_count, v.frame_rate
  FROM (VALUES
    ('21ca1996-9612-4e65-99cf-83ce9842f293', 'default', '/tilesets/tiny-swords/decorations/bushes/bush-1.png', 0, 0, 128, 128, 8, 8),
    ('65f61fd4-e664-4a3d-b3d3-06e5c26a93a2', 'default', '/tilesets/tiny-swords/decorations/bushes/bush-2.png', 0, 0, 128, 128, 8, 8),
    ('a4e6e1f5-b893-40bc-ab0b-07e2dfc9735a', 'default', '/tilesets/tiny-swords/decorations/bushes/bush-3.png', 0, 0, 128, 128, 8, 8),
    ('87af5b15-036e-4bab-921f-f964a41e2177', 'default', '/tilesets/tiny-swords/decorations/bushes/bush-4.png', 0, 0, 128, 128, 8, 8),
    ('43107d7e-a7ec-4f93-b8b2-d41ff4d68799', 'default', '/tilesets/tiny-swords/resources/gold-resource/gold-resource.png', 0, 0, 128, 128, 1, 0),
    ('5f14ecfb-bfa8-43cd-8699-f21cda4eb80a', 'default', '/tilesets/tiny-swords/resources/gold-stones/gold-stone-1.png', 0, 0, 128, 128, 1, 0),
    ('8f968242-1dd0-48d9-97e1-9ee0c9b5e091', 'default', '/tilesets/tiny-swords/resources/gold-stones/gold-stone-2.png', 0, 0, 128, 128, 1, 0),
    ('61ddb73a-b554-4c5e-8362-354cd1ddd79f', 'default', '/tilesets/tiny-swords/resources/gold-stones/gold-stone-3.png', 0, 0, 128, 128, 1, 0),
    ('2923a099-cfdd-4d1a-afd8-2a835d8f688a', 'default', '/tilesets/tiny-swords/resources/gold-stones/gold-stone-4.png', 0, 0, 128, 128, 1, 0),
    ('437ebbfe-e853-45b2-b4ac-1be1131d6cf2', 'default', '/tilesets/tiny-swords/resources/gold-stones/gold-stone-5.png', 0, 0, 128, 128, 1, 0),
    ('655a7f84-a5f7-4f10-9140-2fafe11673a0', 'default', '/tilesets/tiny-swords/resources/gold-stones/gold-stone-6.png', 0, 0, 128, 128, 1, 0),
    ('6bee01b1-5d17-45b1-ba49-1399c0c142aa', 'default', '/tilesets/tiny-swords/resources/meat/meat-resource.png', 0, 0, 64, 64, 1, 0),
    ('d8ab12c7-6e7a-4a40-be45-c056c2d01c2a', 'default', '/tilesets/tiny-swords/resources/tools/tool-1.png', 0, 0, 64, 64, 1, 0),
    ('165938fc-4d3c-41fe-afcd-b6d799a508f9', 'default', '/tilesets/tiny-swords/resources/tools/tool-2.png', 0, 0, 64, 64, 1, 0),
    ('4ef21d39-d146-4b1d-96d0-64259088f268', 'default', '/tilesets/tiny-swords/resources/tools/tool-3.png', 0, 0, 64, 64, 1, 0),
    ('e9427c91-c902-4891-aab8-e31eb1670739', 'default', '/tilesets/tiny-swords/resources/tools/tool-4.png', 0, 0, 64, 64, 1, 0),
    ('77c99ecc-7b8f-4ff2-a2ed-2bf2e5bae27d', 'default', '/tilesets/tiny-swords/decorations/rocks/rock-1.png', 0, 0, 64, 64, 1, 0),
    ('e1fdd79c-0dd6-44ef-b4c1-c2cecb1c1743', 'default', '/tilesets/tiny-swords/decorations/rocks/rock-2.png', 0, 0, 64, 64, 1, 0),
    ('11627ead-5d04-4648-aad9-96d47c4e2d8a', 'default', '/tilesets/tiny-swords/decorations/rocks/rock-3.png', 0, 0, 64, 64, 1, 0),
    ('7da030bb-f37d-4e94-9adb-a0e15e522686', 'default', '/tilesets/tiny-swords/decorations/rocks/rock-4.png', 0, 0, 64, 64, 1, 0),
    ('7823820b-8986-4d60-b1e1-a19b0558c660', 'default', '/tilesets/tiny-swords/buildings/black/Archery.png', 0, 0, 192, 256, 1, 0),
    ('02d68f55-0ac6-486a-950b-80045cfd6917', 'default', '/tilesets/tiny-swords/buildings/black/Barracks.png', 0, 0, 192, 256, 1, 0),
    ('9864e1b7-c671-408e-a297-67b9e2747a34', 'default', '/tilesets/tiny-swords/buildings/black/Castle.png', 0, 0, 320, 256, 1, 0),
    ('73bf8847-fbc6-44bc-9bc0-c0782229d382', 'default', '/tilesets/tiny-swords/buildings/black/House1.png', 0, 0, 128, 192, 1, 0),
    ('6df104f2-4ee7-4ac4-a288-8ddcc86b4213', 'default', '/tilesets/tiny-swords/buildings/black/House3.png', 0, 0, 128, 192, 1, 0),
    ('1fa87f82-fc42-425c-8fbf-6630d05e4be6', 'default', '/tilesets/tiny-swords/buildings/black/Monastery.png', 0, 0, 192, 320, 1, 0),
    ('078ad5a9-e551-4793-8d75-c7d631e1abeb', 'default', '/tilesets/tiny-swords/buildings/black/Tower.png', 0, 0, 128, 256, 1, 0),
    ('af84fbe7-e8e9-439b-91bb-c27a9c3e4cf6', 'default', '/tilesets/tiny-swords/buildings/blue/Tower.png', 0, 0, 128, 256, 1, 0),
    ('65dc4756-3855-40ec-9ea2-ca1368ad75db', 'default', '/tilesets/tiny-swords/buildings/red/Archery.png', 0, 0, 192, 256, 1, 0),
    ('c73697c6-14fc-4b68-a333-5d2707485282', 'default', '/tilesets/tiny-swords/buildings/red/Barracks.png', 0, 0, 192, 256, 1, 0),
    ('fa476192-1418-46fd-97e3-515c740aaab3', 'default', '/tilesets/tiny-swords/buildings/red/Castle.png', 0, 0, 320, 256, 1, 0),
    ('88485324-1f28-4c8b-9523-4a73fa34c2f5', 'default', '/tilesets/tiny-swords/buildings/red/Tower.png', 0, 0, 128, 256, 1, 0),
    ('eff04501-58b5-4699-8dc1-6e7cc60e964f', 'default', '/tilesets/tiny-swords/buildings/yellow/Archery.png', 0, 0, 192, 256, 1, 0),
    ('b754d906-39cb-410d-af75-45bf3d1d3ebc', 'default', '/tilesets/tiny-swords/buildings/yellow/Barracks.png', 0, 0, 192, 256, 1, 0),
    ('3306d875-e383-4f9e-8758-a1fa3b288bc0', 'default', '/tilesets/tiny-swords/buildings/yellow/Castle.png', 0, 0, 320, 256, 1, 0),
    ('44ca120d-db8f-43de-9527-ba181b8fe96a', 'default', '/tilesets/tiny-swords/buildings/yellow/House2.png', 0, 0, 128, 192, 1, 0),
    ('98ea427b-319e-4ef9-8297-cba2804fd54f', 'default', '/tilesets/tiny-swords/buildings/yellow/House1.png', 0, 0, 128, 192, 1, 0),
    ('7679cc80-f3c3-42da-9eb3-fe98c4929ebc', 'default', '/tilesets/tiny-swords/buildings/yellow/House3.png', 0, 0, 128, 192, 1, 0),
    ('979fbce8-a7aa-4e12-81cf-89c4885e0e0a', 'default', '/tilesets/tiny-swords/buildings/yellow/Monastery.png', 0, 0, 192, 320, 1, 0),
    ('d73977b4-f8da-43cc-90df-15c2c2459f95', 'default', '/tilesets/tiny-swords/resources/trees/stump-1.png', 0, 0, 192, 256, 1, 0),
    ('2636213a-c620-4abe-bce8-2c151656186b', 'default', '/tilesets/tiny-swords/resources/trees/stump-2.png', 0, 0, 192, 256, 1, 0),
    ('21c31e10-4b94-432c-a4e9-011e4f39c4bd', 'default', '/tilesets/tiny-swords/resources/trees/stump-3.png', 0, 0, 192, 256, 1, 0),
    ('28cea586-6bc5-438b-a64f-5d3001be567c', 'default', '/tilesets/tiny-swords/resources/trees/stump-4.png', 0, 0, 192, 256, 1, 0),
    ('94c0ec4e-dbf9-414c-aa7d-79feb90bd03a', 'default', '/tilesets/tiny-swords/resources/wood-resource/wood-resource.png', 0, 0, 64, 64, 1, 0),
    ('80c4131b-6eff-4dd2-8718-f9d22e8f038b', 'default', '/tilesets/tiny-swords/decorations/water-rocks/water-rock-1.png', 0, 0, 64, 64, 16, 8),
    ('5614f430-d768-49dc-a405-ad52f8338155', 'default', '/tilesets/tiny-swords/decorations/water-rocks/water-rock-2.png', 0, 0, 64, 64, 16, 8),
    ('a31396dd-e93c-4182-b948-674f7be49785', 'default', '/tilesets/tiny-swords/decorations/water-rocks/water-rock-3.png', 0, 0, 64, 64, 16, 8),
    ('0e6be259-3b36-499e-9b26-7389f3a145bc', 'default', '/tilesets/tiny-swords/decorations/water-rocks/water-rock-4.png', 0, 0, 64, 64, 16, 8)
       ) AS v(asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
 WHERE v.asset_id::uuid IN (SELECT id FROM asset)
ON CONFLICT (asset_id, state) DO NOTHING;

COMMIT;
