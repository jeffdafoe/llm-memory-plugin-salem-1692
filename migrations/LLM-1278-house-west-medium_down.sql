-- LLM-1278 down: the Walker, James, Cole and Scott Residences back in the Red
-- House (Medium), each where it stood, with its old visitors' pin (the Cole
-- Residence's (-2, 0), the others none), and, with the Cole Residence, the
-- tree by its door back where it stood. The House West (Medium) asset goes; if anything
-- other than those four placements stands in it (placed in the editor since),
-- this fails rather than leave that placement without art. So does a home or
-- the tree moved or re-pinned since the up, rather than lose that edit. Nobody
-- inside moves: the door tile is the same on both arts.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art   CONSTANT uuid := '79a9bd4f-71fe-4ab8-8898-542de79f870c';
    old_art     CONSTANT uuid := '300136f5-9cee-4379-84f6-be10c0d1a6ab';
    walker      CONSTANT uuid := '019d9dd2-cb59-7887-ac76-1f24b3f24baa';
    james       CONSTANT uuid := '019d9dd3-9a1a-7314-a4f8-417bdb148d0a';
    cole        CONSTANT uuid := 'f408836e-a2e2-4f7f-8528-ec40be681a17';
    scott       CONSTANT uuid := '019d9dd1-f7f4-7a51-be78-eaf1393863f7';
    cole_tree   CONSTANT uuid := '019da6e7-30a1-7c19-81e5-c0b9ae63ced4';
    cole_back   boolean;
    home record;
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND id NOT IN (walker, james, cole, scott)) THEN
        RAISE EXCEPTION 'LLM-1278 down: another placement stands in the House West (Medium) art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art)
       AND NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
        RAISE EXCEPTION 'LLM-1278 down: the Red House (Medium) asset is gone; the homes would have no art';
    END IF;
    -- Check every home and the tree before moving any, so a refusal leaves all
    -- as they are.
    FOR home IN
        SELECT * FROM (VALUES
            (walker, 'Walker Residence', 1584::double precision, -944::double precision),
            (james, 'James Residence', -592::double precision, -1840::double precision),
            (cole, 'Cole Residence', -176::double precision, -688::double precision),
            (scott, 'Scott Residence', 976::double precision, -2224::double precision)
        ) AS h (id, label, new_x, new_y)
    LOOP
        IF EXISTS (SELECT 1 FROM village_object WHERE id = home.id AND asset_id = house_art)
           AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = home.id
                            AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (home.new_x, home.new_y, -3, 2)) THEN
            RAISE EXCEPTION 'LLM-1278 down: the % was moved or re-pinned since the up; put it back at (%, %) with pin (-3, 2) first',
                home.label, home.new_x, home.new_y;
        END IF;
    END LOOP;
    -- The tree goes back only with the Cole Residence: if the house stands in
    -- other art now, the tree's old place may be inside that art.
    cole_back := EXISTS (SELECT 1 FROM village_object WHERE id = cole AND asset_id = house_art);
    IF cole_back AND EXISTS (SELECT 1 FROM village_object WHERE id = cole_tree)
       AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = cole_tree AND x = -304 AND y = -720)
       AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = cole_tree
                        AND x = -249.916015625::double precision AND y = -687.807373046875::double precision) THEN
        RAISE EXCEPTION 'LLM-1278 down: the tree by the Cole Residence door was moved since the up; put it back at (-304, -720) first';
    END IF;
    FOR home IN
        SELECT * FROM (VALUES
            (walker, 1581.67358398438::double precision, -859.536010742188::double precision, NULL::integer, NULL::integer),
            (james, -586.945434570312::double precision, -1741.06286621094::double precision, NULL::integer, NULL::integer),
            (cole, -182.323425292969::double precision, -601.848999023438::double precision, -2, 0),
            (scott, 961.590087890625::double precision, -2130.1845703125::double precision, NULL::integer, NULL::integer)
        ) AS h (id, old_x, old_y, old_pin_x, old_pin_y)
    LOOP
        -- The old art has only its default state.
        UPDATE village_object
           SET asset_id = old_art, x = home.old_x, y = home.old_y, loiter_offset_x = home.old_pin_x, loiter_offset_y = home.old_pin_y,
               current_state = 'default'
         WHERE id = home.id AND asset_id = house_art;
    END LOOP;
    IF cole_back THEN
        UPDATE village_object SET x = -249.916015625::double precision, y = -687.807373046875::double precision
         WHERE id = cole_tree AND x = -304 AND y = -720;
    END IF;

    DELETE FROM asset_slot WHERE asset_id = house_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state WHERE asset_id = house_art;
    DELETE FROM asset WHERE id = house_art;
END $$;

COMMIT;
