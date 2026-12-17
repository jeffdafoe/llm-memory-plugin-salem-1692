-- LLM-1373 down: drop change_notice. What is in it will not be told any more. Same
-- engine-stopped caveat as the up.

BEGIN;

DROP TABLE IF EXISTS public.change_notice;

COMMIT;
