-- LLM-1264 down: the Inn's lit light pair back where LLM-1241 put it, 30 px
-- each side of (-24, -30), for the Inn painted at the Tavern's angle. The art
-- itself comes back with the code revert. Converts only from the LLM-1264
-- light; a rerun changes nothing; any other light fails the migration.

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
        RAISE EXCEPTION 'LLM-1264 down: the Inn has no lit state';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                    AND (offset_x, offset_y, pair_offset_x) IN ((-6, -30, 32), (-24, -30, 30))) THEN
        RAISE EXCEPTION 'LLM-1264 down: the Inn''s lit light is not the one LLM-1264 set';
    END IF;
    -- Only from the old light, so a rerun writes nothing. state_id is the
    -- table's primary key: one light per state.
    UPDATE asset_state_light SET offset_x = -24, offset_y = -30, pair_offset_x = 30
     WHERE state_id = lit AND (offset_x, offset_y, pair_offset_x) = (-6, -30, 32);
    IF NOT EXISTS (SELECT 1 FROM asset_state_light WHERE state_id = lit
                    AND (offset_x, offset_y, pair_offset_x) = (-24, -30, 30)) THEN
        RAISE EXCEPTION 'LLM-1264 down: the Inn''s lit light is not as authored';
    END IF;
END $$;

COMMIT;
