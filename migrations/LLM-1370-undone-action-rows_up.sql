-- LLM-1370: number the rows of agent_action_log, and keep in world_state the number the
-- saved world has seen, so that the engine can tell after a crash which rows are newer
-- than the save.
--
-- WHY. A row of agent_action_log is written at once, but purses and packs are saved at
-- the checkpoint. After a crash the village is back at the last save, and the rows since
-- then tell of payments that the purses no longer know. The engine marks them
-- result = 'undone' at its next start. Every reader that counts coins or tells a day
-- already takes result = 'ok' only.
--
-- durable_seq is given out on the world goroutine, so it has the order of the village's
-- own deeds. id has not: a row can wait in the write queue while a save is taken.
-- NULL on every existing row: nothing is known about it, and it is never marked.
-- durable_log_seq starts at 0: the first new row is newer than the last save, until the
-- next save.
--
-- ENGINE-OWNED TABLES. Apply with the engine STOPPED (stop -> migrate -> start, the
-- standard deploy order). Additive: the old binary ignores both columns.

BEGIN;

ALTER TABLE agent_action_log ADD COLUMN IF NOT EXISTS durable_seq bigint;
ALTER TABLE world_state ADD COLUMN IF NOT EXISTS durable_log_seq bigint NOT NULL DEFAULT 0;

-- The start looks up the rows after the save. The log is never trimmed, so it must not
-- be scanned for that. A marked row leaves the index, so a second start does not read it.
CREATE INDEX IF NOT EXISTS ix_agent_action_log_durable_seq
    ON agent_action_log (durable_seq) WHERE durable_seq IS NOT NULL AND result = 'ok';

ALTER TABLE agent_action_log DROP CONSTRAINT IF EXISTS agent_action_log_result_check;
ALTER TABLE agent_action_log ADD CONSTRAINT agent_action_log_result_check
    CHECK (result = ANY (ARRAY['ok'::text, 'rejected'::text, 'failed'::text, 'declined'::text, 'countered'::text, 'undone'::text]));

COMMIT;
