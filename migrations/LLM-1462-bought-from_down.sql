BEGIN;

ALTER TABLE actor_inventory DROP COLUMN IF EXISTS bought_at;
ALTER TABLE actor_inventory DROP COLUMN IF EXISTS bought_from;

COMMIT;
