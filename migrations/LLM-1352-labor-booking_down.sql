-- LLM-1352 down: drop labor_contract.starts_at, and with it the booked jobs, which mean
-- nothing without it. Same engine-stopped caveat as the up.

BEGIN;

DELETE FROM labor_contract WHERE state = 'booked';
ALTER TABLE labor_contract DROP COLUMN IF EXISTS starts_at;

COMMIT;
