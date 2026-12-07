-- LLM-1270 down: shrink village_terrain back to 200 columns by dropping the
-- 20 columns east of old column 199. Converts only the 220x180 grid; a rerun
-- finds 200x180 and changes nothing; any other size fails. The engine and
-- client must go back to MapW / map_width 200 with it. Terrain painted in the
-- 20 columns is lost, and objects placed there are not moved: they end up
-- off the map.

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
    IF (w, h, n) = (200, 180, 200 * 180) THEN
        RETURN;
    END IF;
    IF (w, h, n) <> (220, 180, 220 * 180) THEN
        RAISE EXCEPTION 'LLM-1270: village_terrain is %x% (% bytes), not the 220x180 grid', w, h, n;
    END IF;

    UPDATE village_terrain
       SET width = 200,
           data = (SELECT string_agg(substring(data FROM r * 220 + 1 FOR 200), ''::bytea ORDER BY r)
                     FROM generate_series(0, 179) AS r),
           updated_by = 'LLM-1270 down',
           updated_at = NOW()
     WHERE id = 1;
END $$;

COMMIT;
