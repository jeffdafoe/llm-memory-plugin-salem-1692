-- LLM-1225 down: the Tavern's door tile, debris slot and visitors' pin back
-- where LLM-1224 set them, and the torch back if it is still where the up put
-- it. (The art is packed in the client and goes back with the code.)
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    tavern_art CONSTANT uuid := 'c0931ece-b4ae-4e51-9ba8-a095b7687300';
    tavern     CONSTANT uuid := '019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9';
    torch      CONSTANT uuid := '019d9d15-a920-711b-a921-b561807542d2';
BEGIN
    UPDATE asset SET door_offset_x = -3, door_offset_y = 0 WHERE id = tavern_art;
    UPDATE asset_slot SET offset_x = -48, offset_y = 28 WHERE asset_id = tavern_art AND slot_name = 'debris';
    IF EXISTS (SELECT 1 FROM village_object WHERE id = tavern AND asset_id = tavern_art
                AND loiter_offset_x = -1 AND loiter_offset_y = 2) THEN
        UPDATE village_object SET loiter_offset_x = -4, loiter_offset_y = 1 WHERE id = tavern;
        UPDATE village_object SET x = 1488, y = 720
         WHERE id = torch AND abs(x - 1424) < 0.01 AND abs(y - 720) < 0.01;
    END IF;
END $$;

COMMIT;
