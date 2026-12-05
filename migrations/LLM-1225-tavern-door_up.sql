-- LLM-1225: the Tavern's door moves to the east end of its front.
--
-- LLM-1224 painted the door at the west end of the front, but the common room
-- (tools/interior-art/tavern.py) has it toward the east, so a player walked in
-- at one end and stood at the other. Jeff (2026-12-05): move it east.
-- tools/tree-art/tavern.py now paints it there; this moves what the engine
-- reads with it:
--   * the Tavern asset's door tile, (-3, 0) -> (1, 1): on the footprint's
--     front row (L3 R4 T7 B1), so the way in and out is from the south, the
--     square (sim.doorExitSide);
--   * the storm debris slot, in front of the new door's left: (-48, 28) ->
--     (-8, 52);
--   * the Tavern placement's visitors' pin, (-4, 1) -> (-1, 2), in the square
--     south-west of the new door, clear of the door's corridor (1, 2);
--   * the torch, off that pin: (1488, 720) -> (1424, 720);
--   * the lit state's light, a pair 40 px each side of (-30, -40) (was 50
--     each side of (-20, -40)): one at the relocated lantern by the door,
--     one at the taproom's windows.
-- The pin and the torch move only from where LLM-1224 left them (a rerun
-- finds them moved already); a pin set to anything else fails the migration,
-- and a torch moved since is left where it is.
--
-- ENGINE-OWNED data (the catalog, village_object), read at boot; deploy.sh
-- runs stop -> migrate -> start. Convergent.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    tavern_art CONSTANT uuid := 'c0931ece-b4ae-4e51-9ba8-a095b7687300';
    tavern     CONSTANT uuid := '019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9';
    torch      CONSTANT uuid := '019d9d15-a920-711b-a921-b561807542d2';
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = tavern_art) THEN
        RAISE EXCEPTION 'LLM-1225: no Tavern asset (LLM-1224 makes it)';
    END IF;
    UPDATE asset SET door_offset_x = 1, door_offset_y = 1 WHERE id = tavern_art;
    UPDATE asset_slot SET offset_x = -8, offset_y = 52 WHERE asset_id = tavern_art AND slot_name = 'debris';
    UPDATE asset_state_light l SET offset_x = -30, offset_y = -40, pair_offset_x = 40
      FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = tavern_art AND s.state = 'lit';

    IF EXISTS (SELECT 1 FROM village_object WHERE id = tavern AND asset_id = tavern_art) THEN
        IF EXISTS (SELECT 1 FROM village_object WHERE id = tavern
                    AND (loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (-4, 1)
                    AND (loiter_offset_x, loiter_offset_y) IS DISTINCT FROM (-1, 2)) THEN
            RAISE EXCEPTION 'LLM-1225: the Tavern''s visitors'' pin is neither where LLM-1224 set it nor where this moves it';
        END IF;
        UPDATE village_object SET loiter_offset_x = -1, loiter_offset_y = 2 WHERE id = tavern;
        UPDATE village_object SET x = 1424, y = 720
         WHERE id = torch AND abs(x - 1488) < 0.01 AND abs(y - 720) < 0.01;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = tavern_art AND door_offset_x = 1 AND door_offset_y = 1) THEN
        RAISE EXCEPTION 'LLM-1225: the Tavern door tile is not (1, 1)';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id = tavern_art AND slot_name = 'debris' AND offset_x = -8 AND offset_y = 52) <> 1 THEN
        RAISE EXCEPTION 'LLM-1225: the Tavern has no debris slot at (-8, 52)';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.asset_id = tavern_art AND s.state = 'lit' AND l.offset_x = -30 AND l.offset_y = -40 AND l.pair_offset_x = 40) <> 1 THEN
        RAISE EXCEPTION 'LLM-1225: the Tavern''s lit light is not the pair at (-30, -40)';
    END IF;
END $$;

COMMIT;
