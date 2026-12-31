-- LLM-1683 down. The goods of other villages go out of the catalog. While somebody has one, or the
-- ledger names one, the foreign key stops this and nothing is changed: without the columns nobody
-- would know any more whose good it is. An engine from before the up runs with the columns too, so
-- a rollback of the engine does not need this.

BEGIN;

DELETE FROM public.item_kind WHERE origin IS NOT NULL;

DROP INDEX IF EXISTS public.item_kind_origin;
ALTER TABLE public.item_kind DROP CONSTRAINT IF EXISTS item_kind_origin_whole;
ALTER TABLE public.item_kind
    DROP COLUMN IF EXISTS of_village,
    DROP COLUMN IF EXISTS origin,
    DROP COLUMN IF EXISTS origin_key,
    DROP COLUMN IF EXISTS origin_village,
    DROP COLUMN IF EXISTS told_by;

COMMIT;
