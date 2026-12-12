-- LLM-1309: drop the Red Monastery, the last Tiny Swords structure asset the
-- village no longer uses.
--
-- Jeff (2026-12-12): drop the Red Monastery asset. The Meeting House stood in
-- it until it moved into its own painted building (LLM-1303); nothing stands
-- in it now. Still in use, and kept: Blue Archery Range, Blue Barracks, Blue
-- Castle, Blue Monastery. No code names it; LLM-1303's integration test seeds
-- its own Red Monastery row.
--
-- As LLM-1299 dropped five: the asset's rows (the asset row, its one state,
-- no tags, light or slots) are pinned below as the live catalog had them on
-- 2026-12-12, as a JSON snapshot. village_object, asset_state, asset_slot and
-- the state tags and lights have no foreign key to asset, so a row of a
-- dropped asset would be left pointing at nothing: the migration fails on a
-- placement or a refresh default, on rows that differ from the snapshot (so
-- the down could not put back exactly what was there), and, with the asset
-- gone, on a state or slot still carrying its id. It records the dropped
-- asset with its snapshot in llm1309_dropped_asset, in the same transaction;
-- the down restores from that record only. A fresh database has no Tiny
-- Swords catalog, and a rerun finds the rows gone: both drop nothing and
-- record nothing. Rollback order: this down before LLM-1303's, which puts the
-- Meeting House back in the Red Monastery.
--
-- ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs stop ->
-- migrate -> start.

BEGIN;

CREATE TEMP TABLE llm1309_asset (id uuid PRIMARY KEY, snapshot jsonb NOT NULL) ON COMMIT DROP;
INSERT INTO llm1309_asset VALUES
    ('389b2ebe-9430-4691-9b85-3e64898f19cb', '{"asset": {"id": "389b2ebe-9430-4691-9b85-3e64898f19cb", "name": "Red Monastery", "layer": "objects", "pack_id": "tiny-swords", "z_index": 10, "anchor_x": 0.5, "anchor_y": 0.9, "category": "structure", "interior": false, "fits_slot": null, "created_at": "2026-04-17T15:02:10", "is_passage": false, "is_obstacle": true, "source_file": "red/Monastery.png", "render_scale": 2, "default_state": "default", "door_offset_x": 0, "door_offset_y": 0, "footprint_top": 8, "rotation_algo": "random_per_object", "footprint_left": 4, "stand_offset_x": null, "stand_offset_y": null, "footprint_right": 4, "footprint_bottom": 1, "occupied_min_count": 1, "occupied_night_only": false, "visible_when_inside": false, "transition_spread_seconds": 0}, "slots": [], "states": [{"tags": [], "light": null, "sheet": "/tilesets/tiny-swords/buildings/red/Monastery.png", "src_h": 320, "src_w": 192, "src_x": 0, "src_y": 0, "state": "default", "created_at": "2026-04-17T15:02:10", "frame_rate": 0, "frame_count": 1}]}'::jsonb);   -- Red Monastery

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
    here integer;
BEGIN
    SELECT count(*) INTO bad FROM village_object WHERE asset_id IN (SELECT id FROM llm1309_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1309: % placement(s) of an asset this drops', bad;
    END IF;
    SELECT count(*) INTO bad FROM asset_refresh_default WHERE asset_id IN (SELECT id FROM llm1309_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1309: % refresh default(s) on an asset this drops', bad;
    END IF;

    SELECT count(*) INTO here FROM asset WHERE id IN (SELECT id FROM llm1309_asset);
    IF here = 0 THEN
        -- Nothing to drop. A state or slot left with one of these ids would
        -- point at nothing; refuse rather than delete it unseen.
        IF EXISTS (SELECT 1 FROM asset_state WHERE asset_id IN (SELECT id FROM llm1309_asset))
           OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id IN (SELECT id FROM llm1309_asset)) THEN
            RAISE EXCEPTION 'LLM-1309: a state or slot of an asset this drops, with no asset row';
        END IF;
        RETURN;
    END IF;

    -- Every row as pinned: what the down puts back.
    SELECT count(*) INTO bad
      FROM asset a JOIN llm1309_asset d ON d.id = a.id
     WHERE jsonb_build_object(
            'asset', to_jsonb(a),
            'states', (SELECT coalesce(jsonb_agg((to_jsonb(s) - 'id' - 'asset_id') || jsonb_build_object(
                           'tags', (SELECT coalesce(jsonb_agg(t.tag ORDER BY t.tag), '[]'::jsonb) FROM asset_state_tag t WHERE t.state_id = s.id),
                           'light', (SELECT to_jsonb(l) - 'state_id' FROM asset_state_light l WHERE l.state_id = s.id))
                       ORDER BY s.state), '[]'::jsonb) FROM asset_state s WHERE s.asset_id = a.id),
            'slots', (SELECT coalesce(jsonb_agg(to_jsonb(sl) - 'id' - 'asset_id' ORDER BY sl.slot_name), '[]'::jsonb) FROM asset_slot sl WHERE sl.asset_id = a.id)) IS DISTINCT FROM d.snapshot;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1309: % asset(s) whose rows differ from what the down would restore', bad;
    END IF;

    -- What this drops, with its rows, for the down.
    CREATE TABLE llm1309_dropped_asset (asset_id uuid PRIMARY KEY, snapshot jsonb NOT NULL);
    INSERT INTO llm1309_dropped_asset SELECT id, snapshot FROM llm1309_asset;

    DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (SELECT id FROM llm1309_asset));
    DELETE FROM asset_state_light WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (SELECT id FROM llm1309_asset));
    DELETE FROM asset_slot WHERE asset_id IN (SELECT id FROM llm1309_asset);
    DELETE FROM asset_state WHERE asset_id IN (SELECT id FROM llm1309_asset);
    DELETE FROM asset WHERE id IN (SELECT id FROM llm1309_asset);
END $$;

COMMIT;
