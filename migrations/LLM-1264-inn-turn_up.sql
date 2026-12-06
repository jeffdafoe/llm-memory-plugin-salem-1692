-- LLM-1264: the Inn is turned 15 degrees counterclockwise (seen from above),
-- so it no longer stands at the Tavern's angle. tools/structure-art/inn.py
-- repaints inn.png and inn-door.png about the same anchor (the plan's middle),
-- so the asset's anchor, frames and states do not change.
--
-- Measured against the turned art: the footprint L3 R3 T7 B1, the door tile
-- (-1, 1), the visitors' pin (-3, 2) and the debris slot (36, 50) still hold.
-- The lit state's light pair moves with the art: the lantern by the door is now
-- at (-38, -31) from the anchor (was -52, -37) and the east windows at (26, -8)
-- (were 6, -6), so the pair goes from 30 px each side of (-24, -30) to 32 px
-- each side of (-6, -30).
--
-- Converts only from the LLM-1241 light; a rerun finds the new one and changes
-- nothing; any other light (edited since) fails the migration. A database
-- without the Inn asset is left alone. ENGINE-OWNED data, read at boot.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_light IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    inn_art CONSTANT uuid := 'cc041321-f924-4204-ad41-0e6688cafb0e';
    lit integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = inn_art) THEN
        RETURN;
    END IF;
    SELECT id INTO lit FROM asset_state WHERE asset_id = inn_art AND state = 'lit';
    IF lit IS NULL THEN
        RAISE EXCEPTION 'LLM-1264: the Inn has no lit state';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                    AND (offset_x, offset_y, pair_offset_x) IN ((-24, -30, 30), (-6, -30, 32))) THEN
        RAISE EXCEPTION 'LLM-1264: the Inn''s lit light is not the one LLM-1241 set';
    END IF;
    -- Only from the old light, so a rerun writes nothing. state_id is the
    -- table's primary key: one light per state.
    UPDATE asset_state_light SET offset_x = -6, offset_y = -30, pair_offset_x = 32
     WHERE state_id = lit AND (offset_x, offset_y, pair_offset_x) = (-24, -30, 30);
    IF NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                    AND (offset_x, offset_y, pair_offset_x) = (-6, -30, 32)) THEN
        RAISE EXCEPTION 'LLM-1264: the Inn''s lit light is not as authored';
    END IF;
END $$;

COMMIT;
