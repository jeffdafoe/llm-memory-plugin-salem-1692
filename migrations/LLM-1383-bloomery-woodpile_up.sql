-- LLM-1383: the Bloomery Woodpile. The split firewood painted into the
-- Bloomery's art is now its own catalog asset, and the ironmaster's own
-- woodpile uses it, set a little west of the shed.
--
-- WHY: the ironmaster's "Furnace Wood Pile" (placed live on 2026-12-17,
-- owned by Malcolm Reid, 4 firewood every 24 h) used the generic Wood Pile
-- (Large) art, a rick of cordwood that did not sit with the shed, and the
-- shed's own art already had a woodpile painted at its west end (Jeff,
-- 2026-12-17). tools/structure-art/bloomery.py now paints the shed without
-- the pile, and paints the pile alone with the same function and colours.
--
-- WHAT THIS DOES:
--   1. The asset "Bloomery Woodpile" (fa2c2ff1-…): a prop with one state,
--      client/assets/trees/bloomery_woodpile.png, one 52x40 frame at
--      render_scale 1, anchor frame px (23, 28), the middle of the pile's
--      ground plan. No footprint and not an obstacle, as Wood Pile (Large):
--      the gatherer stands at it. The values from the art are in
--      tools/structure-art/bloomery_woodpile.json; the painter's --check holds
--      the manifest to the art, and
--      engine/sim/repo/pg/bloomery_woodpile_migration_integration_test.go
--      holds these rows to the manifest.
--   2. Its rest default (asset_refresh_default), the same as Wood Pile
--      (Large)'s: 10 firewood, refilled every 24 h, so a later placement
--      through the engine is gatherable from the start.
--   3. The Furnace Wood Pile (e726445c-…) points at the new asset and moves to
--      world (3251, 271), tile (161, 120): one tile west of the Bloomery's
--      footprint, on grass. Its own stock row (object_refresh: 4 firewood
--      every 24 h), its name and its owner are not touched. Placements are
--      live-only (LLM-514), so this step is guarded on the row existing; a
--      schema-only database has no pile to move.
--
-- Malcolm's firewood restock entry (buy or forage) is not changed here: it
-- is a live tuning (umbilical /restock/set), Jeff's call.
--
-- asset* rows are the catalog, read at boot; village_object is
-- checkpoint-written. deploy.sh runs stop -> migrate -> start, so nothing
-- overwrites this. Do not apply it by hand against a running engine.
-- Convergent: a rerun ends in the same place, and repairs a hand edit of
-- these rows (a pile dragged in the editor is put back).

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object
    IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    woodpile CONSTANT uuid := 'fa2c2ff1-8527-4cee-9a0f-28406c37b3a0';
    pile     CONSTANT uuid := 'e726445c-0495-451b-9b0d-180695681d59';
    pile_x   CONSTANT double precision := 3251;
    pile_y   CONSTANT double precision := 271;
BEGIN
    -- 1. The asset and its one state.
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (woodpile, 'Bloomery Woodpile', 'prop', 'default', 23.0 / 52.0, 28.0 / 40.0, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, false, false, 10,
            0, 0, 0, 0, NULL, NULL,
            false, NULL, NULL, 1, false, 1)
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
           anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, layer = EXCLUDED.layer,
           pack_id = EXCLUDED.pack_id, interior = EXCLUDED.interior, fits_slot = EXCLUDED.fits_slot,
           source_file = EXCLUDED.source_file, rotation_algo = EXCLUDED.rotation_algo,
           transition_spread_seconds = EXCLUDED.transition_spread_seconds, is_obstacle = EXCLUDED.is_obstacle,
           is_passage = EXCLUDED.is_passage, z_index = EXCLUDED.z_index,
           footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
           footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom,
           door_offset_x = EXCLUDED.door_offset_x, door_offset_y = EXCLUDED.door_offset_y,
           visible_when_inside = EXCLUDED.visible_when_inside, stand_offset_x = EXCLUDED.stand_offset_x,
           stand_offset_y = EXCLUDED.stand_offset_y, occupied_min_count = EXCLUDED.occupied_min_count,
           occupied_night_only = EXCLUDED.occupied_night_only, render_scale = EXCLUDED.render_scale;

    -- A hand-added state, tag, light or slot is taken away again: the pile
    -- has one plain state and nothing else. A placement showing a hand-added
    -- state would be left pointing at no state, so that stops the migration.
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = woodpile AND id <> pile AND current_state <> 'default') THEN
        RAISE EXCEPTION 'LLM-1383: a Bloomery Woodpile placement shows a state other than default; set it back first';
    END IF;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = woodpile;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = woodpile;
    DELETE FROM asset_state WHERE asset_id = woodpile AND state <> 'default';
    DELETE FROM asset_slot WHERE asset_id = woodpile;
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    VALUES (woodpile, 'default', 'res://assets/trees/bloomery_woodpile.png', 0, 0, 52, 40, 1, 0)
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- 2. The rest default: Wood Pile (Large)'s firewood row. asset_refresh_default
    -- has no unique key on (asset, item), so it is replaced whole.
    DELETE FROM asset_refresh_default WHERE asset_id = woodpile;
    INSERT INTO asset_refresh_default (asset_id, attribute, amount, available_quantity, max_quantity,
                                       refresh_mode, refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)
    VALUES (woodpile, NULL, 0, 10, 10, 'periodic', 24, NULL, NULL, 'firewood');

    -- 3. The ironmaster's pile, where it stands live. The new asset has only
    -- its 'default' state, so the pile shows that one.
    UPDATE village_object SET asset_id = woodpile, x = pile_x, y = pile_y, current_state = 'default'
     WHERE id = pile AND (asset_id, x, y, current_state) IS DISTINCT FROM (woodpile, pile_x, pile_y, 'default');

    -- Checks: every authored column, read back.
    IF NOT EXISTS (
        SELECT 1 FROM asset
         WHERE id = woodpile
           AND (name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
               IS NOT DISTINCT FROM
               ('Bloomery Woodpile', 'prop', 'default', 23.0 / 52.0, 28.0 / 40.0, 'objects', NULL::text, false, NULL::text,
                NULL::text, 'random_per_object', 0, false, false, 10,
                0, 0, 0, 0, NULL::integer, NULL::integer,
                false, NULL::integer, NULL::integer, 1, false, 1::double precision)) THEN
        RAISE EXCEPTION 'LLM-1383: the Bloomery Woodpile asset row is not as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state WHERE asset_id = woodpile) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_state
                       WHERE asset_id = woodpile AND state = 'default'
                         AND (sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
                             = ('res://assets/trees/bloomery_woodpile.png', 0, 0, 52, 40, 1, 0::double precision))
       OR EXISTS (SELECT 1 FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = woodpile)
       OR EXISTS (SELECT 1 FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = woodpile)
       OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = woodpile) THEN
        RAISE EXCEPTION 'LLM-1383: the Bloomery Woodpile state is not one plain default state, as authored';
    END IF;
    IF (SELECT count(*) FROM asset_refresh_default WHERE asset_id = woodpile) <> 1
       OR NOT EXISTS (SELECT 1 FROM asset_refresh_default
                       WHERE asset_id = woodpile
                         AND (attribute, amount, available_quantity, max_quantity, refresh_mode,
                              refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)
                             IS NOT DISTINCT FROM
                             (NULL::text, 0, 10, 10, 'periodic', 24, NULL::integer, NULL::integer, 'firewood')) THEN
        RAISE EXCEPTION 'LLM-1383: the Bloomery Woodpile rest default is not as authored';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = pile
                AND (asset_id, x, y, current_state) IS DISTINCT FROM (woodpile, pile_x, pile_y, 'default')) THEN
        RAISE EXCEPTION 'LLM-1383: the Furnace Wood Pile is not the Bloomery Woodpile at (3251, 271)';
    END IF;
END $$;

COMMIT;
