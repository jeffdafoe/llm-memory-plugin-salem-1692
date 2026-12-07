-- LLM-1261: the Ironmaster's Cottage is turned 22 degrees counterclockwise
-- (seen from above), so it no longer stands in a diagonal row with Lewis's
-- Workshop and the Bloomery at nearly one angle (Jeff, 2026-12-07: "a diagonal
-- line row of nearly identical looking structures"). The live angles it now
-- differs from: the Bloomery 9 degrees clockwise, the Workshop about 6 and the
-- Inn about 15 counterclockwise. tools/structure-art/ironmaster_cottage.py
-- (TURN) repaints ironmaster_cottage.png about the same anchor, the plan's
-- middle, in the same 188x164 frames, so the asset's anchor, frames and states
-- do not change.
--
-- Measured against the turned art: the footprint L3 R2 T4 B1 and the debris
-- slot (0, 40) still hold. The door's middle is now 13 px left of the anchor
-- (was 24), inside the anchor's own column, so the door tile goes from (-1, 1)
-- to (0, 1). The lit casement's light moves with the art from (4, -18) to
-- (20, -21) from the anchor.
--
-- Converts only from what LLM-1261-bloomery-art set; a rerun finds the new
-- values and changes nothing; anything else (edited since) fails the
-- migration. A database without the cottage asset is left alone. ENGINE-OWNED
-- data, read at boot.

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

    -- The door tile.
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = cottage
                    AND (door_offset_x, door_offset_y) IN ((-1, 1), (0, 1))) THEN
        RAISE EXCEPTION 'LLM-1261: the cottage''s door tile is not the one LLM-1261-bloomery-art set';
    END IF;
    UPDATE asset SET door_offset_x = 0
     WHERE id = cottage AND (door_offset_x, door_offset_y) = (-1, 1);

    -- The lit casement's light. state_id is the table's primary key: one
    -- light per state.
    SELECT id INTO lit FROM asset_state WHERE asset_id = cottage AND state = 'lit';
    IF lit IS NULL THEN
        RAISE EXCEPTION 'LLM-1261: the cottage has no lit state';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                    AND (offset_x, offset_y, pair_offset_x) IN ((4, -18, 0), (20, -21, 0))) THEN
        RAISE EXCEPTION 'LLM-1261: the cottage''s lit light is not the one LLM-1261-bloomery-art set';
    END IF;
    UPDATE asset_state_light SET offset_x = 20, offset_y = -21
     WHERE state_id = lit AND (offset_x, offset_y, pair_offset_x) = (4, -18, 0);

    -- As authored, whichever way the run went.
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = cottage AND (door_offset_x, door_offset_y) = (0, 1)
                    AND (footprint_left, footprint_right, footprint_top, footprint_bottom) = (3, 2, 4, 1)) THEN
        RAISE EXCEPTION 'LLM-1261: the cottage''s door or footprint is not as authored';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                    AND (offset_x, offset_y, pair_offset_x) = (20, -21, 0)) THEN
        RAISE EXCEPTION 'LLM-1261: the cottage''s lit light is not as authored';
    END IF;
END $$;

COMMIT;
