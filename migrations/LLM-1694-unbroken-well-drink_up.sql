-- LLM-1694: a drink at a well is one visit, until the thirst is gone.
--
-- Until now a well's thirst row was a -8 gulp and then a dwell of -1 every 2 minutes
-- (ZBBS-172, LLM-1051). The engine now keeps the drinker at the bucket and takes the
-- gulp again and again, so the dwell goes:
--
-- 1. The thirst row of every object with the tag "well" loses its dwell. Its amount and
--    its supply stay.
-- 2. The same for the thirst defaults of the two well assets, Well (Bucket) and
--    Well (Roofed), so that a new well matches.
-- 3. The dwell credits that somebody holds at a well for thirst go. They would drip on
--    after the restart, and the villager would still read that he is drinking there.
--
-- Rest spots, and a thirst dwell at anything that is not a well, stay as they are.
--
-- ENGINE-OWNED (object_refresh, actor_dwell_credit). Apply with the engine STOPPED
-- (stop -> migrate -> start, the standard deploy order). Rerun-safe.

BEGIN;

DELETE FROM actor_dwell_credit c
 USING village_object vo
 WHERE vo.id = c.object_id
   AND 'well' = ANY (vo.tags)
   AND c.attribute = 'thirst'
   AND c.source = 'object';

UPDATE object_refresh r
   SET dwell_amount         = NULL,
       dwell_period_minutes = NULL
  FROM village_object vo
 WHERE vo.id = r.object_id
   AND 'well' = ANY (vo.tags)
   AND r.attribute = 'thirst';

UPDATE asset_refresh_default
   SET dwell_amount         = NULL,
       dwell_period_minutes = NULL
 WHERE asset_id IN ('afc2110d-e882-461b-91c5-abb363a76476', '64b37a3f-8b77-4083-bee9-37fe197b8270')
   AND attribute = 'thirst';

COMMIT;
