-- LLM-1224 down: the Tavern back in the Black House (Medium), and the props
-- back where they stood. The Tavern asset goes; if anything other than the
-- Tavern placement stands in it (placed in the editor since), this fails
-- rather than leave that placement without art.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    tavern_art  CONSTANT uuid := 'c0931ece-b4ae-4e51-9ba8-a095b7687300';
    old_art     CONSTANT uuid := 'b967fd3a-05ca-46e1-a84b-ea8226b72b6b';
    tavern      CONSTANT uuid := '019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9';
    torch       CONSTANT uuid := '019d9d15-a920-711b-a921-b561807542d2';
    board       CONSTANT uuid := '019da70b-75c7-75e2-8511-c88c30fb7853';
    crate       CONSTANT uuid := '620d0bf0-006a-4099-b136-a10b49eb2cb6';
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = tavern_art AND id <> tavern) THEN
        RAISE EXCEPTION 'LLM-1224 down: another placement stands in the Tavern art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = tavern AND asset_id = tavern_art) THEN
        IF NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
            RAISE EXCEPTION 'LLM-1224 down: the Black House asset is gone; the Tavern would have no art';
        END IF;
        UPDATE village_object
           SET asset_id = old_art, x = 1503.38696289062, y = 635.536071777344, loiter_offset_x = -3, loiter_offset_y = 1
         WHERE id = tavern;
    END IF;
    UPDATE village_object SET x = 1540.62536621094, y = 682.675659179688 WHERE id = torch;
    UPDATE village_object SET x = 1634.90148925781, y = 649.563354492188 WHERE id = board;
    UPDATE village_object SET x = 1661.84375, y = 461.835266113281 WHERE id = crate;

    DELETE FROM asset_slot WHERE asset_id = tavern_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = tavern_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = tavern_art;
    DELETE FROM asset_state WHERE asset_id = tavern_art;
    DELETE FROM asset WHERE id = tavern_art;
END $$;

COMMIT;
