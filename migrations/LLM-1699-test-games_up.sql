-- LLM-1699: one setting says who may open which game in test.
--
-- night_watch_players was a list of login names for one game. test_games is a list of
-- game:player for all of them, so "ann, ben" becomes "night-watch:ann, night-watch:ben".
-- The old key left the settings registry: nothing reads or writes its row any more, so it
-- is deleted.
--
-- The names are trimmed as the engine trimmed them (strings.TrimSpace), so that an entry of
-- white space alone does not become one that the engine cannot read.
--
-- setting is checkpoint-written: deploy.sh runs stop -> migrate -> start. The old engine
-- writes the old key for the last time at the stop, before this runs.
--
-- Rerun-safe: with the old row gone the INSERT adds nothing, and ON CONFLICT keeps a value
-- that was changed since.

BEGIN;

INSERT INTO setting (key, value)
SELECT 'test_games', coalesce(string_agg('night-watch:' || btrim(name, E' \t\n\r\f\x0b'), ', ' ORDER BY place), '')
  FROM setting s
 CROSS JOIN LATERAL unnest(string_to_array(coalesce(s.value, ''), ',')) WITH ORDINALITY AS names (name, place)
 WHERE s.key = 'night_watch_players' AND btrim(name, E' \t\n\r\f\x0b') <> ''
HAVING count(*) > 0
ON CONFLICT (key) DO NOTHING;

DELETE FROM setting WHERE key = 'night_watch_players';

COMMIT;
