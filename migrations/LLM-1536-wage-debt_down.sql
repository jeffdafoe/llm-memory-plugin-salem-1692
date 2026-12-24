-- LLM-1536 down: drop wage_debt. What is owed in it can no longer be paid. Same
-- engine-stopped caveat as the up.

BEGIN;

DROP TABLE IF EXISTS public.wage_debt;

COMMIT;
