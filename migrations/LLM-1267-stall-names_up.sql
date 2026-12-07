-- LLM-1267: the three market stall kinds are named for how they look, not for a
-- material: the Tiled and Fancy stalls have the same shingled roof, and what
-- tells the three apart is colour.
--
--   Market Stall (Wood)   -> Market Stall (Grey)    weathered grey boards
--   Market Stall (Tiled)  -> Market Stall (Brown)   plain brown wood
--   Market Stall (Fancy)  -> Market Stall (Red)     a red-painted counter
--
-- The asset name is the editor's label and the key the client's stall
-- close-up is found by (client/scripts/stall_scenes.gd SHEETS). Every placed
-- stall has its own display name, so nothing an NPC sees changes.
--
-- Renames only from the old name; a rerun finds the new one and writes
-- nothing; any other name (edited since) fails the migration. A database
-- without one of the assets leaves that one alone.

BEGIN;

LOCK TABLE asset IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    stall record;
BEGIN
    FOR stall IN SELECT * FROM (VALUES
            ('5073eb02-6f3f-4191-aced-242d8502d153'::uuid, 'Market Stall (Wood)',  'Market Stall (Grey)'),
            ('80c83812-f661-4f1d-8b70-99a5449814b2'::uuid, 'Market Stall (Tiled)', 'Market Stall (Brown)'),
            ('ab66597b-cf67-4a7a-a48f-d0fbc36117a4'::uuid, 'Market Stall (Fancy)', 'Market Stall (Red)')
        ) AS names (id, old_name, new_name)
    LOOP
        CONTINUE WHEN NOT EXISTS (SELECT 1 FROM asset WHERE id = stall.id);
        UPDATE asset SET name = stall.new_name WHERE id = stall.id AND name = stall.old_name;
        IF NOT EXISTS (SELECT 1 FROM asset WHERE id = stall.id AND name = stall.new_name) THEN
            RAISE EXCEPTION 'LLM-1267: asset % is not named "%"', stall.id, stall.old_name;
        END IF;
    END LOOP;
END $$;

COMMIT;
