-- LLM-1699 down: back to the names for the night watch alone. Manual rollback only, with
-- the engine stopped, together with the old binary. The old setting knows no "everybody"
-- and no other game: those entries are lost, and those games are closed.

BEGIN;

INSERT INTO setting (key, value)
SELECT 'night_watch_players', string_agg(btrim(split_part(entry, ':', 2)), ', ' ORDER BY place)
  FROM setting s
 CROSS JOIN LATERAL unnest(string_to_array(coalesce(s.value, ''), ',')) WITH ORDINALITY AS entries (entry, place)
 WHERE s.key = 'test_games' AND btrim(split_part(entry, ':', 1)) = 'night-watch'
   AND btrim(split_part(entry, ':', 2)) NOT IN ('', '*')
HAVING count(*) > 0
ON CONFLICT (key) DO NOTHING;

DELETE FROM setting WHERE key = 'test_games';

COMMIT;
