-- LLM-1246 down: the Workshop back in the Red House (Small), where it stood,
-- with no visitors' pin, and the crate back where it stood. The Workshop
-- asset goes; if anything other than the Workshop placement stands in it
-- (placed in the editor since), this fails rather than leave that placement
-- without art. So does a Workshop moved or re-pinned since the up, rather
-- than lose that edit. The crate goes back to its old place on the map only
-- with the Workshop's revert, and only from where the up put it; a crate
-- moved since stays where it is.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    shop_art CONSTANT uuid := '6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca';
    old_art  CONSTANT uuid := 'b24c6666-0830-481d-b502-be827f0c36c2';
    shop     CONSTANT uuid := '019e0e3c-56fb-71a2-96b3-0f0740b6077b';
    crate    CONSTANT uuid := '696d289a-9426-48c0-bca1-34a0f356ace9';
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = shop_art AND id <> shop) THEN
        RAISE EXCEPTION 'LLM-1246 down: another placement stands in the Workshop art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = shop AND asset_id = shop_art) THEN
        IF NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
            RAISE EXCEPTION 'LLM-1246 down: the Red House (Small) asset is gone; the Workshop would have no art';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = shop
                        AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (2608::double precision, 496::double precision, -3, 2)) THEN
            RAISE EXCEPTION 'LLM-1246 down: the Workshop was moved or re-pinned since the up; put it back at (2608, 496) with pin (-3, 2) first';
        END IF;
        -- The old art has only its default state.
        UPDATE village_object
           SET asset_id = old_art, x = 2605.25244140625, y = 502.080535888672, loiter_offset_x = NULL, loiter_offset_y = NULL,
               current_state = 'default'
         WHERE id = shop;
        -- The crate back to its old place on the map, with the Workshop:
        -- whenever it is still where the up put it (the up took it from
        -- there on the live map; a rerun found it there). Moved since, it
        -- stays where it is.
        UPDATE village_object SET x = 2701, y = 502 WHERE id = crate AND x = 2768 AND y = 512;
    END IF;

    DELETE FROM asset_slot WHERE asset_id = shop_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = shop_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = shop_art;
    DELETE FROM asset_state WHERE asset_id = shop_art;
    DELETE FROM asset WHERE id = shop_art;
END $$;

COMMIT;
