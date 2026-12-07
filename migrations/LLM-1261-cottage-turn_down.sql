-- LLM-1261, down: the Ironmaster's Cottage's door tile and light go back to the
-- unturned art's, (-1, 1) and (4, -18). Only from the turned values, so a
-- rerun changes nothing, and a database without the cottage is left alone.
-- The sheet itself is the painter's: repaint with TURN = 0 to match.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_light IN SHARE ROW EXCLUSIVE MODE;

UPDATE asset SET door_offset_x = -1
 WHERE id = 'df8c4075-715e-4750-a9af-1fba98ee7390'
   AND (door_offset_x, door_offset_y) = (0, 1);

UPDATE asset_state_light l SET offset_x = 4, offset_y = -18
  FROM asset_state s
 WHERE s.id = l.state_id
   AND s.asset_id = 'df8c4075-715e-4750-a9af-1fba98ee7390' AND s.state = 'lit'
   AND (l.offset_x, l.offset_y, l.pair_offset_x) = (20, -21, 0);

COMMIT;
