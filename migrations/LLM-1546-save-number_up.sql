-- LLM-1546: number the saves of the village.
--
-- WHY. A village that was restored from a backup has forgotten its last hours: a journey
-- that began, a guest who came home. The other village still knows, and one person could be
-- in both. The engine sends this number to the coordinator, and a lower one than before
-- means that the village went back in time. Its roads stay shut then until every guest whom
-- it had sent out must be out of the other village.
--
-- save_number goes up by one with each save and is written with it. So a backup has the
-- number of the village that is in it. The sequence actor_snapshot_gen_seq goes up with each
-- save too, but it is not part of a transaction: a backup that is made during a save can have
-- the number of that save and the village from before it.
--
-- ENGINE-OWNED. Additive: an older engine ignores the column and leaves the number as it is.

BEGIN;

ALTER TABLE public.world_state ADD COLUMN IF NOT EXISTS save_number bigint NOT NULL DEFAULT 0;

COMMIT;
