-- LLM-1693: the ground of the village that a player has seen. His page draws the rest dark.
--
-- One bit for each tile of an area, row by row from its north-west tile, the lowest bit of a
-- byte first (sim.SeenGround). The area is kept beside the bits, because the land can grow
-- after a row was written.
--
-- The table begins empty on purpose: everybody starts in the dark, also the players who are
-- here already (Jeff, 2026-12-31). The engine writes a row when a player first looks round.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard deploy
-- order).

BEGIN;

CREATE TABLE IF NOT EXISTS public.actor_seen_ground (
    actor_id uuid    PRIMARY KEY REFERENCES public.actor(id) ON DELETE CASCADE,
    corner_x integer NOT NULL,
    corner_y integer NOT NULL,
    width    integer NOT NULL CHECK (width > 0),
    height   integer NOT NULL CHECK (height > 0),
    seen     bytea   NOT NULL,
    CHECK (octet_length(seen) = (width::bigint * height + 7) / 8)
);

COMMIT;
