-- LLM-1241 down: the Inn back in the Blue House (Medium), where it stood, with
-- its old visitors' pin. The Inn asset goes; if anything other than the Inn
-- placement stands in it (placed in the editor since), this fails rather than
-- leave that placement without art. So does an Inn moved or re-pinned since
-- the up, rather than lose that edit.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    inn_art CONSTANT uuid := 'cc041321-f924-4204-ad41-0e6688cafb0e';
    old_art CONSTANT uuid := 'f02d52a7-ac65-4db6-a52a-fec5cdd6385e';
    inn     CONSTANT uuid := '019d98af-ac9b-7833-8e03-5a7015bb5b0c';
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = inn_art AND id <> inn) THEN
        RAISE EXCEPTION 'LLM-1241 down: another placement stands in the Inn art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = inn AND asset_id = inn_art) THEN
        IF NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
            RAISE EXCEPTION 'LLM-1241 down: the Blue House asset is gone; the Inn would have no art';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = inn
                        AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (2288::double precision, 592::double precision, -3, 2)) THEN
            RAISE EXCEPTION 'LLM-1241 down: the Inn was moved or re-pinned since the up; put it back at (2288, 592) with pin (-3, 2) first';
        END IF;
        -- The old art has only its default state.
        UPDATE village_object
           SET asset_id = old_art, x = 2277.73168945312, y = 603.4873046875, loiter_offset_x = -2, loiter_offset_y = 1,
               current_state = 'default'
         WHERE id = inn;
    END IF;

    DELETE FROM asset_slot WHERE asset_id = inn_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = inn_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = inn_art;
    DELETE FROM asset_state WHERE asset_id = inn_art;
    DELETE FROM asset WHERE id = inn_art;
END $$;

COMMIT;
