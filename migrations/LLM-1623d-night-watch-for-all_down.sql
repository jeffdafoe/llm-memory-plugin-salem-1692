-- LLM-1623d down: the night watch is a game in test again, open to every player. Manual rollback
-- only, with the engine stopped, together with the old binary. Rerun-safe.

BEGIN;

INSERT INTO setting (key, value) VALUES ('test_games', 'night-watch:*')
ON CONFLICT (key) DO UPDATE
   SET value = CASE WHEN coalesce(btrim(setting.value), '') = '' THEN 'night-watch:*' ELSE setting.value || ', night-watch:*' END
 WHERE NOT EXISTS (SELECT 1 FROM unnest(string_to_array(coalesce(setting.value, ''), ',')) AS entry
                     WHERE regexp_replace(entry, '\s', '', 'g') = 'night-watch:*');

COMMIT;
