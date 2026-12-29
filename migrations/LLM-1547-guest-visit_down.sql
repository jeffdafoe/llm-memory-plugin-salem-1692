-- LLM-1547 down. Same engine-stopped caveat as the up. The guests stay; what is lost is how
-- long each means to stay, the name of his shop, and how often he has been here.

BEGIN;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_guest_visit;
ALTER TABLE public.actor
    DROP COLUMN IF EXISTS guest_since,
    DROP COLUMN IF EXISTS guest_leaves_on,
    DROP COLUMN IF EXISTS guest_shop,
    DROP COLUMN IF EXISTS guest_visits;

COMMIT;
