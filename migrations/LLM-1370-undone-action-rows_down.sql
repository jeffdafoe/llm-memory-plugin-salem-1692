-- LLM-1370 down: drop the row numbers. Same engine-stopped caveat as the up.
-- An undone row becomes 'failed', which the readers skip as well.

BEGIN;

UPDATE agent_action_log SET result = 'failed' WHERE result = 'undone';

ALTER TABLE agent_action_log DROP CONSTRAINT IF EXISTS agent_action_log_result_check;
ALTER TABLE agent_action_log ADD CONSTRAINT agent_action_log_result_check
    CHECK (result = ANY (ARRAY['ok'::text, 'rejected'::text, 'failed'::text, 'declined'::text, 'countered'::text]));

DROP INDEX IF EXISTS ix_agent_action_log_durable_seq;
ALTER TABLE world_state DROP COLUMN IF EXISTS durable_log_seq;
ALTER TABLE agent_action_log DROP COLUMN IF EXISTS durable_seq;

COMMIT;
