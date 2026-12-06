-- LLM-1240 down: Tree 1 and Tree 2 lose their winter-snowy state (and its
-- tags), so they have no season art again and the client puts the top-edge
-- snow shader back on them. A placed pine showing winter-snowy moves to
-- default first, so no object points at a state that is gone.

BEGIN;

DO $$
DECLARE
    tree1 CONSTANT uuid := 'd910f138-8137-4be4-a765-c7ca3c541c99';
    tree2 CONSTANT uuid := '947edda8-5601-4b7d-b81c-be28234a48e6';
BEGIN
    UPDATE village_object SET current_state = 'default'
     WHERE asset_id IN (tree1, tree2) AND current_state = 'winter-snowy';

    DELETE FROM asset_state_tag
     WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy');
    DELETE FROM asset_state_light
     WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy');
    DELETE FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy';

    IF EXISTS (SELECT 1 FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy') THEN
        RAISE EXCEPTION 'LLM-1240 down: a pine winter-snowy state is left behind';
    END IF;
END $$;

COMMIT;
