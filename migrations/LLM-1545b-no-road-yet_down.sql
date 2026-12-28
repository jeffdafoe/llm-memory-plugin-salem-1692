-- LLM-1545 down, second part. Such a road is impassable again.

BEGIN;

ALTER TABLE IF EXISTS public.known_village DROP COLUMN IF EXISTS no_road;

COMMIT;
