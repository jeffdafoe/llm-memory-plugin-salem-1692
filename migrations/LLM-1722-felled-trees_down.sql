-- LLM-1722 down: a forest tree has no felled state again. One that lies there stands up
-- again: nobody has taken its logs, and the engine's next sweep gives it its season's look.

BEGIN;

LOCK TABLE asset_state, asset_state_tag, village_object IN SHARE ROW EXCLUSIVE MODE;

CREATE TEMP TABLE llm1722_state ON COMMIT DROP AS
SELECT s.id, s.asset_id, s.state
  FROM asset_state s JOIN asset_state_tag t ON t.state_id = s.id AND t.tag = 'felled'
 WHERE s.asset_id BETWEEN '019e5f00-c401-7a10-9e00-000001527001' AND '019e5f00-c401-7a10-9e00-000001527021';

UPDATE village_object o SET current_state = 'growth-4' FROM llm1722_state f WHERE o.asset_id = f.asset_id AND o.current_state = f.state;
DELETE FROM asset_state_tag t USING llm1722_state f WHERE t.state_id = f.id;
DELETE FROM asset_state s USING llm1722_state f WHERE s.id = f.id;

COMMIT;
