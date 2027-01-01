-- LLM-1702: the chymist's tray is no longer a game in test.
--
-- Its entries (tray:ann, tray:*) leave the setting test_games. The engine refuses the whole
-- setting when it names a game that is not in test, so one left behind would close the others.
-- Every other entry stays as it is, in its place.
--
-- setting is checkpoint-written: deploy.sh runs stop -> migrate -> start. Rerun-safe.

BEGIN;

UPDATE setting s
   SET value = (SELECT coalesce(string_agg(btrim(entry, E' \t\n\r\f\x0b'), ', ' ORDER BY place), '')
                  FROM unnest(string_to_array(s.value, ',')) WITH ORDINALITY AS entries (entry, place)
                 WHERE btrim(split_part(entry, ':', 1), E' \t\n\r\f\x0b') <> 'tray'
                   AND btrim(entry, E' \t\n\r\f\x0b') <> '')
 WHERE s.key = 'test_games' AND s.value LIKE '%tray%';

COMMIT;
