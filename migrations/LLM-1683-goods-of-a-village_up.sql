-- LLM-1683: a good can belong to a village.
--
-- Bread is bread in every village that a road leads to, because the game brings it. Two sorts of
-- goods are not the same everywhere: one that an owner has added to his own village, and one that
-- each village has its own of, such as a map.
--
--   of_village      this village has its own one of it. item/set writes it for a kind that it
--                   makes, a migration for one that each village has. A kind that comes with the
--                   game is shared: false, as is every kind that is there today.
--   origin          a good of another village that somebody has brought: the id of that village,
--   origin_key      and what the good is called in the catalog there. The two together say which
--                   good it is. `name` is only our own short name for it (eel_pie~3f9a1c20b7d4),
--                   and nothing may be read out of it.
--   origin_village  the name of that village. The labels here are without it, and the engine
--                   adds it: "Eel pie of Beverly".
--   told_by         the village that has described it to us, which can be a third one. One
--                   village can make us learn so many goods and no more, and this is what counts.
--
-- An engine from before this ignores the columns, and has a learned good as one of its own.

BEGIN;

ALTER TABLE public.item_kind
    ADD COLUMN IF NOT EXISTS of_village     boolean     NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS origin         uuid,
    ADD COLUMN IF NOT EXISTS origin_key     varchar(32),
    ADD COLUMN IF NOT EXISTS origin_village varchar(40),
    ADD COLUMN IF NOT EXISTS told_by        uuid;

ALTER TABLE public.item_kind DROP CONSTRAINT IF EXISTS item_kind_origin_whole;
ALTER TABLE public.item_kind ADD CONSTRAINT item_kind_origin_whole
    CHECK (num_nonnulls(origin, origin_key, origin_village, told_by) IN (0, 4) AND NOT (of_village AND origin IS NOT NULL));

CREATE UNIQUE INDEX IF NOT EXISTS item_kind_origin ON public.item_kind (origin, origin_key) WHERE origin IS NOT NULL;

COMMIT;
