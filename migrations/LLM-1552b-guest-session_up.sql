-- LLM-1552: the login of a player who visits from another village.
--
-- WHY. He gets in with a door code of his own village, and his browser has a cookie then.
-- guest_session is the SHA-256 of that cookie, and never the cookie itself. It is in the row
-- of the guest, so it ends with his visit, and an engine that is restarted in the middle of
-- one does not send him back for a new code. NULL for everybody else.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order). An older engine does not know the column and leaves it as it is.

BEGIN;

ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_session varchar(64);

COMMIT;
