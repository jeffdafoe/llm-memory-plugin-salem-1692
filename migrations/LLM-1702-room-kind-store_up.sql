-- LLM-1702: a room kind for a store room that is shut to guests.
--
-- It is neither `common` nor `private` (a paid lodger's) nor `staff` (the keeper's
-- alone); who may go in is the engine's rule (RoomKindStore, canEnterRoom), and speech
-- in it stays in it.
--
-- Only the enum value here: Postgres refuses to use an enum value in the transaction that
-- added it, and every migration file is one transaction. The Tavern's row is
-- LLM-1702b-tavern-store-room, which sorts after this file.

BEGIN;

ALTER TYPE public.room_kind ADD VALUE IF NOT EXISTS 'store';

COMMIT;
