-- LLM-1258 down: the Mill back in the Yellow Tower, where it stood, with its
-- old visitors' pin (0, 2). The Mill asset goes; if anything other than the
-- Mill placement stands in it (placed in the editor since), this fails
-- rather than leave that placement without art. So does a Mill moved or
-- re-pinned since the up, rather than lose that edit.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    mill_art CONSTANT uuid := '1d3b6a52-6f0e-4c58-9a4e-5b8c1e7f2a61';
    old_art  CONSTANT uuid := '50d047fe-6e0e-4969-85a1-ea8158a3f2d8';
    mill     CONSTANT uuid := 'b6f5fdfb-ca48-492d-978e-55239b8e53a1';
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = mill_art AND id <> mill) THEN
        RAISE EXCEPTION 'LLM-1258 down: another placement stands in the Mill art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = mill AND asset_id = mill_art) THEN
        IF NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
            RAISE EXCEPTION 'LLM-1258 down: the Yellow Tower asset is gone; the Mill would have no art';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mill
                        AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (2704::double precision, -2096::double precision, 3, 2)) THEN
            RAISE EXCEPTION 'LLM-1258 down: the Mill was moved or re-pinned since the up; put it back at (2704, -2096) with pin (3, 2) first';
        END IF;
        -- The old art has only its default state.
        UPDATE village_object
           SET asset_id = old_art, x = 2968.2734375, y = -2048.52978515625, loiter_offset_x = 0, loiter_offset_y = 2,
               current_state = 'default'
         WHERE id = mill;
    END IF;

    DELETE FROM asset_slot WHERE asset_id = mill_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = mill_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = mill_art;
    DELETE FROM asset_state WHERE asset_id = mill_art;
    DELETE FROM asset WHERE id = mill_art;
END $$;

COMMIT;
