-- LLM-1327 down: the place of a ruling is not kept any more. The `ruled` rows in
-- agent_action_log still say it (in_person). Convergent.

BEGIN;

ALTER TABLE court_case DROP COLUMN IF EXISTS in_person;

COMMIT;
