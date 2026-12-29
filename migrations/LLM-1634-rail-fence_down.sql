-- Takes back LLM-1634. Refuses while a segment stands in the village: nothing ties
-- village_object to asset, so the segments would be left without a picture. Remove the runs
-- first ("Delete fence run" in the editor), then run this with the engine stopped.

BEGIN;

DO $$
DECLARE placed integer;
BEGIN
    SELECT count(*) INTO placed FROM village_object WHERE asset_id = '16340000-0000-4000-8000-000000000001';
    IF placed > 0 THEN
        RAISE EXCEPTION 'LLM-1634 down: % segment(s) of the zigzag rail fence still stand in the village', placed;
    END IF;
END $$;

DELETE FROM asset_state_tag
 WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id = '16340000-0000-4000-8000-000000000001');
DELETE FROM asset_state WHERE asset_id = '16340000-0000-4000-8000-000000000001';
DELETE FROM asset WHERE id = '16340000-0000-4000-8000-000000000001';

COMMIT;
