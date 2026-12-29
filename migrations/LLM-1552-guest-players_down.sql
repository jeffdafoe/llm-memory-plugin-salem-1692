-- LLM-1552 down. Same engine-stopped caveat as the up.
--
-- An older engine can bring no player home, and thinks that a guest who is a player lives
-- here. So this stops while a player of ours is in another village, and while one from there
-- is here or held. Send them home first. The guests who have left lose their logins.

BEGIN;

DO $$
DECLARE
    who text;
BEGIN
    SELECT string_agg(a.display_name, ', ' ORDER BY a.display_name) INTO who
      FROM public.actor a
     WHERE a.login_username IS NOT NULL
       AND (a.presence = 'away' OR (a.guest_trip IS NOT NULL AND a.presence IN ('here', 'held')));
    IF who IS NOT NULL THEN
        RAISE EXCEPTION 'players between two villages: %. Send everybody home first', who;
    END IF;
END $$;

UPDATE public.actor SET login_username = NULL WHERE guest_trip IS NOT NULL;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_login_username_key;
ALTER TABLE public.actor ADD CONSTRAINT actor_login_username_key UNIQUE (login_username);

COMMIT;
