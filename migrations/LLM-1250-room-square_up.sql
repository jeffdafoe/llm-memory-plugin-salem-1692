-- LLM-1250: where each person stands in a room survives a restart.
--
-- Actor.RoomSquare (LLM-768) was held in memory only, and boot dealt everyone
-- a new square: a player sitting on a chair was put back at the door, and a
-- villager who had moved to another seat went back to the one their id hashes
-- to. Now the checkpoint saves the square, the building and room it is a square
-- of, and the work they are seen at there (LLM-1208), and boot puts each person
-- back on it when it is still theirs to hold (engine room_square.go,
-- placeRoomSquaresOnLoad); otherwise they get a fresh square as before.
--
-- WHAT this adds, all on actor:
--   room_square_x / room_square_y — the square; both NULL for none.
--   room_square_structure_id — the building the square is of: the actor's
--     inside_structure_id when saved, '' with no square. A row whose
--     inside_structure_id was changed by hand while the engine was down no
--     longer matches it, and the loader drops the square (every common room's
--     name is '', so the room name alone cannot tell two buildings apart).
--   room_square_room — the room the square is of: '' for the common room,
--     else the room's name ("hall", "bedroom_2").
--   room_chore — the chore id they are at, '' for none.
--
-- ENGINE-OWNED table; deploy.sh runs stop -> migrate -> start. Every existing
-- row gets no square, which is what boot did to everyone before.
--
-- Rerun-safe: ADD COLUMN IF NOT EXISTS; the CHECK is dropped and added again.

BEGIN;

ALTER TABLE actor ADD COLUMN IF NOT EXISTS room_square_x integer;
ALTER TABLE actor ADD COLUMN IF NOT EXISTS room_square_y integer;
ALTER TABLE actor ADD COLUMN IF NOT EXISTS room_square_structure_id text NOT NULL DEFAULT '';
ALTER TABLE actor ADD COLUMN IF NOT EXISTS room_square_room text NOT NULL DEFAULT '';
ALTER TABLE actor ADD COLUMN IF NOT EXISTS room_chore text NOT NULL DEFAULT '';

-- A square is both coordinates or neither.
ALTER TABLE actor DROP CONSTRAINT IF EXISTS actor_room_square_pair;
ALTER TABLE actor ADD CONSTRAINT actor_room_square_pair
    CHECK ((room_square_x IS NULL) = (room_square_y IS NULL));

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_name = 'actor' AND column_name = 'room_chore') THEN
        RAISE EXCEPTION 'LLM-1250: actor.room_chore missing after ALTER';
    END IF;
END $$;

COMMIT;
