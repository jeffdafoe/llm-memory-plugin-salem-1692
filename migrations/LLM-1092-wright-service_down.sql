-- LLM-1092 down: remove the repair service and the saved wright job window.
-- A wright mid-job loses the window, as every restart did before. Manual
-- rollback only; same engine-stopped caveat as the up.
--
-- Open business_repair orders in pay_ledger keep their item name; with the
-- catalog row gone they are unreadable, so close or delete them first.
--
-- Rerun-safe via IF EXISTS.

BEGIN;

UPDATE actor_attribute
   SET params = jsonb_set(
       params,
       '{restock}',
       COALESCE(
           (SELECT jsonb_agg(e)
              FROM jsonb_array_elements(
                   CASE WHEN jsonb_typeof(params->'restock') = 'array'
                        THEN params->'restock' ELSE '[]'::jsonb END) AS e
             WHERE e->>'item' IS DISTINCT FROM 'nail'),
           '[]'::jsonb
       )
   )
 WHERE actor_id = '019da6d4-24d2-7461-88b0-72b2b288bd5c'  -- Lewis Walker
   AND slug = 'worker';

DELETE FROM item_recipe WHERE output_item = 'business_repair';
DELETE FROM item_kind WHERE name = 'business_repair';

ALTER TABLE actor DROP COLUMN IF EXISTS wright_job_kind;
ALTER TABLE actor DROP COLUMN IF EXISTS wright_job_order_id;

COMMIT;
