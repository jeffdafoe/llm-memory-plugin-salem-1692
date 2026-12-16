-- Revert LLM-1319. Manual rollback only (the runner never applies _down.sql). The requests
-- that were mailed are still in the mail of `home`; one that was not is lost.
BEGIN;

DROP TABLE IF EXISTS public.court_visibility_request;

COMMIT;
