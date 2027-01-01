-- LLM-1623: the night watch is no longer a game in test. Every player begins it at the corn.
--
-- Its entries (night-watch:ann, night-watch:*) leave the setting test_games. The engine refuses
-- the whole setting when it names a game that is not in test. Every other entry stays as it is,
-- in its place.
--
-- setting is checkpoint-written: deploy.sh runs stop -> migrate -> start. Rerun-safe.

BEGIN;

UPDATE setting s
   SET value = (SELECT coalesce(string_agg(btrim(entry, E' \t\n\r\f\x0b'), ', ' ORDER BY place), '')
                  FROM unnest(string_to_array(s.value, ',')) WITH ORDINALITY AS entries (entry, place)
                 WHERE btrim(split_part(entry, ':', 1), E' \t\n\r\f\x0b') <> 'night-watch'
                   AND btrim(entry, E' \t\n\r\f\x0b') <> '')
 WHERE s.key = 'test_games' AND s.value LIKE '%night-watch%';

COMMIT;
