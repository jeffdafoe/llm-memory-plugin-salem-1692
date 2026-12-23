-- LLM-1521 down: put the three columns back as they were defined, at the end of
-- the table and empty. The old text is in the database backups from before the
-- up.

BEGIN;

ALTER TABLE public.attribute_definition
    ADD COLUMN IF NOT EXISTS tools jsonb DEFAULT '[]'::jsonb NOT NULL,
    ADD COLUMN IF NOT EXISTS instructions text DEFAULT ''::text NOT NULL,
    ADD COLUMN IF NOT EXISTS behaviors jsonb DEFAULT '[]'::jsonb NOT NULL;

COMMIT;
