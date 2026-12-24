-- LLM-1572 down: every category is a top heading in the editor's list again.
-- Manual rollback only; the engine of LLM-1572 selects the column, so go back to
-- the engine before it, with the engine stopped.
--
-- Rerun-safe via IF EXISTS. The CHECK goes with the column.

BEGIN;

ALTER TABLE asset DROP COLUMN IF EXISTS category_group;

COMMIT;
