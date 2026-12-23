-- LLM-1475: drop the 14 tables of the deleted BBS app, and its empty
-- schema "doors".
--
-- Salem started as a bulletin-board app (PHP/Symfony). The Go engine replaced
-- it, but its tables stayed in the database:
--
--   zchat_* (11 tables)   the BBS chat: rooms, messages, private messages,
--                         invites, presence, squelches, social actions, trivia
--   messenger_messages    the job queue of Symfony Messenger
--   "user"                BBS accounts (username, email, password hash). Login
--                         goes through llm-memory now; a player is an actor row
--                         with a login_username.
--   user_profile          BBS profiles (alias, gender, bio, ...)
--   schema doors          meant for the tables of BBS add-on programs ("doors");
--                         it has none
--
-- The last code that used "user" and user_profile was the admin screen of the
-- v1 engine, deleted in ZBBS-WORK-383.
--
-- Nothing in the repo needs them. The starter-village export (LLM-1489) looks
-- in "user" and user_profile for names, but only if they exist. The foreign
-- keys on these tables point only to each other, and no other table points to
-- one of them.
--
-- One statement drops them all, so the foreign keys between them do not force
-- an order. There is no CASCADE on purpose: if another table in the live
-- database has a foreign key into one of these, or a view reads one, the
-- migration must fail (the deploy's dry run then stops before the engine does),
-- not drop that object too. DROP SCHEMA is the same: it fails if the live
-- "doors" is not empty.
--
-- DROP TABLE takes ACCESS EXCLUSIVE locks. The deploy stops the engine first,
-- but another session could still hold a lock, so lock_timeout fails the
-- migration instead of hanging the deploy.
--
-- One-way door: the rows can be recovered only from a database backup.

BEGIN;

SET LOCAL lock_timeout = '10s';

DROP TABLE IF EXISTS
    public.messenger_messages,
    public."user",
    public.user_profile,
    public.zchat_action,
    public.zchat_invite,
    public.zchat_message,
    public.zchat_presence,
    public.zchat_private_message,
    public.zchat_room,
    public.zchat_squelch,
    public.zchat_trivia_game,
    public.zchat_trivia_player,
    public.zchat_trivia_question,
    public.zchat_trivia_team;

DROP SCHEMA IF EXISTS doors;

COMMIT;
