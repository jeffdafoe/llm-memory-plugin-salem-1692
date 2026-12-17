-- LLM-1352: labor_contract.starts_at — when a job agreed for later begins.
--
-- WHY. Two villagers may agree on a job for the next opening of the employer's shop. Such
-- a contract has the new state 'booked' until then, and must outlast a restart in the
-- night with its start time. The state column has no CHECK (LLM-259), so the new value
-- needs no change to it.
--
-- NULL on every existing row: a job that began with the accept.
--
-- ENGINE-OWNED TABLE (labor_contract). Apply with the engine STOPPED (stop -> migrate ->
-- start, the standard deploy order). Additive: the old binary ignores the column, and it
-- drops a 'booked' row at load with a log line.

BEGIN;

ALTER TABLE labor_contract ADD COLUMN IF NOT EXISTS starts_at timestamp with time zone;

COMMIT;
