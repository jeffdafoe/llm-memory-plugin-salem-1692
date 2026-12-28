-- LLM-1611 down: the engine has the size of the map in its code again.
--
-- That engine knows one size, so this refuses a village that has grown. Take the growth
-- back first, with the engine that made it.

BEGIN;

-- Nobody can make the village bigger between the check and the change.
LOCK TABLE public.village_terrain IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    -- To run this twice does nothing the second time.
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_schema = 'public' AND table_name = 'village_terrain' AND column_name = 'corner_x') THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM public.village_terrain
                WHERE (corner_x, corner_y, width, height) <> (-100, -136, 260, 204)) THEN
        RAISE EXCEPTION 'LLM-1611 down: this village has another size than 260 x 204, and the engine before LLM-1611 cannot run it. Take the growth back first.';
    END IF;
END $$;

ALTER TABLE public.village_terrain DROP COLUMN IF EXISTS corner_x;
ALTER TABLE public.village_terrain DROP COLUMN IF EXISTS corner_y;

COMMIT;
