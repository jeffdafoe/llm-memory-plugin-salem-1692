-- LLM-1525b down: the shorter Tiny Swords evergreen again. Every placed Hemlock 2
-- and 3 goes back to the first one, the two copies are deleted (with their
-- states, tags and rest default), and the first is Tree 1 again, on the pack's
-- sheets (LLM-1240's snowy one included).

BEGIN;

DO $$
DECLARE
    hemlock CONSTANT uuid := 'd910f138-8137-4be4-a765-c7ca3c541c99';
    copies CONSTANT uuid[] := ARRAY['019e5f00-c401-7a10-9e00-000001525012', '019e5f00-c401-7a10-9e00-000001525013']::uuid[];
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = hemlock) THEN
        RETURN;
    END IF;

    UPDATE village_object SET asset_id = hemlock WHERE asset_id = ANY (copies);
    DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id = ANY (copies));
    DELETE FROM asset_state WHERE asset_id = ANY (copies);
    DELETE FROM asset_refresh_default WHERE asset_id = ANY (copies);
    DELETE FROM asset WHERE id = ANY (copies);

    UPDATE asset
       SET name = 'Tree 1', anchor_x = 0.5, anchor_y = 0.95, render_scale = 2, source_file = 'tree-1.png',
           -- the pack row may be gone from a trimmed catalog
           pack_id = (SELECT id FROM tileset_pack WHERE id = 'tiny-swords')
     WHERE id = hemlock;
    UPDATE asset_state
       SET sheet = CASE state WHEN 'default' THEN '/tilesets/tiny-swords/resources/trees/tree-1.png'
                              ELSE '/tilesets/tiny-swords/resources/trees/tree-1-winter-snowy.png' END,
           src_x = 0, src_y = 0, src_w = 192, src_h = 256, frame_count = 8, frame_rate = 8
     WHERE asset_id = hemlock AND state IN ('default', 'winter-snowy');

    -- Exactly the two looks it had, each with its tags.
    IF EXISTS (
        (SELECT * FROM (VALUES
            ('default',      '/tilesets/tiny-swords/resources/trees/tree-1.png',              0, 0, 192, 256, 8, 8::double precision, ''),
            ('winter-snowy', '/tilesets/tiny-swords/resources/trees/tree-1-winter-snowy.png', 0, 0, 192, 256, 8, 8::double precision, 'season-winter-snowy')
         ) AS want(state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate, tags)
         EXCEPT
         SELECT s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate,
                (SELECT coalesce(string_agg(t.tag, ',' ORDER BY t.tag), '') FROM asset_state_tag t WHERE t.state_id = s.id)
           FROM asset_state s WHERE s.asset_id = hemlock)
    ) OR (SELECT count(*) FROM asset_state WHERE asset_id = hemlock) <> 2 THEN
        RAISE EXCEPTION 'LLM-1525b down: Tree 1 does not have exactly its two looks back';
    END IF;
END $$;

COMMIT;
