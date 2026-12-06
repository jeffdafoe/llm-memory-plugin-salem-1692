-- LLM-1264 down: the Blacksmith back in "Market Stall (Wood)", where it stood,
-- and the Smithy asset gone. The art and the client code come back with the
-- code revert. If anything other than the Blacksmith stands in the Smithy
-- (placed in the editor since), this fails rather than leave that placement
-- without art; so does a Blacksmith moved since the up, rather than lose that
-- edit. Convergent: a rerun finds no Smithy and changes nothing.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    smithy_art CONSTANT uuid := '36325a9e-5fe5-43c0-b457-721daa683558';
    wood_art   CONSTANT uuid := '5073eb02-6f3f-4191-aced-242d8502d153';
    smithy     CONSTANT uuid := '8e43e86f-29a2-465b-bd51-a54e2bc03c9a';
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = smithy_art AND id <> smithy) THEN
        RAISE EXCEPTION 'LLM-1264 down: another placement stands in the Smithy';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = smithy AND asset_id = smithy_art) THEN
        IF NOT EXISTS (SELECT 1 FROM asset WHERE id = wood_art) THEN
            RAISE EXCEPTION 'LLM-1264 down: the Wood stall asset is gone; the Blacksmith would have no art';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = smithy
                        AND (x, y) IS NOT DISTINCT FROM (752::double precision, 624::double precision)) THEN
            RAISE EXCEPTION 'LLM-1264 down: the Blacksmith was moved since the up; put it back at (752, 624) first';
        END IF;
        -- current_state stays, so the Wood stall must still have it.
        IF NOT EXISTS (SELECT 1 FROM village_object o JOIN asset_state s ON s.asset_id = wood_art AND s.state = o.current_state
                        WHERE o.id = smithy) THEN
            RAISE EXCEPTION 'LLM-1264 down: the Wood stall has not got the Blacksmith''s state';
        END IF;
        UPDATE village_object SET asset_id = wood_art WHERE id = smithy;
    END IF;

    DELETE FROM asset_slot WHERE asset_id = smithy_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = smithy_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = smithy_art;
    DELETE FROM asset_state WHERE asset_id = smithy_art;
    DELETE FROM asset WHERE id = smithy_art;
END $$;

COMMIT;
