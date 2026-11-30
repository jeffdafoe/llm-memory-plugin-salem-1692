-- LLM-1016 down: drop actor.estate_rate_paid_coins / _by / _at. Same
-- engine-stopped caveat as the up.

BEGIN;

ALTER TABLE actor DROP COLUMN IF EXISTS estate_rate_paid_at;
ALTER TABLE actor DROP COLUMN IF EXISTS estate_rate_paid_by;
ALTER TABLE actor DROP COLUMN IF EXISTS estate_rate_paid_coins;

COMMIT;
