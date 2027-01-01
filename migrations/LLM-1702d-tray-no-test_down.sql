-- LLM-1702d down: the tray is a game in test again, open to every player, as it was. Manual
-- rollback only, with the engine stopped, together with the old binary. Rerun-safe.

BEGIN;

INSERT INTO setting (key, value) VALUES ('test_games', 'tray:*')
ON CONFLICT (key) DO UPDATE
   SET value = CASE WHEN coalesce(btrim(setting.value), '') = '' THEN 'tray:*' ELSE setting.value || ', tray:*' END
 WHERE coalesce(setting.value, '') NOT LIKE '%tray:%';

COMMIT;
