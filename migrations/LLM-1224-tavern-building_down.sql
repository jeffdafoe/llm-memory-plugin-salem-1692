-- LLM-1224 down: the Tavern back in the Black House (Medium), and the props
-- the up moved back where they stood. A prop moved since (in the editor) is
-- left where it is now. The Tavern asset goes; if anything other than the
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
    p record;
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
        -- The props go back with the Tavern, and only those still where the up left them.
        FOR p IN SELECT v.id, v.old_x, v.old_y, v.new_x, v.new_y, o.x, o.y
                   FROM (VALUES (torch, 1540.62536621094::float8, 682.675659179688::float8, 1488::float8, 720::float8),
                                  (board, 1634.90148925781::float8, 649.563354492188::float8, 1712::float8, 656::float8),
                                  (crate, 1661.84375::float8, 461.835266113281::float8, 1716::float8, 462::float8))
                          AS v(id, old_x, old_y, new_x, new_y)
                   JOIN village_object o ON o.id = v.id
        LOOP
            IF abs(p.x - p.new_x) < 0.01 AND abs(p.y - p.new_y) < 0.01 THEN
                UPDATE village_object SET x = p.old_x, y = p.old_y WHERE id = p.id;
            ELSIF NOT (abs(p.x - p.old_x) < 0.01 AND abs(p.y - p.old_y) < 0.01) THEN
                RAISE NOTICE 'LLM-1224 down: prop % was moved since, to (%, %); left there', p.id, p.x, p.y;
            END IF;
        END LOOP;
    END IF;

    DELETE FROM asset_slot WHERE asset_id = tavern_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = tavern_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = tavern_art;
    DELETE FROM asset_state WHERE asset_id = tavern_art;
    DELETE FROM asset WHERE id = tavern_art;
END $$;

COMMIT;
