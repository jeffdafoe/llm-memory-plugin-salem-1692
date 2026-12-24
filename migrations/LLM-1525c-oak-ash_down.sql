-- LLM-1525c down: the two round Tiny Swords trees again. Every placed oak and ash
-- goes back to the first of its kind, the four copies are deleted (with their
-- looks, tags and rest default), and the two are Tree 3 and Tree 4 again, with
-- their four looks on the pack's sheets.

BEGIN;

DO $$
DECLARE
    oak CONSTANT uuid := 'f4376700-2b88-4a0e-8d4b-700063068c04';
    ash CONSTANT uuid := 'a726d5fd-a740-4f39-b9f8-dc9651609b09';
    oaks CONSTANT uuid[] := ARRAY['019e5f00-c401-7a10-9e00-000001525022', '019e5f00-c401-7a10-9e00-000001525023']::uuid[];
    ashes CONSTANT uuid[] := ARRAY['019e5f00-c401-7a10-9e00-000001525032', '019e5f00-c401-7a10-9e00-000001525033']::uuid[];
    bad integer;
BEGIN
    UPDATE village_object SET asset_id = oak WHERE asset_id = ANY (oaks);
    UPDATE village_object SET asset_id = ash WHERE asset_id = ANY (ashes);
    DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id = ANY (oaks || ashes));
    DELETE FROM asset_state WHERE asset_id = ANY (oaks || ashes);
    DELETE FROM asset_refresh_default WHERE asset_id = ANY (oaks || ashes);
    DELETE FROM asset WHERE id = ANY (oaks || ashes);

    CREATE TEMP TABLE llm1525c_down ON COMMIT DROP AS
    SELECT t.asset_id, s.state::varchar(30) AS state, ('/tilesets/tiny-swords/resources/trees/' || t.stem || s.suffix || '.png')::varchar(200) AS sheet
      FROM (VALUES (oak, 'tree-3'), (ash, 'tree-4')) AS t(asset_id, stem)
     CROSS JOIN (VALUES ('default', ''), ('autumn', '-autumn'), ('winter', '-winter'), ('winter-snowy', '-winter-snowy')) AS s(state, suffix)
     WHERE EXISTS (SELECT 1 FROM asset WHERE id = t.asset_id);

    UPDATE asset
       SET name = CASE id WHEN oak THEN 'Tree 3' ELSE 'Tree 4' END, anchor_x = 0.5, anchor_y = 0.95, render_scale = 2,
           source_file = CASE id WHEN oak THEN 'tree-3.png' ELSE 'tree-4.png' END,
           -- the pack row may be gone from a trimmed catalog
           pack_id = (SELECT id FROM tileset_pack WHERE id = 'tiny-swords')
     WHERE id IN (oak, ash);

    UPDATE village_object
       SET current_state = CASE WHEN current_state LIKE 'autumn-%' THEN 'autumn' WHEN current_state LIKE 'winter-snowy%' THEN 'winter-snowy' ELSE 'winter' END
     WHERE asset_id IN (oak, ash) AND current_state NOT IN ('default', 'autumn', 'winter', 'winter-snowy');
    DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (oak, ash));
    DELETE FROM asset_state WHERE asset_id IN (oak, ash) AND state NOT IN ('default', 'winter-snowy');
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT asset_id, state, sheet, 0, 0, 192, 192, 8, 8 FROM llm1525c_down
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT id, 'season-' || state FROM asset_state WHERE asset_id IN (oak, ash) AND state <> 'default';

    SELECT count(*) INTO bad FROM (
        SELECT asset_id, state, sheet FROM asset_state WHERE asset_id IN (oak, ash)
        EXCEPT SELECT asset_id, state, sheet FROM llm1525c_down) diff;
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id IN (oak, ash)) <> (SELECT count(*) FROM llm1525c_down) THEN
        RAISE EXCEPTION 'LLM-1525c down: Tree 3 and Tree 4 do not have exactly their four looks back';
    END IF;
END $$;

COMMIT;
