-- LLM-1529 down: the buyers' piles and their two assets go, the three free piles stand
-- again and refill, and the smith gathers from his. The line goes back at the end of his
-- list, so whatever changed in it since stays; and not at all if somebody has given him
-- another line for firewood since.

BEGIN;

LOCK TABLE actor_attribute, asset, asset_state, asset_state_tag, object_refresh, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    ours CONSTANT uuid[] := ARRAY['cc30f31c-84fb-5f67-bf9d-c7a0f218aa6d', '39f82cee-07f6-58c1-ac66-bb40f82161dd']::uuid[];
    bad integer;
BEGIN
    DELETE FROM village_object WHERE id IN ('668dedcc-25da-5c61-bbfd-c2d9a86ec639', '10df0b54-3250-534f-8ca2-beaf29b17db9', 'f3809be2-ba55-53bb-b566-cfc14d73337a', '1f9853a7-abfe-5e14-b113-70dee2712cca');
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
    INSERT INTO village_object
    SELECT (jsonb_populate_record(NULL::village_object, row_data || jsonb_build_object('snapshot_gen', (SELECT last_value FROM village_object_snapshot_gen_seq)))).*
      FROM llm1529_removed WHERE what = 'village_object'
    ON CONFLICT (id) DO NOTHING;
    INSERT INTO object_refresh OVERRIDING SYSTEM VALUE
    SELECT (jsonb_populate_record(NULL::object_refresh, row_data || jsonb_build_object('snapshot_gen', (SELECT last_value FROM object_refresh_snapshot_gen_seq)))).*
      FROM llm1529_removed WHERE what = 'object_refresh'
    ON CONFLICT DO NOTHING;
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
