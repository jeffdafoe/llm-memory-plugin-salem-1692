-- LLM-1303 down: the Meeting House back in the Red Monastery where it stood,
-- with its old visitors' pin (0, 2), and, with it, the raspberry bushes and
-- rocks by its door back where they stood. The Meeting House asset goes; if
-- anything other than that placement stands in it (placed in the editor
-- since), this fails rather than leave that placement without art. So does
-- the Meeting House or a bush or rock moved or re-pinned since the up, or the
-- house showing a state other than default and lit, rather than lose that
-- edit. Nobody inside moves: the door tile is the same on both
-- arts.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art     CONSTANT uuid := 'ff72e4d7-9e03-4405-81ab-1304fbd4549e';
    old_art       CONSTANT uuid := '389b2ebe-9430-4691-9b85-3e64898f19cb';
    meeting_house CONSTANT uuid := '019d9dd0-27db-728f-843a-5c9276b340d1';
    goes_back boolean;
    prop record;
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art AND id <> meeting_house) THEN
        RAISE EXCEPTION 'LLM-1303 down: another placement stands in the Meeting House art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = house_art)
       AND NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
        RAISE EXCEPTION 'LLM-1303 down: the Red Monastery asset is gone; the Meeting House would have no art';
    END IF;
    goes_back := EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house AND asset_id = house_art);
    -- The old art has only its default state, which the house goes back in;
    -- a state of its own (added in the editor and chosen since) would be
    -- lost with this art's states, so it fails instead.
    IF goes_back AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house AND current_state IN ('default', 'lit')) THEN
        RAISE EXCEPTION 'LLM-1303 down: the Meeting House shows a state other than default and lit';
    END IF;
    -- A refusal anywhere below rolls back the whole down, so it leaves the
    -- house and every prop as they are.
    IF goes_back AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = meeting_house
                                  AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (560::double precision, -1488::double precision, 2, 2)) THEN
        RAISE EXCEPTION 'LLM-1303 down: the Meeting House was moved or re-pinned since the up; put it back at (560, -1488) with pin (2, 2) first';
    END IF;
    -- The props go back only with the house: if it stands in other art now,
    -- their old places may be inside that art.
    IF goes_back THEN
        FOR prop IN
            SELECT * FROM (VALUES
                ('019dc5f2-6281-7a0e-82c3-e66f10d04847'::uuid, 'west raspberry bush', 437.368774414062::double precision, -1417.05249023438::double precision, 341.368774414062::double precision),
                ('019dc5f1-aa98-758a-a8ba-e3a403298299'::uuid, 'west rock', 435.027526855469::double precision, -1407.01062011719::double precision, 339.027526855469::double precision),
                ('019dc5f2-85c9-7851-86a3-6ac4e248e660'::uuid, 'east raspberry bush', 614.03076171875::double precision, -1415.79724121094::double precision, 774.03076171875::double precision),
                ('019dc5f1-da2c-7849-8e0e-da7ac441bb74'::uuid, 'east rock', 616.190551757812::double precision, -1405.75537109375::double precision, 776.190551757812::double precision)
            ) AS p (id, label, old_x, y, new_x)
        LOOP
            IF EXISTS (SELECT 1 FROM village_object WHERE id = prop.id)
               AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = prop.id AND y = prop.y AND x IN (prop.new_x, prop.old_x)) THEN
                RAISE EXCEPTION 'LLM-1303 down: the % by the Meeting House door was moved since the up; put it back at (%, %) first',
                    prop.label, prop.new_x, prop.y;
            END IF;
            UPDATE village_object SET x = prop.old_x WHERE id = prop.id AND x = prop.new_x AND y = prop.y;
        END LOOP;
        -- The old art has only its default state.
        UPDATE village_object
           SET asset_id = old_art, x = 527.47998046875::double precision, y = -1465.53759765625::double precision,
               loiter_offset_x = 0, loiter_offset_y = 2, current_state = 'default'
         WHERE id = meeting_house;
    END IF;

    DELETE FROM asset_slot WHERE asset_id = house_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = house_art;
    DELETE FROM asset_state WHERE asset_id = house_art;
    DELETE FROM asset WHERE id = house_art;
END $$;

COMMIT;
