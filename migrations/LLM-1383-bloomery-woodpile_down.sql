-- LLM-1383 down: the Furnace Wood Pile goes back to the Wood Pile (Large)
-- art where it was placed, world (3216, 304), and the Bloomery Woodpile
-- leaves the catalog. If any other placement uses the Bloomery Woodpile, this
-- fails rather than leave it without art; take that placement out first.
-- The shed's sheet is code (bloomery.py), not data: a down of the art means a
-- revert of the change too, or the shed shows no pile at all.
--
-- asset* rows are the catalog, read at boot; village_object is
-- checkpoint-written. deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object
    IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    woodpile CONSTANT uuid := 'fa2c2ff1-8527-4cee-9a0f-28406c37b3a0';
    large    CONSTANT uuid := '74881601-00fd-4c07-898b-a9d3c155b4cc';
    pile     CONSTANT uuid := 'e726445c-0495-451b-9b0d-180695681d59';
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE id = pile AND asset_id = woodpile)
       AND NOT EXISTS (SELECT 1 FROM asset WHERE id = large) THEN
        RAISE EXCEPTION 'LLM-1383 down: Wood Pile (Large) is not in the catalog, so the Furnace Wood Pile has no art to go back to';
    END IF;
    UPDATE village_object SET asset_id = large, x = 3216, y = 304 WHERE id = pile AND asset_id = woodpile;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = woodpile) THEN
        RAISE EXCEPTION 'LLM-1383 down: a placement other than the Furnace Wood Pile uses the Bloomery Woodpile; remove it first';
    END IF;
    DELETE FROM asset_refresh_default WHERE asset_id = woodpile;
    DELETE FROM asset_slot WHERE asset_id = woodpile;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = woodpile;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = woodpile;
    DELETE FROM asset_state WHERE asset_id = woodpile;
    DELETE FROM asset WHERE id = woodpile;
END $$;

COMMIT;
