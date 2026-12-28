-- LLM-1611: what the land was before each of its last growths, so that one can be taken back.
--
-- The operator's route umbilical/terrain/grow writes a row here in the same transaction as
-- the grown land, and terrain/undo-grow removes it again. The engine keeps the last five.
-- The columns are those of village_terrain.
--
-- An engine from before this does not know the table and leaves it as it is.

BEGIN;

CREATE TABLE IF NOT EXISTS public.village_terrain_growth (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    grown_at timestamptz NOT NULL DEFAULT now(),
    grown_by text NOT NULL,
    corner_x integer NOT NULL,
    corner_y integer NOT NULL,
    width integer NOT NULL,
    height integer NOT NULL,
    data bytea NOT NULL
);

COMMENT ON TABLE public.village_terrain_growth IS 'The land (village_terrain) as it was before each of its last growths, the newest with the highest id (LLM-1611).';

COMMIT;
