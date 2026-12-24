-- LLM-1536 down: drop wage_debt. What is owed in it can no longer be paid. Same
-- engine-stopped caveat as the up.

BEGIN;

ALTER TABLE public.court_case DROP COLUMN IF EXISTS settled_wages;
DROP TABLE IF EXISTS public.wage_debt;

COMMIT;
