-- LLM-1261: the Bog Ore Pit gets its name.
--
-- The pit was placed in the editor with an empty display name. The engine
-- attributes only named objects (VillageObject.Attributable), so an unnamed
-- pit is invisible to its owner:
--   - SeedOwnedKnownPlaces skips it, and Malcolm Reid never remembers it;
--   - the bog ore forage warrant never fires;
--   - the "## Your bushes to harvest" cue never renders.
-- He owned a full pit and would have stalled once his starting ore was gone.
-- On 2026-12-07 the live fix named it through the umbilical; this migration
-- records it.
--
-- Names the pit only while it is unnamed. A rerun, or a pit renamed since in
-- the editor, writes nothing: any non-empty name is enough. A database
-- without the pit (it was placed live, so a fresh one has none) is left
-- alone.

BEGIN;

DO $$
DECLARE
    pit  constant uuid := '46877000-5e16-4360-9a3f-e579b4d070a0';
    name text;
BEGIN
    SELECT display_name INTO name FROM village_object WHERE id = pit FOR UPDATE;
    IF NOT FOUND THEN
        RAISE NOTICE 'LLM-1261: no Bog Ore Pit % here; nothing to name', pit;
        RETURN;
    END IF;
    IF coalesce(name, '') <> '' THEN
        RAISE NOTICE 'LLM-1261: the pit is already named "%"; left alone', name;
        RETURN;
    END IF;
    UPDATE village_object SET display_name = 'Bog Ore Pit' WHERE id = pit;
    RAISE NOTICE 'LLM-1261: named the pit "Bog Ore Pit"';
END $$;

COMMIT;
