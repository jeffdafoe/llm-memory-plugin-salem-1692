-- LLM-1552: a player visits another village.
--
-- WHY. A guest who is a player has a login here ("jeff@salem", actor.login_username). When he
-- has made himself a new character at home, that one gets the login and the row of the old
-- one, who was here once, loses it. Both are in one save, and the rows are written one after
-- the other. So the login must be unique at the end of the save and not after each row.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order).

BEGIN;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_login_username_key;
ALTER TABLE public.actor ADD CONSTRAINT actor_login_username_key
    UNIQUE (login_username) DEFERRABLE INITIALLY DEFERRED;

COMMIT;
