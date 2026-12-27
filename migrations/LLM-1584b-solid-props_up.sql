-- LLM-1579: people walked through crates, lamp posts, torches, signs and woodpiles.
-- These kinds have been is_obstacle = false since they were made, so the walk grid
-- (buildWalkGrid) never stamped them. The up makes them solid, as LLM-1249 did for the
-- notice board. A villager and a player go round them now, and use them from beside:
-- every one of them has its standing place outside its own tiles.
--
-- Jeff, 2026-12-25: the berry and sage bushes stay walkable. So do crops, grass,
-- mushrooms, the ore pit, the fish and the gates.
--
-- THE GROUND UNDER FOUR KINDS is set to what the picture covers:
--   * All crates have the same 80x80 picture, which stands on the 28 px above its anchor.
--     Most of the placed ones have their anchor in the first pixels of a tile, so they are
--     drawn on the tile above it. Crate and Crate (Light) take that tile too. Crate (Dark)
--     had it already, and a second column that no picture reaches, which goes.
--   * Wood Pile (Large) is 50 px wide, and the placed one has its middle on the line between
--     two tiles: it takes the tile on its left too.
-- A footprint or a crate that is not as authored here is left alone.
--
-- ONE CRATE MOVES a tile east, to (59, 13): it stood right beside the stone path from the
-- Tavern up to the cider mill (LLM-1584). The tiles beside a solid thing cost a walker more,
-- and people would have left that path. On its new tile it leaves the path free.
--
-- THE NAME carries LLM-1584, not LLM-1579: migrations run by ticket number, and this must come
-- after LLM-1584-tavern-exterior. That one brings the crate to where this finds it, and it
-- stops when something solid stands on the road before the Tavern, as a torch does.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent: a
-- rerun ends in the same place. A kind or a crate that this database does not have takes no
-- part. An older engine reads the same columns, so it runs with this and needs no down.

BEGIN;

UPDATE asset
   SET is_obstacle = true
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
   SET footprint_left = v.to_left, footprint_right = 0, footprint_top = v.to_top
  FROM (VALUES ('7bf7022c-c354-4333-a607-bb42650d2666'::uuid, 0, 0, 0, 1),      -- Crate
               ('019e5f00-c401-7a10-9e00-000000690002', 0, 0, 0, 1),            -- Crate (Light)
               ('019e5f00-c401-7a10-9e00-000000690001', 1, 1, 0, 1),            -- Crate (Dark)
               ('74881601-00fd-4c07-898b-a9d3c155b4cc', 0, 0, 1, 0))            -- Wood Pile (Large)
       v (id, was_right, was_top, to_left, to_top)
 WHERE a.id = v.id
   AND (a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom) = (0, v.was_right, v.was_top, 0);

UPDATE village_object
   SET x = 1904
 WHERE id = '620d0bf0-006a-4099-b136-a10b49eb2cb6'
   AND asset_id = '019e5f00-c401-7a10-9e00-000000690001'
   AND x = 1876 AND y = 430;

COMMIT;
