-- LLM-1261, down: the Ironmaster's Cottage's door tile and light go back to the
-- unturned art's, (-1, 1) and (4, -18). The same guards as the up, so the two
-- rows move together or not at all: a database without the cottage is left
-- alone; a door or light that is neither the turned nor the unturned value
-- (edited since), or a missing lit state, fails the migration and changes
-- nothing; a rerun finds the unturned values and writes nothing.
--
-- The sheet is the painter's: restore ironmaster_cottage.png, .json and .py
-- from before this change (git) to match. Setting TURN = 0 alone is not
-- enough, since the plan's near corner N was moved for the turn.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_light IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    cottage CONSTANT uuid := 'df8c4075-715e-4750-a9af-1fba98ee7390';
    lit integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = cottage) THEN
        RETURN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = cottage
                    AND (door_offset_x, door_offset_y) IN ((0, 1), (-1, 1))) THEN
        RAISE EXCEPTION 'LLM-1261 down: the cottage''s door tile is neither the turned nor the unturned one';
    END IF;
    SELECT id INTO lit FROM asset_state WHERE asset_id = cottage AND state = 'lit';
    IF lit IS NULL THEN
        RAISE EXCEPTION 'LLM-1261 down: the cottage has no lit state';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                    AND (offset_x, offset_y, pair_offset_x) IN ((20, -21, 0), (4, -18, 0))) THEN
        RAISE EXCEPTION 'LLM-1261 down: the cottage''s lit light is neither the turned nor the unturned one';
    END IF;

    UPDATE asset SET door_offset_x = -1
     WHERE id = cottage AND (door_offset_x, door_offset_y) = (0, 1);
    UPDATE asset_state_light SET offset_x = 4, offset_y = -18
     WHERE state_id = lit AND (offset_x, offset_y, pair_offset_x) = (20, -21, 0);

    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = cottage AND (door_offset_x, door_offset_y) = (-1, 1))
       OR NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                       AND (offset_x, offset_y, pair_offset_x) = (4, -18, 0)) THEN
        RAISE EXCEPTION 'LLM-1261 down: the cottage''s door or light is not the unturned one';
    END IF;
END $$;

COMMIT;
