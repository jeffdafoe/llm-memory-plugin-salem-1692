-- LLM-1276 down: the Thorne Residence back in the Blue House (Small), where it
-- stood, with no visitors' pin, and so back in the home_blue_small room. A
-- home moved, re-pinned or set to an editor-added state since the up fails
-- this rather than lose that edit;
-- so does a missing Blue House (Small) asset, rather than leave the home with
-- no art. Nobody inside moves: the door tile is the same on both arts. The
-- House South (Small) asset stays; LLM-1275's down removes it.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art CONSTANT uuid := 'f77dcbcb-e869-4ede-80c6-62abb5726fdf';
    old_art   CONSTANT uuid := '83afc7c9-b201-495a-b9fe-239bdcd5b817';
    thorne    CONSTANT uuid := '019d98b0-a5e5-7117-8a8e-9551e152eb33';
BEGIN
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = thorne AND asset_id = house_art) THEN
        RETURN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
        RAISE EXCEPTION 'LLM-1276 down: the Blue House (Small) asset is gone; the home would have no art';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = thorne
                    AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (848::double precision, 976::double precision, 0, 2)) THEN
        RAISE EXCEPTION 'LLM-1276 down: the Thorne Residence was moved or re-pinned since the up; put it back at (848, 976) with pin (0, 2) first';
    END IF;
    -- Default and lit both go back to the old art's one state; a state added
    -- in the editor since would be lost, so it fails this, as it fails a rerun
    -- of the up.
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = thorne AND current_state IN ('default', 'lit')) THEN
        RAISE EXCEPTION 'LLM-1276 down: the Thorne Residence shows a state other than default and lit; set it back first';
    END IF;
    -- The old art has only its default state.
    UPDATE village_object
       SET asset_id = old_art, x = 872.858215332031, y = 1028.09057617188,
           loiter_offset_x = NULL, loiter_offset_y = NULL, current_state = 'default'
     WHERE id = thorne;
END $$;

COMMIT;
