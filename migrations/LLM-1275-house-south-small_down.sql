-- LLM-1275 down: the Fox, Ellis and Marsh Residences back in the Red House
-- (Small), each where it stood, with no visitors' pin. The House South (Small)
-- asset goes; if anything other than those three placements stands in it
-- (placed in the editor since), this fails rather than leave that placement
-- without art. So does a home moved or re-pinned since the up, rather than
-- lose that edit. Nobody inside moves: the door tile is the same on both arts.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art   CONSTANT uuid := 'f77dcbcb-e869-4ede-80c6-62abb5726fdf';
    old_art     CONSTANT uuid := 'b24c6666-0830-481d-b502-be827f0c36c2';
    fox         CONSTANT uuid := '019da653-985d-7d6b-886f-6520b275655e';
    ellis       CONSTANT uuid := '019d9dd1-4246-7e87-bb4f-9755d3165aa2';
    marsh       CONSTANT uuid := '019d9dd2-4562-7403-8b2c-177bedbcaa8f';
    home record;
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND id NOT IN (fox, ellis, marsh)) THEN
        RAISE EXCEPTION 'LLM-1275 down: another placement stands in the House South (Small) art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art)
       AND NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
        RAISE EXCEPTION 'LLM-1275 down: the Red House (Small) asset is gone; the homes would have no art';
    END IF;
    -- Check every home before moving any, so a refusal leaves all as they are.
    FOR home IN
        SELECT * FROM (VALUES
            (fox, 'Fox Residence', 1008::double precision, -624::double precision),
            (ellis, 'Ellis Residence', -208::double precision, -2128::double precision),
            (marsh, 'Marsh Residence', 1424::double precision, -2160::double precision)
        ) AS h (id, label, new_x, new_y)
    LOOP
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id = house_art)
           AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                            AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (home.new_x, home.new_y, 0, 2)) THEN
            RAISE EXCEPTION 'LLM-1275 down: the % was moved or re-pinned since the up; put it back at (%, %) with pin (0, 2) first',
                home.label, home.new_x, home.new_y;
        END IF;
    END LOOP;
    FOR home IN
        SELECT * FROM (VALUES
            (fox, 1030.88745117188::double precision, -569.135314941406::double precision),
            (ellis, -163.095458984375::double precision, -2054.87036132812::double precision),
            (marsh, 1463.68237304688::double precision, -2087.50634765625::double precision)
        ) AS h (id, old_x, old_y)
    LOOP
        -- The old art has only its default state.
        UPDATE village_object
           SET asset_id = old_art, x = home.old_x, y = home.old_y, loiter_offset_x = NULL, loiter_offset_y = NULL,
               current_state = 'default'
         WHERE id = home.id AND asset_id = house_art;
    END LOOP;

    DELETE FROM asset_slot WHERE asset_id = house_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state WHERE asset_id = house_art;
    DELETE FROM asset WHERE id = house_art;
END $$;

COMMIT;
