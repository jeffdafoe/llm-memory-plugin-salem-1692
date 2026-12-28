-- LLM-1545 down: the signs lead nowhere again. The posts stay. Their names were made by the
-- engine out of the names of the villages, so they go too.

BEGIN;

DO $$
BEGIN
    -- To run this twice does nothing the second time.
    IF EXISTS (SELECT 1 FROM information_schema.columns
                WHERE table_schema = 'public' AND table_name = 'village_object' AND column_name = 'leads_to') THEN
        UPDATE public.village_object SET display_name = '' WHERE leads_to <> '{}'::uuid[];
    END IF;
END $$;

ALTER TABLE public.village_object DROP CONSTRAINT IF EXISTS village_object_leads_to_no_nulls;
ALTER TABLE public.village_object DROP COLUMN IF EXISTS leads_to;
DROP TABLE IF EXISTS public.known_village;

COMMIT;
