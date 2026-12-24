-- LLM-1564 down: the ground from before the woods comes back, the river's and the east
-- road's ends and the striped grass with it, for an engine that does not know terrain 8. Woods painted by hand since then become dark grass. A tile that somebody
-- has painted since as something else keeps its paint. Nobody moves.

BEGIN;

LOCK TABLE village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    land bytea;
BEGIN
    IF to_regclass('llm1564_ground') IS NULL THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM village_terrain WHERE id = 1 AND (width, height, length(data)) <> (260, 204, 260 * 204)) THEN
        RAISE EXCEPTION 'LLM-1564 down: village_terrain is not the 260x204 grid';
    END IF;
    SELECT string_agg(decode(lpad(to_hex(
               CASE WHEN t.now = g.became THEN g.was
                    WHEN t.now = 8 THEN 3
                    ELSE t.now END), 2, '0'), 'hex'), ''::bytea ORDER BY t.tile)
      INTO land
      FROM (SELECT i AS tile, get_byte(v.data, i) AS now FROM village_terrain v, generate_series(0, 260 * 204 - 1) AS i WHERE v.id = 1) AS t
      LEFT JOIN llm1564_ground g ON g.tile = t.tile;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1564 down', updated_at = NOW() WHERE id = 1 AND land IS NOT NULL;
    DROP TABLE llm1564_ground;
END $$;

COMMIT;
