-- LLM-1118 down: the market stalls back on one layer: no open-back state,
-- open and closed 128x224 again, anchor_y 92/112, as LLM-968h left them.
-- This matches the LLM-968h art (two 128x224 frames); revert the sheets in
-- client/assets/trees with it.
--
-- Each asset that exists is set, then checked; any difference fails the
-- migration. Convergent.

BEGIN;

-- village_object too: the placement check below must hold until the state
-- is gone.
LOCK TABLE asset, asset_state, asset_state_tag, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1118_down_stall (asset_id uuid PRIMARY KEY) ON COMMIT DROP;
    INSERT INTO llm1118_down_stall VALUES
        ('5073eb02-6f3f-4191-aced-242d8502d153'),    -- Market Stall (Wood)
        ('80c83812-f661-4f1d-8b70-99a5449814b2'),    -- Market Stall (Tiled)
        ('ab66597b-cf67-4a7a-a48f-d0fbc36117a4');    -- Market Stall (Fancy)
    DELETE FROM llm1118_down_stall v WHERE NOT EXISTS (SELECT 1 FROM asset WHERE id = v.asset_id);
    IF NOT EXISTS (SELECT 1 FROM llm1118_down_stall) THEN
        RETURN;
    END IF;

    -- No placement may show the back layer as its state: it would have
    -- nothing to show once the state is gone.
    SELECT count(*) INTO bad FROM village_object o JOIN llm1118_down_stall v ON v.asset_id = o.asset_id
     WHERE o.current_state = 'open-back';
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1118 down: % stall placement(s) on state open-back', bad;
    END IF;

    DELETE FROM asset_state_tag t USING asset_state s, llm1118_down_stall v
     WHERE t.state_id = s.id AND s.asset_id = v.asset_id AND s.state = 'open-back';
    DELETE FROM asset_state s USING llm1118_down_stall v
     WHERE s.asset_id = v.asset_id AND s.state = 'open-back';
    UPDATE asset_state s SET src_h = 224
      FROM llm1118_down_stall v
     WHERE s.asset_id = v.asset_id AND s.state IN ('open', 'closed');
    UPDATE asset a SET anchor_y = 92.0::double precision / 112
      FROM llm1118_down_stall v
     WHERE a.id = v.asset_id;

    SELECT count(*) INTO bad FROM llm1118_down_stall v
     WHERE (SELECT count(*) FROM asset_state s WHERE s.asset_id = v.asset_id) <> 2
        OR EXISTS (SELECT 1 FROM asset_state s WHERE s.asset_id = v.asset_id
                    AND (s.state NOT IN ('open', 'closed') OR s.src_h <> 224))
        OR (SELECT a.anchor_y FROM asset a WHERE a.id = v.asset_id) IS DISTINCT FROM 92.0::double precision / 112;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1118 down: % stall asset(s) not back on open/closed 224 px, anchor 92/112', bad;
    END IF;
END $$;

COMMIT;
