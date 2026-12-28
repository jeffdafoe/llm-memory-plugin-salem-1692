-- LLM-1542: a person can be away from the village.
--
-- WHY. Each checkpoint deletes the actor rows that it did not write, and the foreign keys
-- then delete the memories, relationships and log lines of that person. So somebody who
-- is on a journey must keep his row, and the row must say that he is not here.
--
-- actor.presence:
--   here   in the village. Everybody, until somebody goes.
--   away   one of our own people on a journey. He comes back.
--   left   a guest from another village who has gone home. His row stays, so that the
--          people here remember him.
-- away_since is since when, and away_coins the purse he took. actor.coins and
-- actor_inventory are what he LEFT at home. The CHECK ties the three columns together:
-- the engine writes them from one record, so it can never break it.
--
-- actor_away_item is the pack he took, one row for each kind of good. worn is the wear
-- left on each worn one among them, and bought_from / bought_at are as in actor_inventory.
-- The checkpoint replaces the whole table each time; it is nearly always empty. item_kind
-- has the foreign key of actor_inventory, so a migration that renames a good renames it
-- here too.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order). An older engine does not know the columns and leaves them as they are:
-- it puts a person who is away into the village, without what he took, and the newer
-- engine finds him away again, also with an order or a job that he made meanwhile. So
-- bring everybody home before a rollback, or run the down.

BEGIN;

ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS presence varchar(8) NOT NULL DEFAULT 'here';
ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS away_since timestamptz;
ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS away_coins integer NOT NULL DEFAULT 0;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_presence_since;
ALTER TABLE public.actor ADD CONSTRAINT actor_presence_since CHECK (
       (presence = 'here' AND away_since IS NULL AND away_coins = 0)
    OR (presence IN ('away', 'left') AND away_since IS NOT NULL)
);

CREATE TABLE IF NOT EXISTS public.actor_away_item (
    actor_id    uuid        NOT NULL REFERENCES public.actor(id) ON DELETE CASCADE,
    item_kind   varchar(32) NOT NULL REFERENCES public.item_kind(name) ON UPDATE CASCADE,
    quantity    integer     NOT NULL,
    worn        integer[],
    bought_from text,
    bought_at   timestamptz,
    PRIMARY KEY (actor_id, item_kind)
);

COMMIT;
