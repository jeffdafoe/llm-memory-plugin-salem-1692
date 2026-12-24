-- LLM-1526b down: the 40 western columns go, with whatever was painted on them. Things
-- that stand there keep their place and would lie off the map: move or delete them first.
-- For an engine with MapW 220 and PadX 60.

BEGIN;

LOCK TABLE village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    w integer;
    h integer;
    n integer;
BEGIN
    SELECT width, height, length(data) INTO w, h, n FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (w, h, n) = (220, 180, 220 * 180) THEN
        RETURN;
    END IF;
    IF (w, h, n) <> (260, 180, 260 * 180) THEN
        RAISE EXCEPTION 'LLM-1526b down: village_terrain is %x% (% bytes), not the 260x180 grid', w, h, n;
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE x < -60 * 32) THEN
        RAISE EXCEPTION 'LLM-1526b down: something stands on the western land; move or delete it first';
    END IF;
    IF EXISTS (SELECT 1 FROM actor WHERE current_x < -60) THEN
        RAISE EXCEPTION 'LLM-1526b down: somebody is on the western land';
    END IF;
    UPDATE village_terrain
       SET width = 220, updated_by = 'LLM-1526b down', updated_at = NOW(),
           data = (SELECT string_agg(substring(data FROM r * 260 + 41 FOR 220), ''::bytea ORDER BY r) FROM generate_series(0, 179) AS r)
     WHERE id = 1;
END $$;

COMMIT;
