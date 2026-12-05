-- LLM-1201 down: a running meal forgets its food at a restart again.

BEGIN;

ALTER TABLE actor_dwell_credit DROP COLUMN IF EXISTS item_kind;

COMMIT;
