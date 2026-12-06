-- LLM-1259 down: the Colby and Warren Residences back in the Red House (Tiny),
-- each where it stood, with no visitors' pin, and whoever is inside on the new
-- door tile back on the old one. The House West (Small) asset goes; if
-- anything other than those two placements stands in it (placed in the editor
-- since), this fails rather than leave that placement without art. So does a
-- home moved or re-pinned since the up, rather than lose that edit.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art   CONSTANT uuid := '247ac978-d75a-44c9-8287-4aa6c0840d8d';
    old_art     CONSTANT uuid := 'ab251803-5fda-41da-b7fc-8c16cb2d83ce';
    colby       CONSTANT uuid := '019d9dd2-846d-7648-90ed-0744921c130f';
    warren      CONSTANT uuid := '019d9dd1-b776-7869-a6ff-d319f72d2278';
    home record;
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND id NOT IN (colby, warren)) THEN
        RAISE EXCEPTION 'LLM-1259 down: another placement stands in the House West (Small) art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art)
       AND NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
        RAISE EXCEPTION 'LLM-1259 down: the Red House (Tiny) asset is gone; the homes would have no art';
    END IF;
    -- Check both before moving either, so a refusal leaves both as they are.
    FOR home IN
        SELECT * FROM (VALUES
            (colby, 'Colby Residence', 1613.68188476562::double precision, -1551.52282714844::double precision,
             1616::double precision, -1552::double precision),
            (warren, 'Warren Residence', 426.861694335938::double precision, -2074.95385742188::double precision,
             432::double precision, -2064::double precision)
        ) AS h (id, label, old_x, old_y, new_x, new_y)
    LOOP
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id = house_art)
           AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                            AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (home.new_x, home.new_y, -3, 1)) THEN
            RAISE EXCEPTION 'LLM-1259 down: the % was moved or re-pinned since the up; put it back at (%, %) with pin (-3, 1) first',
                home.label, home.new_x, home.new_y;
        END IF;
    END LOOP;
    FOR home IN
        SELECT * FROM (VALUES
            (colby, 1613.68188476562::double precision, -1551.52282714844::double precision,
             110::double precision, 55::double precision, 108::double precision, 63::double precision),
            (warren, 426.861694335938::double precision, -2074.95385742188::double precision,
             73::double precision, 39::double precision, 71::double precision, 47::double precision)
        ) AS h (id, old_x, old_y, old_door_x, old_door_y, new_door_x, new_door_y)
    LOOP
        CONTINUE WHEN NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id = house_art);
        -- The old art has only its default state.
        UPDATE village_object
           SET asset_id = old_art, x = home.old_x, y = home.old_y, loiter_offset_x = NULL, loiter_offset_y = NULL,
               current_state = 'default'
         WHERE id = home.id;
        -- Whoever is inside on the new door tile goes back to the old one.
        UPDATE actor SET current_x = home.old_door_x, current_y = home.old_door_y
         WHERE inside_structure_id = home.id::text AND current_x = home.new_door_x AND current_y = home.new_door_y;
    END LOOP;

    DELETE FROM asset_slot WHERE asset_id = house_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state WHERE asset_id = house_art;
    DELETE FROM asset WHERE id = house_art;
END $$;

COMMIT;
