-- LLM-1669 down: the sawmill's stacks have three looks again, by the fixed numbers of
-- LLM-1528b. Run it before the down, or a rerun, of LLM-1528b. A stack that shows half goes
-- to full; the engine's next sweep shows what fits.

BEGIN;

LOCK TABLE asset_state, asset_state_tag, village_object IN SHARE ROW EXCLUSIVE MODE;

CREATE TEMP TABLE stacks (asset_id uuid, good text, many integer) ON COMMIT DROP;
INSERT INTO stacks VALUES
    ('7d0e4b52-1528-5a11-9c01-5a3711d00002', 'log', 6),
    ('7d0e4b52-1528-5a11-9c01-5a3711d00003', 'board', 8),
    ('7d0e4b52-1528-5a11-9c01-5a3711d00004', 'firewood', 12);

UPDATE village_object o SET current_state = 'default' FROM stacks k WHERE o.asset_id = k.asset_id AND o.current_state = 'half';
DELETE FROM asset_state_tag t USING asset_state s, stacks k WHERE s.id = t.state_id AND k.asset_id = s.asset_id AND (s.state = 'half' OR t.tag LIKE 'stock-' || k.good || '-%');
DELETE FROM asset_state s USING stacks k WHERE k.asset_id = s.asset_id AND s.state = 'half';
INSERT INTO asset_state_tag (state_id, tag)
SELECT s.id, 'stock-' || k.good || '-' || CASE s.state WHEN 'empty' THEN 0 WHEN 'low' THEN 1 ELSE k.many END
  FROM stacks k JOIN asset_state s ON s.asset_id = k.asset_id WHERE s.state IN ('default', 'low', 'empty');

COMMIT;
