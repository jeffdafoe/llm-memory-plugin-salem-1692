-- LLM-1595 down: back to the two fixed limits, 1100 and 1600, as they were set on
-- the day of the change (2026-12-27, 21 villagers). Manual rollback only, with the
-- engine stopped, together with the old binary. A limit that is off (0) stays off.

BEGIN;

INSERT INTO setting (key, value)
SELECT old_key,
       CASE WHEN old.value ~ '^[+]?[0-9]+$' THEN
           CASE WHEN old.value::numeric BETWEEN 1 AND 9223372036854775807 THEN fixed ELSE '0' END
       ELSE '0' END
  FROM (VALUES ('visitor_coin_band_low',  'visitor_coin_band_low_per_villager',  '1100'),
               ('visitor_coin_band_high', 'visitor_coin_band_high_per_villager', '1600'))
       AS moved (old_key, new_key, fixed)
  JOIN setting s ON s.key = moved.new_key
 CROSS JOIN LATERAL (SELECT btrim(s.value, E' \t\n\r\f\x0b') AS value) old
ON CONFLICT (key) DO NOTHING;

DELETE FROM setting WHERE key IN ('visitor_coin_band_low_per_villager', 'visitor_coin_band_high_per_villager');

COMMIT;
