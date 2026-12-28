-- LLM-1611: how large its map is belongs to each village.
--
-- WHY. The size of the map was in the engine's code, the same for every village, and each
-- growth was a migration, which runs in every village. From now on the engine takes the
-- size from here, and the one who runs a village makes it bigger.
--
-- WHAT. village_terrain has width and height already. New is where the land lies:
-- corner_x and corner_y are its north-west tile, counted from world (0,0) as every saved
-- tile is (sim.VillageTile). -100 and -136 are the corner of every village up to now. They
-- stay the defaults, because a new install gets its land (starter.sql) without them. A
-- village that grows to the north or the west gets a smaller corner, and nothing else that
-- is saved changes.
--
-- FOR LATER MIGRATIONS OF THE LAND: do not expect a size. Read corner_x, corner_y, width
-- and height from the row. The tile (x, y), counted from world (0,0), is byte
-- (y - corner_y) * width + (x - corner_x) of data, and it can be missing.
--
-- An engine from before LLM-1611 does not know the columns and leaves them as they are. It
-- does not start on a village that has grown.
--
-- Safe to run twice.

BEGIN;

ALTER TABLE public.village_terrain ADD COLUMN IF NOT EXISTS corner_x integer NOT NULL DEFAULT -100;
ALTER TABLE public.village_terrain ADD COLUMN IF NOT EXISTS corner_y integer NOT NULL DEFAULT -136;
COMMENT ON COLUMN public.village_terrain.corner_x IS 'Village tile (counted from world (0,0)) of the north-west corner, the first byte of data (LLM-1611).';
COMMENT ON COLUMN public.village_terrain.corner_y IS 'Village tile (counted from world (0,0)) of the north-west corner, the first byte of data (LLM-1611).';

COMMIT;
