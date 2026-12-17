-- LLM-1370 down: drop the row numbers. Same engine-stopped caveat as the up.
-- An undone row becomes 'failed', which the readers skip as well.

BEGIN;

-- After a crash no start has marked the rows yet, and without the numbers none can. So
-- mark them here, with the rule of markUndoneActionsSQL (repo/pg/undone_actions.go).
UPDATE agent_action_log al
   SET result = 'failed'
 WHERE al.durable_seq > (SELECT durable_log_seq FROM world_state WHERE id = 1)
   AND al.result = 'ok'
   AND NOT EXISTS (
       SELECT 1 FROM court_case c
        WHERE (al.action_type IN ('ruled', 'brought_case') AND c.id = al.payload->>'case_id')
           OR (al.action_type = 'paid' AND c.id = al.payload->>'court_case_id')
   );

UPDATE agent_action_log SET result = 'failed' WHERE result = 'undone';

ALTER TABLE agent_action_log DROP CONSTRAINT IF EXISTS agent_action_log_result_check;
ALTER TABLE agent_action_log ADD CONSTRAINT agent_action_log_result_check
    CHECK (result = ANY (ARRAY['ok'::text, 'rejected'::text, 'failed'::text, 'declined'::text, 'countered'::text]));

DROP INDEX IF EXISTS ix_agent_action_log_durable_seq;
ALTER TABLE world_state DROP COLUMN IF EXISTS durable_log_seq;
ALTER TABLE agent_action_log DROP COLUMN IF EXISTS durable_seq;

COMMIT;
