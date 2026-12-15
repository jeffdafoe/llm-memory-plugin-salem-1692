-- LLM-1327: a ruling given by the Magistrate in the Meeting House is remembered as
-- such. The texts about a ruling say who gave it: "the Magistrate" when he came to the
-- village, "the magistrates in Salem Town" when not. Without this column the engine
-- forgot it at a restart and went by the setting court_live alone.
--
-- Convergent: a rerun finds the column there. The default is right for every ruling that
-- is on record: the code of the live court reaches the village together with this
-- migration, so all of them were given in Salem Town.

BEGIN;

ALTER TABLE court_case ADD COLUMN IF NOT EXISTS in_person boolean NOT NULL DEFAULT false;

COMMIT;
