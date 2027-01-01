-- LLM-1722: a forest tree that is felled lies beside its stump until it is cut up.
--
-- Each of the 21 forest trees (LLM-1527-forest) gets the state "felled", one for each look
-- that its stump has ("winter-felled"). The state shows the stump's picture: the trunk that
-- lies there is the standing tree's own picture, turned by the client (felled_tree.gd).
-- The engine lays a tree down in this state (sim/felling.go) and keeps it there until
-- somebody has taken the logs.
--
-- No placed tree changes. ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate
-- -> start. A rerun writes the same again. A rerun of LLM-1527-forest takes these states
-- out, so run this one after it.

BEGIN;

LOCK TABLE asset_state, asset_state_tag IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1722_state ON COMMIT DROP AS
    SELECT s.id AS stump_id, s.asset_id, replace(s.state, 'growth-1', 'felled')::varchar(30) AS state,
           s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
      FROM asset_state s JOIN asset_state_tag t ON t.state_id = s.id AND t.tag = 'growth-1'
     WHERE s.asset_id BETWEEN '019e5f00-c401-7a10-9e00-000001527001' AND '019e5f00-c401-7a10-9e00-000001527021';

    SELECT count(*) INTO bad
      FROM asset a
     WHERE a.id BETWEEN '019e5f00-c401-7a10-9e00-000001527001' AND '019e5f00-c401-7a10-9e00-000001527021'
       AND (SELECT count(*) FROM llm1722_state w WHERE w.asset_id = a.id) <> 4;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1722: % forest trees do not have a stump in four looks', bad;
    END IF;

    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1722_state ORDER BY asset_id, state
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
           frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    DELETE FROM asset_state_tag t USING asset_state s, llm1722_state w
     WHERE s.id = t.state_id AND s.asset_id = w.asset_id AND s.state = w.state;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE t.tag WHEN 'growth-1' THEN 'felled' ELSE t.tag END
      FROM llm1722_state w
      JOIN asset_state s ON s.asset_id = w.asset_id AND s.state = w.state
      JOIN asset_state_tag t ON t.state_id = w.stump_id;
END $$;

COMMIT;
