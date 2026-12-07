-- LLM-1267 down: the market stall kinds get their old names back (Grey ->
-- Wood, Brown -> Tiled, Red -> Fancy). The mirror of the up: renames only from
-- the new name, a rerun writes nothing, any other name fails, and an absent
-- asset is left alone.

BEGIN;

LOCK TABLE asset IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    stall record;
BEGIN
    FOR stall IN SELECT * FROM (VALUES
            ('5073eb02-6f3f-4191-aced-242d8502d153'::uuid, 'Market Stall (Grey)',  'Market Stall (Wood)'),
            ('80c83812-f661-4f1d-8b70-99a5449814b2'::uuid, 'Market Stall (Brown)', 'Market Stall (Tiled)'),
            ('ab66597b-cf67-4a7a-a48f-d0fbc36117a4'::uuid, 'Market Stall (Red)',   'Market Stall (Fancy)')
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
