-- LLM-971: the Mana Seed and Seliel packs leave the catalog.
--
-- Named after LLM-1071 and not LLM-971 because it must run after LLM-1067 and
-- LLM-1071, the last migrations that move the village off these packs
-- (migrations run in ticket order).
--
-- WHAT THIS DOES:
--   1. Refuses to run while anything in the village still draws one of the
--      packs' sheets: an actor's sprite, a look visitors arrive in (found by
--      name, so worn by nobody now), or any asset state. That is art a
--      migration missed, not art to delete.
--   2. Deletes the character sprites drawn from the packs (their animations go
--      with them). Nobody wears one.
--   3. Takes the packs off our own art, which kept the old pack's id and the
--      name of its sheet when it was repainted in place.
--   4. Deletes the packs, and the packs' name from the two others that were
--      filed under it by mistake.
--   5. Leaves salem_base as the only character rig.
--
-- ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs stop ->
-- migrate -> start. Rerunnable: a second run finds nothing to do.

BEGIN;

CREATE TEMP TABLE llm971_pack ON COMMIT DROP AS
    SELECT id FROM public.tileset_pack
     WHERE id LIKE 'mana-seed%' OR id = 'seliel-village'
        OR id = '11111111-2222-3333-4444-555555555555';  -- a second 'Mana Seed NPC Pack #1'

CREATE TEMP TABLE llm971_sprite ON COMMIT DROP AS
    SELECT id FROM public.npc_sprite
     WHERE sheet LIKE '/tilesets/mana-seed/%' OR sheet LIKE '/tilesets/seliel%'
        OR layers::text LIKE '%/tilesets/mana-seed/%' OR layers::text LIKE '%/tilesets/seliel%'
        OR rig = 'farmer_base';

DO $$
DECLARE
    left_on_packs text;
BEGIN
    SELECT string_agg(what, ', ') INTO left_on_packs FROM (
        SELECT 'actor ' || a.display_name AS what
          FROM public.actor a JOIN llm971_sprite s ON s.id = a.sprite_id
        UNION ALL
        SELECT 'visitor look ' || n.name
          FROM public.npc_sprite n JOIN llm971_sprite s ON s.id = n.id
         WHERE n.name LIKE 'Visitor %'
        UNION ALL
        SELECT DISTINCT 'asset ' || a.name
          FROM public.asset_state st JOIN public.asset a ON a.id = st.asset_id
         WHERE st.sheet LIKE '/tilesets/mana-seed/%' OR st.sheet LIKE '/tilesets/seliel%'
    ) t;
    IF left_on_packs IS NOT NULL THEN
        RAISE EXCEPTION 'LLM-971: still drawn from the packs: %', left_on_packs;
    END IF;
END $$;

DELETE FROM public.npc_sprite WHERE id IN (SELECT id FROM llm971_sprite);

UPDATE public.npc_sprite SET pack_id = NULL WHERE pack_id IN (SELECT id FROM llm971_pack);

UPDATE public.asset
   SET pack_id = NULL,
       source_file = CASE WHEN source_file LIKE 'tools/%' THEN source_file END
 WHERE pack_id IN (SELECT id FROM llm971_pack);

DELETE FROM public.tileset_pack WHERE id IN (SELECT id FROM llm971_pack);

UPDATE public.tileset_pack SET pack_group = NULL, pack_source = NULL WHERE pack_group = 'mana-seed';

ALTER TABLE public.npc_sprite DROP CONSTRAINT IF EXISTS npc_sprite_rig_check;
ALTER TABLE public.npc_sprite ADD CONSTRAINT npc_sprite_rig_check
    CHECK (rig IS NULL OR rig = 'salem_base');

COMMIT;
