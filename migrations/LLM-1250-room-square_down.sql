-- LLM-1250 down: the room square is no longer saved; boot deals everyone a new
-- square, as before. Manual rollback only; apply with the engine stopped.
--
-- Rerun-safe via IF EXISTS.

BEGIN;

ALTER TABLE actor DROP CONSTRAINT IF EXISTS actor_room_square_pair;
ALTER TABLE actor DROP COLUMN IF EXISTS room_square_x;
ALTER TABLE actor DROP COLUMN IF EXISTS room_square_y;
ALTER TABLE actor DROP COLUMN IF EXISTS room_square_structure_id;
ALTER TABLE actor DROP COLUMN IF EXISTS room_square_room;
ALTER TABLE actor DROP COLUMN IF EXISTS room_chore;

COMMIT;
