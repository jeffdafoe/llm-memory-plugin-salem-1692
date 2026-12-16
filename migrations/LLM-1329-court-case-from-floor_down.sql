-- LLM-1329 down: a case from the open floor is kept as an ordinary case. Convergent.

BEGIN;

ALTER TABLE court_case DROP COLUMN IF EXISTS from_floor;

COMMIT;
