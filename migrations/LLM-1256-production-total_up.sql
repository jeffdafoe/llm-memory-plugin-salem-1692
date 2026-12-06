-- LLM-1256: a production batch keeps its total work, so a viewer can tell how
-- far along it is.
--
-- The smithy window shapes its one piece over the whole batch (a bar at the
-- start, the finished item near the end). For that /pc/stall reports each
-- batch's progress, 1 - remaining/total, and the engine needs the batch's work
-- as it opened, after speed inputs (ProductionActivity.TotalSeconds).
--
-- WHAT this adds, on actor:
--   production_total_seconds — the in-flight cycle's work at its start, in
--     base-rate seconds; 0 with no cycle. A batch already running when this
--     lands keeps 0, which the engine reads as "total not known": that one
--     batch shows as just begun until it lands. Nothing else reads it.
--
-- ENGINE-OWNED table; deploy.sh runs stop -> migrate -> start.
--
-- Rerun-safe: ADD COLUMN IF NOT EXISTS.

BEGIN;

ALTER TABLE actor ADD COLUMN IF NOT EXISTS production_total_seconds bigint NOT NULL DEFAULT 0;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_name = 'actor' AND column_name = 'production_total_seconds') THEN
        RAISE EXCEPTION 'LLM-1256: actor.production_total_seconds missing after ALTER';
    END IF;
END $$;

COMMIT;
