-- LLM-1683b down. What is kept for people is lost, so this stops while there is anything.

BEGIN;

DO $$
BEGIN
    IF to_regclass('public.kept_good') IS NOT NULL AND EXISTS (SELECT 1 FROM public.kept_good) THEN
        RAISE EXCEPTION 'LLM-1683b down: goods are kept for somebody';
    END IF;
END $$;

DROP TABLE IF EXISTS public.kept_good;

COMMIT;
