-- LLM-1552b down. Same engine-stopped caveat as the up. Whoever visits needs a new door code.

BEGIN;

ALTER TABLE public.actor DROP COLUMN IF EXISTS guest_session;

COMMIT;
