-- LLM-1669: the sawmill's three stacks get a fourth look, half sold, and show how their owner
-- stands by his own limit for the good, no longer by fixed numbers.
--
-- The numbers (full from 6 logs, 8 boards and 12 firewood) were far under what the sawyer
-- keeps (24, 20 and 42), so the stacks always stood full. The tags now name a tier,
-- 'stock-board-half' (sim/yard_stock.go), which is the judgment that he works by himself:
-- full when another batch does not fit, low at a third of his limit or less.
--
-- The new picture stands LAST on each sheet, behind full, low and empty, so the older looks
-- keep their place. Looks only: nobody's goods or limits change.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. A rerun writes the
-- same again. A database without the stacks is left alone.

BEGIN;

LOCK TABLE asset_state, asset_state_tag IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    n integer;
BEGIN
    CREATE TEMP TABLE stacks (asset_id uuid, good text) ON COMMIT DROP;
    INSERT INTO stacks VALUES
        ('7d0e4b52-1528-5a11-9c01-5a3711d00002', 'log'),
        ('7d0e4b52-1528-5a11-9c01-5a3711d00003', 'board'),
        ('7d0e4b52-1528-5a11-9c01-5a3711d00004', 'firewood');
    SELECT count(*) INTO n FROM stacks k JOIN asset a ON a.id = k.asset_id;
    IF n = 0 THEN
        RETURN;
    ELSIF n <> 3 THEN
        RAISE EXCEPTION 'LLM-1669: % of the sawmill''s stacks, want 3', n;
    END IF;

    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT s.asset_id, 'half', s.sheet, 3 * s.src_w, 0, s.src_w, s.src_h, 1, 0
      FROM asset_state s JOIN stacks k ON k.asset_id = s.asset_id WHERE s.state = 'default'
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
           frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    DELETE FROM asset_state_tag t USING asset_state s, stacks k WHERE s.id = t.state_id AND k.asset_id = s.asset_id AND t.tag LIKE 'stock-' || k.good || '-%';
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'stock-' || k.good || '-' || v.tier
      FROM stacks k JOIN asset_state s ON s.asset_id = k.asset_id
      JOIN (VALUES ('default', 'full'), ('half', 'half'), ('low', 'low'), ('empty', 'empty')) v (state, tier) ON v.state = s.state;
    GET DIAGNOSTICS n = ROW_COUNT;
    IF n <> 12 THEN
        RAISE EXCEPTION 'LLM-1669: % looks of the stacks, want 12', n;
    END IF;
END $$;

COMMIT;
