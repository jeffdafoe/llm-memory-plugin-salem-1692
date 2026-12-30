-- LLM-1623 down: the corn field is grass again. A tile that was painted since stays.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DELETE FROM village_object WHERE id::text ~ '^16230000-0000-4000-8000-0000000001[0-5][0-9]$';
DO $$
DECLARE
    tile record;
    land village_terrain%ROWTYPE;
    spot integer;
BEGIN
    IF to_regclass('llm1623_ground') IS NULL THEN
        RETURN;
    END IF;
    SELECT * INTO land FROM village_terrain WHERE id = 1;
    FOR tile IN SELECT * FROM llm1623_ground LOOP
        spot := (tile.y - land.corner_y) * land.width + tile.x - land.corner_x;
        IF get_byte(land.data, spot) = 1 THEN
            land.data := set_byte(land.data, spot, tile.was);
        END IF;
    END LOOP;
    UPDATE village_terrain SET data = land.data, updated_by = 'LLM-1623c', updated_at = now() WHERE id = 1;
    DROP TABLE llm1623_ground;
END $$;
DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = '16230000-0000-4000-8000-000000000006';
DELETE FROM asset_state WHERE asset_id = '16230000-0000-4000-8000-000000000006';
DELETE FROM asset WHERE id = '16230000-0000-4000-8000-000000000006';

COMMIT;
