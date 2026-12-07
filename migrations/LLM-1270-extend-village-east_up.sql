-- LLM-1270: extend village_terrain 20 columns east. Width 200 -> 220.
--
-- The talk box is a drawer in the bottom-right corner of the screen, at least
-- 580 px wide, and the camera stops at the map's east edge, so the east end of
-- the village (the Bloomery side) sat under it. The 20 new columns are all east
-- of the old edge: each row gets 20 copies of its own last tile (old column
-- 199), so the edge's grass and water run on east with no seam.
--
-- PadX stays 60, so world (0,0) is the same tile as before, and placed objects
-- (world-pixel coordinates) do not move. engine/sim/terrain.go MapW and the
-- client's map_width change to 220 in the same change: both refuse a terrain
-- blob of another width.
--
-- Converts only the 200x180 grid; a rerun finds 220x180 and changes nothing;
-- any other size fails the migration. A database with no terrain row is left
-- alone. ENGINE-OWNED data, read at boot.

BEGIN;

LOCK TABLE village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    w integer;
    h integer;
    n integer;
BEGIN
    SELECT width, height, length(data) INTO w, h, n FROM village_terrain WHERE id = 1;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    IF (w, h, n) = (220, 180, 220 * 180) THEN
        RETURN;
    END IF;
    IF (w, h, n) <> (200, 180, 200 * 180) THEN
        RAISE EXCEPTION 'LLM-1270: village_terrain is %x% (% bytes), not the 200x180 grid', w, h, n;
    END IF;

    -- Row r is bytes [r*200, r*200+200) (get_byte is 0-based, substring
    -- 1-based). Each new row = the old row || its last byte repeated 20 times.
    UPDATE village_terrain
       SET width = 220,
           data = (SELECT string_agg(
                              substring(data FROM r * 200 + 1 FOR 200)
                              || decode(repeat(lpad(to_hex(get_byte(data, r * 200 + 199)), 2, '0'), 20), 'hex'),
                              ''::bytea ORDER BY r)
                     FROM generate_series(0, 179) AS r),
           updated_by = 'LLM-1270',
           updated_at = NOW()
     WHERE id = 1;

    IF NOT EXISTS (SELECT 1 FROM village_terrain
                    WHERE id = 1 AND width = 220 AND height = 180 AND length(data) = 220 * 180) THEN
        RAISE EXCEPTION 'LLM-1270: village_terrain is not 220x180 after the extension';
    END IF;
END $$;

COMMIT;
