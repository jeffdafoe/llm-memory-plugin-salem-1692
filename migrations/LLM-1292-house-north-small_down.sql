-- LLM-1292 down: the Ward Residence back in the Blue House (Tiny), where it
-- stood, with no visitors' pin. The House North (Small) asset goes; if
-- anything other than that placement stands in it (placed in the editor
-- since), this fails rather than leave that placement without art. So does the
-- home moved or re-pinned since the up, or showing a state other than
-- default and lit, rather than lose that edit. Nobody
-- inside moves: the door tile is the same on both arts.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art   CONSTANT uuid := '177028b2-e591-4725-9d6d-e321c9f8d589';
    old_art     CONSTANT uuid := '320aa093-17d4-4ef6-92cd-388de49243cc';
    ward        CONSTANT uuid := '019dbcdb-4004-7991-9387-5b4cbf026eb0';
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND id <> ward) THEN
        RAISE EXCEPTION 'LLM-1292 down: another placement stands in the House North (Small) art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art)
       AND NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
        RAISE EXCEPTION 'LLM-1292 down: the Blue House (Tiny) asset is gone; the home would have no art';
    END IF;
    -- The old art has only its default state, and the up put the home in this
    -- art showing default (lit at night). A state of its own added since in
    -- the editor is not reset here and deleted from under it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = ward AND asset_id = house_art AND current_state NOT IN ('default', 'lit')) THEN
        RAISE EXCEPTION 'LLM-1292 down: the Ward Residence shows a state other than default and lit; set it back first';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = ward AND asset_id = house_art)
       AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = ward
                        AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (80::double precision, -144::double precision, 3, -1)) THEN
        RAISE EXCEPTION 'LLM-1292 down: the Ward Residence was moved or re-pinned since the up; put it back at (80, -144) with pin (3, -1) first';
    END IF;
    -- The old art has only its default state.
    UPDATE village_object
       SET asset_id = old_art, x = 112.760131835938, y = -13.490478515625, loiter_offset_x = NULL, loiter_offset_y = NULL,
           current_state = 'default'
     WHERE id = ward AND asset_id = house_art;

    DELETE FROM asset_slot WHERE asset_id = house_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state WHERE asset_id = house_art;
    DELETE FROM asset WHERE id = house_art;
END $$;

COMMIT;
