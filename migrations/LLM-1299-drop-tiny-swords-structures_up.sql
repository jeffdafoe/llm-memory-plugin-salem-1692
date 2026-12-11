-- LLM-1299: drop the Tiny Swords structure assets the village no longer uses.
--
-- Jeff (2026-12-11): remove every unused Tiny Swords structure asset. Nothing
-- stands in these five any more:
--   * Red House (Medium), (Small), (Tiny): the homes moved into our own
--     painted houses (LLM-1278; LLM-1275 and LLM-1246, the Workshop; LLM-1259);
--   * Black House (Medium): the Tavern's old art (LLM-1224, LLM-1215);
--   * Yellow Tower: the Mill's old art (LLM-1258).
-- The Blue Houses go in LLM-1295. Still in use, and kept: Blue Archery Range,
-- Blue Barracks, Blue Castle, Blue Monastery, Red Monastery. No code names
-- these five; the room plans in engine/sim/roomlayout/layouts.json keep the
-- Red House names, so rolling the older migrations back still finds a room.
--
-- Each asset's rows (the asset row, its states with their tags and light, its
-- slots) are pinned below as the live catalog had them on 2026-12-11, as a
-- JSON snapshot. village_object, asset_state, asset_slot and the state tags
-- and lights have no foreign key to asset, so a row of a dropped asset would be
-- left pointing at nothing: the migration fails on a placement or a refresh
-- default, on a partial set, on any asset whose rows differ from its snapshot
-- (so the down could not put back exactly what was there), and, with none of
-- the five present, on a state or slot still carrying one of their ids. It
-- records each dropped asset with its snapshot in llm1299_dropped_asset, in
-- the same transaction; the down restores from that record only. A fresh
-- database has no Tiny Swords catalog, and a rerun finds the rows gone: both
-- drop nothing and record nothing.
--
-- ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs stop ->
-- migrate -> start.

BEGIN;

CREATE TEMP TABLE llm1299_asset (id uuid PRIMARY KEY, snapshot jsonb NOT NULL) ON COMMIT DROP;
INSERT INTO llm1299_asset VALUES
    ('b967fd3a-05ca-46e1-a84b-ea8226b72b6b', '{"asset": {"id": "b967fd3a-05ca-46e1-a84b-ea8226b72b6b", "name": "Black House (Medium)", "layer": "objects", "pack_id": "tiny-swords", "z_index": 10, "anchor_x": 0.5, "anchor_y": 0.9, "category": "structure", "interior": false, "fits_slot": null, "created_at": "2026-04-17T15:09:00", "is_passage": false, "is_obstacle": true, "source_file": "black/House2.png", "render_scale": 2, "default_state": "default", "door_offset_x": -2, "door_offset_y": -1, "footprint_top": 6, "rotation_algo": "random_per_object", "footprint_left": 3, "stand_offset_x": null, "stand_offset_y": null, "footprint_right": 4, "footprint_bottom": 0, "occupied_min_count": 1, "occupied_night_only": false, "visible_when_inside": false, "transition_spread_seconds": 0}, "slots": [{"offset_x": -60, "offset_y": 0, "slot_name": "debris"}], "states": [{"tags": ["day-active"], "light": null, "sheet": "/tilesets/tiny-swords/buildings/black/House2.png", "src_h": 192, "src_w": 128, "src_x": 0, "src_y": 0, "state": "default", "created_at": "2026-04-17T15:09:00", "frame_rate": 0, "frame_count": 1}, {"tags": ["night-active"], "light": {"color": "#FFB872", "energy": 1, "radius": 160, "offset_x": 0, "offset_y": -64, "pair_offset_x": 0, "flicker_amplitude": 0.1, "flicker_period_ms": 1500}, "sheet": "/tilesets/tiny-swords/buildings/black/House2.png", "src_h": 192, "src_w": 128, "src_x": 0, "src_y": 0, "state": "lit", "created_at": "2026-04-25T00:18:08", "frame_rate": 0, "frame_count": 1}]}'::jsonb),   -- Black House (Medium)
    ('300136f5-9cee-4379-84f6-be10c0d1a6ab', '{"asset": {"id": "300136f5-9cee-4379-84f6-be10c0d1a6ab", "name": "Red House (Medium)", "layer": "objects", "pack_id": "tiny-swords", "z_index": 10, "anchor_x": 0.5, "anchor_y": 0.9, "category": "structure", "interior": false, "fits_slot": null, "created_at": "2026-04-17T15:02:10", "is_passage": false, "is_obstacle": true, "source_file": "red/House2.png", "render_scale": 2, "default_state": "default", "door_offset_x": -2, "door_offset_y": -2, "footprint_top": 6, "rotation_algo": "random_per_object", "footprint_left": 3, "stand_offset_x": null, "stand_offset_y": null, "footprint_right": 3, "footprint_bottom": 0, "occupied_min_count": 1, "occupied_night_only": false, "visible_when_inside": false, "transition_spread_seconds": 0}, "slots": [], "states": [{"tags": [], "light": null, "sheet": "/tilesets/tiny-swords/buildings/red/House2.png", "src_h": 192, "src_w": 128, "src_x": 0, "src_y": 0, "state": "default", "created_at": "2026-04-17T15:02:10", "frame_rate": 0, "frame_count": 1}]}'::jsonb),   -- Red House (Medium)
    ('b24c6666-0830-481d-b502-be827f0c36c2', '{"asset": {"id": "b24c6666-0830-481d-b502-be827f0c36c2", "name": "Red House (Small)", "layer": "objects", "pack_id": "tiny-swords", "z_index": 10, "anchor_x": 0.5, "anchor_y": 0.9, "category": "structure", "interior": false, "fits_slot": null, "created_at": "2026-04-17T15:02:10", "is_passage": false, "is_obstacle": true, "source_file": "red/House1.png", "render_scale": 2, "default_state": "default", "door_offset_x": 0, "door_offset_y": -1, "footprint_top": 8, "rotation_algo": "random_per_object", "footprint_left": 3, "stand_offset_x": null, "stand_offset_y": null, "footprint_right": 2, "footprint_bottom": 0, "occupied_min_count": 1, "occupied_night_only": false, "visible_when_inside": false, "transition_spread_seconds": 0}, "slots": [{"offset_x": 0, "offset_y": 0, "slot_name": "debris"}], "states": [{"tags": [], "light": null, "sheet": "/tilesets/tiny-swords/buildings/red/House1.png", "src_h": 192, "src_w": 128, "src_x": 0, "src_y": 0, "state": "default", "created_at": "2026-04-17T15:02:10", "frame_rate": 0, "frame_count": 1}]}'::jsonb),   -- Red House (Small)
    ('ab251803-5fda-41da-b7fc-8c16cb2d83ce', '{"asset": {"id": "ab251803-5fda-41da-b7fc-8c16cb2d83ce", "name": "Red House (Tiny)", "layer": "objects", "pack_id": "tiny-swords", "z_index": 10, "anchor_x": 0.5, "anchor_y": 0.9, "category": "structure", "interior": false, "fits_slot": null, "created_at": "2026-04-17T15:02:10", "is_passage": false, "is_obstacle": true, "source_file": "red/House3.png", "render_scale": 2, "default_state": "default", "door_offset_x": 0, "door_offset_y": -8, "footprint_top": 8, "rotation_algo": "random_per_object", "footprint_left": 3, "stand_offset_x": null, "stand_offset_y": null, "footprint_right": 3, "footprint_bottom": 0, "occupied_min_count": 1, "occupied_night_only": false, "visible_when_inside": false, "transition_spread_seconds": 0}, "slots": [], "states": [{"tags": [], "light": null, "sheet": "/tilesets/tiny-swords/buildings/red/House3.png", "src_h": 192, "src_w": 128, "src_x": 0, "src_y": 0, "state": "default", "created_at": "2026-04-17T15:02:10", "frame_rate": 0, "frame_count": 1}]}'::jsonb),   -- Red House (Tiny)
    ('50d047fe-6e0e-4969-85a1-ea8158a3f2d8', '{"asset": {"id": "50d047fe-6e0e-4969-85a1-ea8158a3f2d8", "name": "Yellow Tower", "layer": "objects", "pack_id": "tiny-swords", "z_index": 10, "anchor_x": 0.5, "anchor_y": 0.9, "category": "structure", "interior": false, "fits_slot": null, "created_at": "2026-04-17T15:02:10", "is_passage": false, "is_obstacle": true, "source_file": "yellow/Tower.png", "render_scale": 2, "default_state": "default", "door_offset_x": 0, "door_offset_y": 0, "footprint_top": 15, "rotation_algo": "random_per_object", "footprint_left": 4, "stand_offset_x": null, "stand_offset_y": null, "footprint_right": 3, "footprint_bottom": 0, "occupied_min_count": 1, "occupied_night_only": false, "visible_when_inside": false, "transition_spread_seconds": 0}, "slots": [{"offset_x": 0, "offset_y": 6, "slot_name": "debris"}], "states": [{"tags": [], "light": null, "sheet": "/tilesets/tiny-swords/buildings/yellow/Tower.png", "src_h": 256, "src_w": 128, "src_x": 0, "src_y": 0, "state": "default", "created_at": "2026-04-17T15:02:10", "frame_rate": 0, "frame_count": 1}]}'::jsonb);   -- Yellow Tower

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
    here integer;
BEGIN
    SELECT count(*) INTO bad FROM village_object WHERE asset_id IN (SELECT id FROM llm1299_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1299: % placement(s) of an asset this drops', bad;
    END IF;
    SELECT count(*) INTO bad FROM asset_refresh_default WHERE asset_id IN (SELECT id FROM llm1299_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1299: % refresh default(s) on an asset this drops', bad;
    END IF;

    SELECT count(*) INTO here FROM asset WHERE id IN (SELECT id FROM llm1299_asset);
    IF here NOT IN (0, 5) THEN
        RAISE EXCEPTION 'LLM-1299: only % of the five assets are here', here;
    END IF;
    IF here = 0 THEN
        -- Nothing to drop. A state or slot left with one of these ids would
        -- point at nothing; refuse rather than delete it unseen.
        IF EXISTS (SELECT 1 FROM asset_state WHERE asset_id IN (SELECT id FROM llm1299_asset))
           OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id IN (SELECT id FROM llm1299_asset)) THEN
            RAISE EXCEPTION 'LLM-1299: a state or slot of an asset this drops, with no asset row';
        END IF;
        RETURN;
    END IF;

    -- Every row as pinned: what the down puts back.
    SELECT count(*) INTO bad
      FROM asset a JOIN llm1299_asset d ON d.id = a.id
     WHERE jsonb_build_object(
            'asset', to_jsonb(a),
            'states', (SELECT coalesce(jsonb_agg((to_jsonb(s) - 'id' - 'asset_id') || jsonb_build_object(
                           'tags', (SELECT coalesce(jsonb_agg(t.tag ORDER BY t.tag), '[]'::jsonb) FROM asset_state_tag t WHERE t.state_id = s.id),
                           'light', (SELECT to_jsonb(l) - 'state_id' FROM asset_state_light l WHERE l.state_id = s.id))
                       ORDER BY s.state), '[]'::jsonb) FROM asset_state s WHERE s.asset_id = a.id),
            'slots', (SELECT coalesce(jsonb_agg(to_jsonb(sl) - 'id' - 'asset_id' ORDER BY sl.slot_name), '[]'::jsonb) FROM asset_slot sl WHERE sl.asset_id = a.id)) IS DISTINCT FROM d.snapshot;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1299: % asset(s) whose rows differ from what the down would restore', bad;
    END IF;

    -- What this drops, with its rows, for the down.
    CREATE TABLE llm1299_dropped_asset (asset_id uuid PRIMARY KEY, snapshot jsonb NOT NULL);
    INSERT INTO llm1299_dropped_asset SELECT id, snapshot FROM llm1299_asset;

    DELETE FROM asset_state_tag WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (SELECT id FROM llm1299_asset));
    DELETE FROM asset_state_light WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (SELECT id FROM llm1299_asset));
    DELETE FROM asset_slot WHERE asset_id IN (SELECT id FROM llm1299_asset);
    DELETE FROM asset_state WHERE asset_id IN (SELECT id FROM llm1299_asset);
    DELETE FROM asset WHERE id IN (SELECT id FROM llm1299_asset);
END $$;

COMMIT;
