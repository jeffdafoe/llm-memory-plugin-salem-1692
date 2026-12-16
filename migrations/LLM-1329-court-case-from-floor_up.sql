-- LLM-1329: a case that the Magistrate opened for somebody on the open floor of his court.
--
-- After the last ruling of a court anybody in the room may bring him something, and he can
-- open a case for it. Who brought it is in filed_by_*, as for a case of the constable, and
-- the complaint is in the Magistrate's words. The engine has to know such a case after a
-- restart too: it waits for the next court, those it concerns read in their prompt that it
-- does, he is told that he opened it himself, and it does not count toward the two cases
-- that the constable may bring in a day.
--
-- Convergent: a rerun finds the column there. The default is right for every case on
-- record: nobody but the constable and an operator could bring one before this.

BEGIN;

ALTER TABLE court_case ADD COLUMN IF NOT EXISTS from_floor boolean NOT NULL DEFAULT false;

COMMIT;
