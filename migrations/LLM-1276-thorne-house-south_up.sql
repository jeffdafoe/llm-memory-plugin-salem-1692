-- LLM-1276: the Thorne Residence moves into House South (Small), as the Fox,
-- Ellis and Marsh Residences did (LLM-1275).
--
-- It was the last home in a Tiny Swords south-door house, "Blue House (Small)"
-- (83afc7c9-…). Our painted House South (Small) (f77dcbcb-…, made by LLM-1275)
-- has the same south door. The placement keeps its id, so its residents (Grace
-- Edwards, Josiah Thorne) stay linked to it.
--
-- The room inside changes with the art: room plans are chosen by house type
-- (engine/sim/roomlayout/layouts.json), and House South is laid out on
-- home_red_small, whose fieldstone hearth matches the house's fieldstone
-- chimney. It sleeps two, as the blue room did. A square saved in the old room
-- is kept at boot only if it is still valid on the new plan (LLM-1250).
--
--   * The placement moves one tile west and two north of the tile it stood
--     on, to that tile's centre: (872.86, 1028.09) to (848, 976). So the new
--     door tile, (1, 1), is the old one, (0, -1) on the old art: tile
--     (27, 31). The new footprint (L2 R2 T4 B1) lies inside the old one
--     (L3 R3 T9 B0).
--   * Visitors wait at (0, 2), as at the other three homes. The old placement
--     had no pin.
-- Nothing else stands within the new art: its lowest pixel is at y 1027, and
-- the blueberry bushes to the south-west stand from y 1083. No prop moves.
--
-- The placement converts only from exactly where it stood, in its default
-- state with no pin, so the down can put it back exactly; a rerun finds it on
-- the new art where this put it and leaves it as it is; anything else (moved
-- or re-pinned in the editor since) fails the migration rather than be moved
-- from a place nobody checked. A database without the placement (a fresh one)
-- is left as it is.
--
-- The Blue House (Small) asset and the home_blue_small room stay, unused.
--
-- ENGINE-OWNED data (village_object), read at boot; deploy.sh runs
-- stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art CONSTANT uuid := 'f77dcbcb-e869-4ede-80c6-62abb5726fdf';
    old_art   CONSTANT uuid := '83afc7c9-b201-495a-b9fe-239bdcd5b817';
    thorne    CONSTANT uuid := '019d98b0-a5e5-7117-8a8e-9551e152eb33';
    old_x     CONSTANT double precision := 872.858215332031;
    old_y     CONSTANT double precision := 1028.09057617188;
    new_x     CONSTANT double precision := 848;
    new_y     CONSTANT double precision := 976;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = thorne) THEN
        RETURN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = house_art) THEN
        RAISE EXCEPTION 'LLM-1276: the House South (Small) asset is missing (LLM-1275 makes it)';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = thorne AND asset_id IN (old_art, house_art)) THEN
        RAISE EXCEPTION 'LLM-1276: the Thorne Residence stands in art other than the Blue House (Small)';
    END IF;

    IF EXISTS (SELECT 1 FROM village_object WHERE id = thorne AND asset_id = old_art) THEN
        -- Exactly where it stood, in the old art's one state, so the down puts
        -- back exactly what this took.
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = thorne
                        AND x = old_x AND y = old_y AND current_state = 'default'
                        AND loiter_offset_x IS NULL AND loiter_offset_y IS NULL) THEN
            RAISE EXCEPTION 'LLM-1276: the Thorne Residence is not where it stood, in its default state with no pin, when the new art was measured against the village';
        END IF;
        UPDATE village_object
           SET asset_id = house_art, x = new_x, y = new_y, loiter_offset_x = 0, loiter_offset_y = 2
         WHERE id = thorne;
    ELSIF NOT EXISTS (SELECT 1 FROM village_object WHERE id = thorne
                       AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (new_x, new_y, 0, 2)) THEN
        RAISE EXCEPTION 'LLM-1276: the Thorne Residence stands in the new art but not where this put it';
    END IF;

    -- Check.
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = thorne
                    AND (asset_id, x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (house_art, new_x, new_y, 0, 2)
                    AND current_state IN ('default', 'lit')) THEN
        RAISE EXCEPTION 'LLM-1276: the Thorne Residence did not move to the new art';
    END IF;
END $$;

COMMIT;
