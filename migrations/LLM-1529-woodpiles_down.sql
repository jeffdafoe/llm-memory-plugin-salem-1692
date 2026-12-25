-- LLM-1529 down: the buyers' piles and the four assets go, the three free piles stand again
-- and refill, Joseph's is what and where it was, and the smith gathers from his. The line
-- goes back at the end of his list, so whatever changed in it since stays; and not at all
-- if somebody has given him another line for firewood since.

BEGIN;

LOCK TABLE actor_attribute, asset, asset_state, asset_state_tag, object_refresh, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    ours CONSTANT uuid[] := ARRAY['2ff1789a-056e-59d0-ae42-dbb05de88544', '428e05f7-6b48-5930-907c-16a688a4b55c', 'c56d393e-2702-5b6f-8a8e-dad039277714', 'a9fad924-ccc3-5d7b-a793-3e94cddaa91a']::uuid[];
    bad integer;
BEGIN
    IF to_regclass('public.llm1529_removed') IS NOT NULL THEN
        UPDATE village_object o
           SET asset_id = (m.row_data ->> 'asset_id')::uuid, current_state = m.row_data ->> 'current_state', x = (m.row_data ->> 'x')::double precision, y = (m.row_data ->> 'y')::double precision,
               loiter_offset_x = (m.row_data ->> 'loiter_offset_x')::integer, loiter_offset_y = (m.row_data ->> 'loiter_offset_y')::integer
          FROM llm1529_removed m WHERE m.what = 'moved' AND o.id::text = m.key AND o.asset_id = 'a9fad924-ccc3-5d7b-a793-3e94cddaa91a';
    END IF;
    IF to_regclass('public.llm1529_removed') IS NOT NULL THEN
        SELECT count(*) INTO bad FROM village_object o JOIN llm1529_removed m ON m.what = 'placed' AND m.key = o.id::text WHERE o.asset_id <> ALL (ours);
        IF bad > 0 THEN
            RAISE EXCEPTION 'LLM-1529 down: % of its piles have been made into something else', bad;
        END IF;
        DELETE FROM village_object WHERE id::text IN (SELECT key FROM llm1529_removed WHERE what = 'placed');
    END IF;
    SELECT count(*) INTO bad FROM village_object WHERE asset_id = ANY (ours);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1529 down: % other thing(s) in the village use its assets', bad;
    END IF;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = ANY (ours);
    DELETE FROM asset_state WHERE asset_id = ANY (ours);
    DELETE FROM asset WHERE id = ANY (ours);

    IF to_regclass('public.llm1529_removed') IS NULL THEN
        RETURN;
    END IF;
    -- The rows are older than the last checkpoint: bring them up to it, or the next one
    -- would sweep them away. Each table's checkpoints are counted by its own sequence.
    -- Where somebody has put a pile back by hand, his stays as it is, without the old stock.
    DELETE FROM llm1529_removed m USING village_object o
     WHERE (m.what = 'village_object' AND m.key = o.id::text) OR (m.what = 'object_refresh' AND m.row_data ->> 'object_id' = o.id::text);
    INSERT INTO village_object
    SELECT (jsonb_populate_record(NULL::village_object, row_data || jsonb_build_object('snapshot_gen', (SELECT last_value FROM village_object_snapshot_gen_seq)))).*
      FROM llm1529_removed WHERE what = 'village_object';
    INSERT INTO object_refresh OVERRIDING SYSTEM VALUE
    SELECT (jsonb_populate_record(NULL::object_refresh, row_data || jsonb_build_object('snapshot_gen', (SELECT last_value FROM object_refresh_snapshot_gen_seq)))).*
      FROM llm1529_removed WHERE what = 'object_refresh';
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', COALESCE(t.params -> 'restock', '[]')
                 || (SELECT jsonb_agg(line) FROM jsonb_array_elements(m.row_data -> 'params' -> 'restock') line WHERE line @> '{"item": "firewood", "source": "forage"}'))
      FROM llm1529_removed m
     WHERE m.what = 'actor_attribute' AND t.actor_id::text = m.row_data ->> 'actor_id' AND t.slug = m.row_data ->> 'slug'
       AND NOT COALESCE(t.params -> 'restock', '[]') @> '[{"item": "firewood", "source": "forage"}]'
       AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(t.params -> 'restock', '[]')) line
                        WHERE line ->> 'item' = 'firewood' AND NOT (m.row_data -> 'params' -> 'restock') @> jsonb_build_array(line));
    DROP TABLE llm1529_removed;
END $$;

COMMIT;
