-- LLM-1299 down: bring back the Tiny Swords structure assets the up dropped,
-- from what it recorded in llm1299_dropped_asset: each asset row column for
-- column, its states with their tags and light, its slots. Their images are
-- still in the private tiles repo and on the server. Nothing on a database
-- where the up dropped nothing. It refuses if any of those assets, or a state
-- or slot of one, is back already, checks every restored asset against its
-- snapshot, and drops the record. With it run first, the older downs that need
-- these assets (LLM-1215, 1224, 1246, 1258, 1259, 1275, 1278) run as before.

BEGIN;

-- The same locks as the up, before anything is checked, held to the commit.
LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
BEGIN
    IF to_regclass('llm1299_dropped_asset') IS NULL THEN
        RETURN;     -- the up dropped nothing here
    END IF;
    IF EXISTS (SELECT 1 FROM asset WHERE id IN (SELECT asset_id FROM llm1299_dropped_asset))
       OR EXISTS (SELECT 1 FROM asset_state WHERE asset_id IN (SELECT asset_id FROM llm1299_dropped_asset))
       OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id IN (SELECT asset_id FROM llm1299_dropped_asset)) THEN
        RAISE EXCEPTION 'LLM-1299 down: an asset, state or slot it would restore is back already; it would collide';
    END IF;

    INSERT INTO asset
    SELECT (jsonb_populate_record(NULL::asset, d.snapshot->'asset')).* FROM llm1299_dropped_asset d;

    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, created_at, frame_count, frame_rate)
    SELECT d.asset_id, r.state, r.sheet, r.src_x, r.src_y, r.src_w, r.src_h, r.created_at, r.frame_count, r.frame_rate
      FROM llm1299_dropped_asset d
     CROSS JOIN LATERAL jsonb_array_elements(d.snapshot->'states') st
     CROSS JOIN LATERAL jsonb_populate_record(NULL::asset_state, st) r;

    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, tg
      FROM llm1299_dropped_asset d
     CROSS JOIN LATERAL jsonb_array_elements(d.snapshot->'states') st
     CROSS JOIN LATERAL jsonb_array_elements_text(st->'tags') tg
      JOIN asset_state s ON s.asset_id = d.asset_id AND s.state = st->>'state';

    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, r.color, r.radius, r.energy, r.offset_x, r.offset_y, r.flicker_amplitude, r.flicker_period_ms, r.pair_offset_x
      FROM llm1299_dropped_asset d
     CROSS JOIN LATERAL jsonb_array_elements(d.snapshot->'states') st
     CROSS JOIN LATERAL jsonb_populate_record(NULL::asset_state_light, st->'light') r
      JOIN asset_state s ON s.asset_id = d.asset_id AND s.state = st->>'state'
     WHERE jsonb_typeof(st->'light') = 'object';

    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id)
    SELECT r.slot_name, r.offset_x, r.offset_y, d.asset_id
      FROM llm1299_dropped_asset d
     CROSS JOIN LATERAL jsonb_array_elements(d.snapshot->'slots') sl
     CROSS JOIN LATERAL jsonb_populate_record(NULL::asset_slot, sl) r;

    -- Every restored asset exactly as recorded.
    SELECT count(*) INTO bad
      FROM asset a JOIN llm1299_dropped_asset d ON d.asset_id = a.id
     WHERE jsonb_build_object(
            'asset', to_jsonb(a),
            'states', (SELECT coalesce(jsonb_agg((to_jsonb(s) - 'id' - 'asset_id') || jsonb_build_object(
                           'tags', (SELECT coalesce(jsonb_agg(t.tag ORDER BY t.tag), '[]'::jsonb) FROM asset_state_tag t WHERE t.state_id = s.id),
                           'light', (SELECT to_jsonb(l) - 'state_id' FROM asset_state_light l WHERE l.state_id = s.id))
                       ORDER BY s.state), '[]'::jsonb) FROM asset_state s WHERE s.asset_id = a.id),
            'slots', (SELECT coalesce(jsonb_agg(to_jsonb(sl) - 'id' - 'asset_id' ORDER BY sl.slot_name), '[]'::jsonb) FROM asset_slot sl WHERE sl.asset_id = a.id)) IS DISTINCT FROM d.snapshot;
    IF bad > 0 OR (SELECT count(*) FROM asset WHERE id IN (SELECT asset_id FROM llm1299_dropped_asset))
                  <> (SELECT count(*) FROM llm1299_dropped_asset) THEN
        RAISE EXCEPTION 'LLM-1299 down: the restored rows are not as recorded';
    END IF;

    DROP TABLE llm1299_dropped_asset;
END $$;

COMMIT;
