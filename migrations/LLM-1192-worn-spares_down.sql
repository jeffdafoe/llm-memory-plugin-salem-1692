BEGIN;

ALTER TABLE actor_inventory DROP COLUMN IF EXISTS worn_spares;

COMMIT;
