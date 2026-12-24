-- LLM-1526b down: the 40 western columns and the 24 northern rows go, with whatever was
-- painted on them. For an engine with a 220x180 map, PadX 60 and PadY 112. Refuses while
-- something stands or somebody is on the new land.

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
    IF (w, h, n) <> (260, 204, 260 * 204) THEN
        RAISE EXCEPTION 'LLM-1526b down: village_terrain is %x% (% bytes), not the 260x204 grid', w, h, n;
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE x < -60 * 32 OR y < -112 * 32) THEN
        RAISE EXCEPTION 'LLM-1526b down: something stands on the new land; move or delete it first';
    END IF;
    IF EXISTS (SELECT 1 FROM actor WHERE current_x < -60 OR current_y < -112
                  OR (move_destination ->> 'x')::numeric < -60 OR (move_destination ->> 'y')::numeric < -112)
       OR EXISTS (SELECT 1 FROM visitor WHERE position_x < -60 OR position_y < -112) THEN
        RAISE EXCEPTION 'LLM-1526b down: somebody is on the new land, or on the way there';
    END IF;
    UPDATE village_terrain
       SET width = 220, height = 180, updated_by = 'LLM-1526b down', updated_at = NOW(),
           data = (SELECT string_agg(substring(data FROM (r + 24) * 260 + 41 FOR 220), ''::bytea ORDER BY r) FROM generate_series(0, 179) AS r)
     WHERE id = 1;
END $$;

COMMIT;
