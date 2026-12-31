-- LLM-1694 down: the wells' thirst rows and defaults get their dwell back, -1 every
-- 2 minutes. The dwell credits that the up deleted are not restored: the next drink
-- makes a new one. Apply with the engine STOPPED.

BEGIN;

UPDATE object_refresh r
   SET dwell_amount         = -1,
       dwell_period_minutes = 2
  FROM village_object vo
 WHERE vo.id = r.object_id
   AND 'well' = ANY (vo.tags)
   AND r.attribute = 'thirst';

UPDATE asset_refresh_default
   SET dwell_amount         = -1,
       dwell_period_minutes = 2
 WHERE asset_id IN ('afc2110d-e882-461b-91c5-abb363a76476', '64b37a3f-8b77-4083-bee9-37fe197b8270')
   AND attribute = 'thirst';

COMMIT;
