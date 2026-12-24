-- LLM-1538: a production batch keeps what was taken for it, for the record that is
-- written when it is finished.
--
-- The materials leave the pack when the batch is begun, and the `produced` row in
-- agent_action_log is written when it is done, often an hour or more later and
-- possibly after an engine restart.
--
-- WHAT this adds, on actor:
--   production_inputs — [{"item": "flour", "qty": 2}, ...], the materials of the
--     batch in progress, the speed boosters too. [] = the batch needs none.
--     NULL = no batch, or not known: a batch already running when this lands has
--     no such data, and its record then says so.
--
-- ENGINE-OWNED table; deploy.sh runs stop -> migrate -> start.
--
-- Rerun-safe: ADD COLUMN IF NOT EXISTS.

BEGIN;

ALTER TABLE actor ADD COLUMN IF NOT EXISTS production_inputs jsonb;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_name = 'actor' AND column_name = 'production_inputs') THEN
        RAISE EXCEPTION 'LLM-1538: actor.production_inputs missing after ALTER';
    END IF;
END $$;

COMMIT;
