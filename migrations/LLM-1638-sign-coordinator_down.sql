-- LLM-1638 down. The older engine takes every sign for one that counts. It refuses to join another
-- coordinator while there are signs, so take them away first when the village has changed it.

BEGIN;

ALTER TABLE IF EXISTS public.known_village DROP COLUMN IF EXISTS coordinator;

COMMIT;
