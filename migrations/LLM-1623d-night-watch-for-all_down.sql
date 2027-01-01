-- LLM-1623d down: the night watch is a game in test again, open to every player. Manual rollback
-- only, with the engine stopped, together with the old binary. Rerun-safe.

BEGIN;

INSERT INTO setting (key, value) VALUES ('test_games', 'night-watch:*')
ON CONFLICT (key) DO UPDATE
   SET value = CASE WHEN coalesce(btrim(setting.value), '') = '' THEN 'night-watch:*' ELSE setting.value || ', night-watch:*' END
 WHERE coalesce(setting.value, '') NOT LIKE '%night-watch:%';

COMMIT;
