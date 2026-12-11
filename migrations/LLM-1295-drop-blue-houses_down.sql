-- LLM-1295 down: bring back the three Blue House assets the up dropped, as
-- the live catalog had them on 2026-12-11: each asset row column for column,
-- its one 'default' state, and the Blue House (Medium)'s debris slot. Their
-- images are still in the private tiles repo and on the server. It restores
-- only what the up recorded in llm1295_dropped_asset (so nothing on a
-- database where the up dropped nothing), fails if any of those rows has come
-- back since, and drops the record.

BEGIN;

-- The same locks as the up, before anything is checked, held to the commit:
-- no other writer can add a row for these ids between the check and the
-- restore.
LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF to_regclass('llm1295_dropped_asset') IS NULL THEN
        RETURN;     -- the up dropped nothing here
    END IF;
    IF (SELECT count(*) FROM llm1295_dropped_asset
         WHERE asset_id IN ('f02d52a7-ac65-4db6-a52a-fec5cdd6385e', '83afc7c9-b201-495a-b9fe-239bdcd5b817', '320aa093-17d4-4ef6-92cd-388de49243cc')) <> 3
       OR (SELECT count(*) FROM llm1295_dropped_asset) <> 3 THEN
        RAISE EXCEPTION 'LLM-1295 down: llm1295_dropped_asset does not record the three Blue Houses';
    END IF;
    IF EXISTS (SELECT 1 FROM asset WHERE id IN (SELECT asset_id FROM llm1295_dropped_asset))
       OR EXISTS (SELECT 1 FROM asset_state WHERE asset_id IN (SELECT asset_id FROM llm1295_dropped_asset))
       OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id IN (SELECT asset_id FROM llm1295_dropped_asset)) THEN
        RAISE EXCEPTION 'LLM-1295 down: a Blue House asset, state or slot is back already; it would collide';
    END IF;

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, created_at, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT v.id::uuid, v.name, 'structure', 'default', 0.5, 0.9, 'objects', '2026-04-15 23:58:10'::timestamp, 'tiny-swords', false, NULL,
           v.source_file, 'random_per_object', 0, true, false, 10,
           v.fl, v.fr, v.ft, v.fb, v.dx, v.dy,
           false, NULL, NULL, 1, false, 2
      FROM (VALUES
        ('f02d52a7-ac65-4db6-a52a-fec5cdd6385e', 'Blue House (Medium)', 'blue/House2.png', 4, 3, 6, 0, -2, -1),
        ('83afc7c9-b201-495a-b9fe-239bdcd5b817', 'Blue House (Small)', 'blue/House1.png', 3, 3, 9, 0, 0, -1),
        ('320aa093-17d4-4ef6-92cd-388de49243cc', 'Blue House (Tiny)', 'blue/House3.png', 3, 3, 8, 0, 0, -8)
           ) AS v(id, name, source_file, fl, fr, ft, fb, dx, dy);

    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, created_at, frame_count, frame_rate)
    SELECT v.asset_id::uuid, 'default', v.sheet, 0, 0, 128, 192, '2026-04-15 23:58:10'::timestamp, 1, 0
      FROM (VALUES
        ('f02d52a7-ac65-4db6-a52a-fec5cdd6385e', '/tilesets/tiny-swords/buildings/blue/House2.png'),
        ('83afc7c9-b201-495a-b9fe-239bdcd5b817', '/tilesets/tiny-swords/buildings/blue/House1.png'),
        ('320aa093-17d4-4ef6-92cd-388de49243cc', '/tilesets/tiny-swords/buildings/blue/House3.png')
           ) AS v(asset_id, sheet);

    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id)
    VALUES ('debris', -60, 0, 'f02d52a7-ac65-4db6-a52a-fec5cdd6385e');

    DROP TABLE llm1295_dropped_asset;
END $$;

COMMIT;
