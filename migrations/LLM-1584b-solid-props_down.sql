-- LLM-1579 down: the authored values from before the up. People walk through these kinds
-- again, the four footprints are as they were, and the crate stands beside the stone path.
-- A footprint or a crate that is not where the up puts it is left alone. The up keeps no
-- record: all 15 kinds were walkable and all four footprints as authored when it was made.

BEGIN;

UPDATE asset
   SET is_obstacle = false
 WHERE id IN ('7bf7022c-c354-4333-a607-bb42650d2666',    -- Crate
              '019e5f00-c401-7a10-9e00-000000690001',    -- Crate (Dark)
              '019e5f00-c401-7a10-9e00-000000690002',    -- Crate (Light)
              '4ffca19a-2b3e-4ed3-844f-41d25f15a3c6',    -- Torch
              '734bb07d-001f-4cd7-8514-9d72113cd8b7',    -- Lamp Post
              '3741d509-61b5-4823-926a-da4add56fc15',    -- Lamp Post 2
              'dbc93a7b-ff3d-42e6-b4e1-d6e36ca7a4fd',    -- Lamp Post (Sign)
              '74881601-00fd-4c07-898b-a9d3c155b4cc',    -- Wood Pile (Large)
              '57229387-1773-4bf8-89f0-3dc0b090ed4d',    -- Wood Shelter
              'fa2c2ff1-8527-4cee-9a0f-28406c37b3a0',    -- Bloomery Woodpile
              '796d76b4-9a3b-4541-9852-98d389c1906a',    -- Wood Sign Post
              'a1f9f3e6-d790-48f9-a169-4c26186e113c',    -- Sign Board
              '6c3fe5e1-bd95-4080-9735-7f90cad36199',    -- Millstone
              '019e5f00-c401-7a10-9e00-000000798003',    -- Camp Stool
              '019e5f00-c401-7a10-9e00-000000798004');   -- Camp Woodpile

UPDATE asset a
   SET footprint_left = 0, footprint_right = v.was_right, footprint_top = v.was_top
  FROM (VALUES ('7bf7022c-c354-4333-a607-bb42650d2666'::uuid, 0, 0, 0, 1),      -- Crate
               ('019e5f00-c401-7a10-9e00-000000690002', 0, 0, 0, 1),            -- Crate (Light)
               ('019e5f00-c401-7a10-9e00-000000690001', 1, 1, 0, 1),            -- Crate (Dark)
               ('74881601-00fd-4c07-898b-a9d3c155b4cc', 0, 0, 1, 0))            -- Wood Pile (Large)
       v (id, was_right, was_top, to_left, to_top)
 WHERE a.id = v.id
   AND (a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom) = (v.to_left, 0, v.to_top, 0);

UPDATE village_object
   SET x = 1876
 WHERE id = '620d0bf0-006a-4099-b136-a10b49eb2cb6'
   AND asset_id = '019e5f00-c401-7a10-9e00-000000690001'
   AND x = 1904 AND y = 430;

COMMIT;
