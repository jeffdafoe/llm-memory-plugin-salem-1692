-- LLM-1595: the coin band is per villager, not a fixed number.
--
-- The band (visitor_coin_band_low / visitor_coin_band_high) says at how much
-- resident coin the visitor valve sends a buyer or a seller, and when the carter
-- stops pure export. As two fixed numbers it grew tighter per head each time a
-- villager was added. The engine now multiplies two per-villager settings by the
-- number of resident villagers: 53 and 76 coins a head, the 900/1300 that was set
-- for 17 villagers (1,113 and 1,596 at 21).
--
-- The old keys left the settings registry, so nothing reads or writes their rows
-- any more: they are deleted, not left to read as live tunables.
--
-- A limit that was not configured stays so: it becomes 0, the same "off". That is
-- no row, 0, or a value the engine could not read and took as 0. The test below is
-- the engine's own (strconv.Atoi on the trimmed text: an optional sign, digits, and
-- no more than a 64-bit integer holds). The two CASEs are nested so that the cast
-- runs only on text that is digits.
--
-- setting is checkpoint-written: deploy.sh runs stop -> migrate -> start. The old
-- engine writes the old keys for the last time at the stop, before this runs, and
-- the new engine writes only registered keys, so the old rows do not come back.
--
-- Rerun-safe: with the old rows gone the INSERT adds nothing, and ON CONFLICT
-- keeps a value an operator has tuned since.

BEGIN;

INSERT INTO setting (key, value)
SELECT new_key,
       CASE WHEN old.value ~ '^[+]?[0-9]+$' THEN
           CASE WHEN old.value::numeric BETWEEN 1 AND 9223372036854775807 THEN per_villager ELSE '0' END
       ELSE '0' END
  FROM (VALUES ('visitor_coin_band_low',  'visitor_coin_band_low_per_villager',  '53'),
               ('visitor_coin_band_high', 'visitor_coin_band_high_per_villager', '76'))
       AS moved (old_key, new_key, per_villager)
  JOIN setting s ON s.key = moved.old_key
 CROSS JOIN LATERAL (SELECT btrim(s.value, E' \t\n\r\f\x0b') AS value) old
ON CONFLICT (key) DO NOTHING;

DELETE FROM setting WHERE key IN ('visitor_coin_band_low', 'visitor_coin_band_high');

COMMIT;
