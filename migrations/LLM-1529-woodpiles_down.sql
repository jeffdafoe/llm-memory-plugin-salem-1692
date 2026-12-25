-- LLM-1529 down: the two piles refill again, and the smith gathers from the village's. The
-- line goes back at the end of his list, so whatever changed in it since stays.

BEGIN;

LOCK TABLE actor_attribute, object_refresh, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    gen bigint;
BEGIN
    IF to_regclass('public.llm1529_removed') IS NULL THEN
        RETURN;
    END IF;
    -- The rows are older than the last checkpoint: bring them up to it, or the next one
    -- would sweep them away. No other pile or bush may be left to read it from.
    SELECT GREATEST((SELECT max(snapshot_gen) FROM object_refresh), (SELECT max(snapshot_gen) FROM village_object), 0) INTO gen;
    INSERT INTO object_refresh OVERRIDING SYSTEM VALUE
    SELECT (jsonb_populate_record(NULL::object_refresh, row_data || jsonb_build_object('snapshot_gen', gen))).*
      FROM llm1529_removed m
     WHERE what = 'object_refresh' AND EXISTS (SELECT 1 FROM village_object WHERE id::text = m.row_data ->> 'object_id')
       AND NOT EXISTS (SELECT 1 FROM object_refresh r WHERE r.object_id::text = m.row_data ->> 'object_id' AND r.gather_item = 'firewood');
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', COALESCE(t.params -> 'restock', '[]')
                 || (SELECT jsonb_agg(line) FROM jsonb_array_elements(m.row_data -> 'params' -> 'restock') line WHERE line @> '{"item": "firewood", "source": "forage"}'))
      FROM llm1529_removed m
     WHERE m.what = 'actor_attribute' AND t.actor_id::text = m.row_data ->> 'actor_id' AND t.slug = m.row_data ->> 'slug'
       AND NOT COALESCE(t.params -> 'restock', '[]') @> '[{"item": "firewood"}]';
    DROP TABLE llm1529_removed;
END $$;

COMMIT;
