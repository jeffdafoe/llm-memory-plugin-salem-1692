-- LLM-1658: drops the limits. Apply with the engine stopped, together with the older engine,
-- which has its own two for wood.

BEGIN;

ALTER TABLE public.item_kind DROP COLUMN IF EXISTS carry_max;

COMMIT;
