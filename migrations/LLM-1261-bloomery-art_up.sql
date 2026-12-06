-- LLM-1261: the art for the village's bloomery, its ironmaster's cottage and
-- the bog ore pit, as three catalog assets. Nothing is placed here: the
-- placements, the ironmaster and the recipe come in a later change.
--
-- All three are painted by our own tools, no pack art:
--   * "Bloomery" (235f7d16-…), tools/structure-art/bloomery.py:
--     client/assets/structures/bloomery.png, two 208x192 frames (default,
--     lit) shown at render_scale 1. An open-sided timber shed over a
--     fieldstone furnace, its stack up through the roof, the bellows beside
--     it, the ore heap, firewood, anvil and slag heap in the yard.
--       Anchor: the middle of the shed's ground plan, frame px (103, 142).
--       Footprint L3 R3 T4 B1, measured from the art's solid pixels as the
--       Workshop's was; an obstacle. Door tile (-1, 1), on the footprint's
--       front row before the furnace mouth. The shed is open, so the
--       ironmaster stays in sight while he works: visible_when_inside, with
--       no stand offset (he is drawn on the door tile, at the mouth).
--       Lit state: night-active, its light (#FFA050, radius 150, flicker)
--       at the furnace mouth (-25, -4). Default: day-active.
--       Debris slot before the mouth, clear of the ore heap and the anvil.
--   * "Ironmaster's Cottage" (df8c4075-…), tools/structure-art/
--     ironmaster_cottage.py: client/assets/structures/ironmaster_cottage.png,
--     two 188x164 frames (default, lit) at render_scale 1. A one-room
--     clapboard cottage, a fieldstone chimney outside its east gable, a kale
--     yard before its west end.
--       Anchor: the middle of its ground plan, frame px (106, 124).
--       Footprint L3 R2 T4 B1 from the art; an obstacle. Door tile (-1, 1),
--       on the front row under the door. Lit state: night-active, its light
--       (#FFB872, radius 110, flicker) at the casement (4, -18).
--       Debris slot before the door.
--   * "Bog Ore Pit" (e36933ce-…), tools/landscape-art/bog_ore_pit.py:
--     client/assets/trees/bog_ore_pit.png, two 120x80 frames (stocked, dug)
--     at render_scale 1. Anchor at the pit's middle, frame px (62, 49); no
--     footprint, not an obstacle (the digger stands at it). The two states
--     carry the berry bushes' stock tags, 'berries' on stocked and 'bare' on
--     dug, so berry_state.go shows the ore while the pit has stock to
--     gather and the dug look while it is spent. Its gatherable stock
--     (asset_refresh_default) comes with the placement, not here.
--
-- Everything is checked after it is written; any difference fails the
-- migration.
--
-- ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs
-- stop -> migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bloomery CONSTANT uuid := '235f7d16-af53-474f-a8ce-d5fd868caf2d';
    cottage  CONSTANT uuid := 'df8c4075-715e-4750-a9af-1fba98ee7390';
    pit      CONSTANT uuid := 'e36933ce-6874-42bf-8a8e-79be9432878a';
    bad integer;
BEGIN
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    VALUES (bloomery, 'Bloomery', 'structure', 'default', (103.0 / 208.0)::double precision, (142.0 / 192.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            3, 3, 4, 1, -1, 1,
            true, NULL, NULL, 1, false, 1),
           (cottage, 'Ironmaster''s Cottage', 'structure', 'default', (106.0 / 188.0)::double precision, (124.0 / 164.0)::double precision, 'objects', NULL, false, NULL,
            NULL, 'random_per_object', 0, true, false, 10,
            3, 2, 4, 1, -1, 1,
            false, NULL, NULL, 1, false, 1),
           (pit, 'Bog Ore Pit', 'nature', 'stocked', (62.0 / 120.0)::double precision, (49.0 / 80.0)::double precision, 'objects', NULL, false, NULL,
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

    -- Each asset's two states, and no others.
    CREATE TEMP TABLE llm1261_state (asset_id uuid NOT NULL, state text NOT NULL, sheet text NOT NULL,
                                     src_x integer NOT NULL, src_y integer NOT NULL, src_w integer NOT NULL, src_h integer NOT NULL,
                                     frame_count integer NOT NULL, frame_rate double precision NOT NULL, tag text NOT NULL,
                                     PRIMARY KEY (asset_id, state)) ON COMMIT DROP;
    INSERT INTO llm1261_state VALUES
        (bloomery, 'default', 'res://assets/structures/bloomery.png', 0, 0, 208, 192, 1, 0, 'day-active'),
        (bloomery, 'lit', 'res://assets/structures/bloomery.png', 208, 0, 208, 192, 1, 0, 'night-active'),
        (cottage, 'default', 'res://assets/structures/ironmaster_cottage.png', 0, 0, 188, 164, 1, 0, 'day-active'),
        (cottage, 'lit', 'res://assets/structures/ironmaster_cottage.png', 188, 0, 188, 164, 1, 0, 'night-active'),
        (pit, 'stocked', 'res://assets/trees/bog_ore_pit.png', 0, 0, 120, 80, 1, 0, 'berries'),
        (pit, 'dug', 'res://assets/trees/bog_ore_pit.png', 120, 0, 120, 80, 1, 0, 'bare');

    DELETE FROM asset_state_tag t USING asset_state s
     WHERE s.id = t.state_id AND s.asset_id IN (bloomery, cottage, pit);
    DELETE FROM asset_state_light l USING asset_state s
     WHERE s.id = l.state_id AND s.asset_id IN (bloomery, cottage, pit)
       AND NOT (s.asset_id IN (bloomery, cottage) AND s.state = 'lit');
    DELETE FROM asset_state s
     WHERE s.asset_id IN (bloomery, cottage, pit)
       AND NOT EXISTS (SELECT 1 FROM llm1261_state n WHERE n.asset_id = s.asset_id AND n.state = s.state);
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1261_state
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- The buildings' day and night (the day/night switch flips them,
    -- LLM-1215); the pit's stock tags (berry_state.go).
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, n.tag FROM asset_state s JOIN llm1261_state n ON n.asset_id = s.asset_id AND n.state = s.state;

    -- The lit states' lights: the Bloomery's at its furnace mouth, the
    -- cottage's at its casement.
    INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms, pair_offset_x)
    SELECT s.id, v.color, v.radius, v.energy, v.offset_x, v.offset_y, v.flicker_amplitude, v.flicker_period_ms, 0
      FROM asset_state s
      JOIN (VALUES (bloomery, '#FFA050', 150, 1, -25, -4, 0.18, 900),
                   (cottage, '#FFB872', 110, 1, 4, -18, 0.1, 1500))
           AS v (asset_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms)
        ON v.asset_id = s.asset_id
     WHERE s.state = 'lit'
    ON CONFLICT (state_id) DO UPDATE
       SET color = EXCLUDED.color, radius = EXCLUDED.radius, energy = EXCLUDED.energy,
           offset_x = EXCLUDED.offset_x, offset_y = EXCLUDED.offset_y,
           flicker_amplitude = EXCLUDED.flicker_amplitude, flicker_period_ms = EXCLUDED.flicker_period_ms,
           pair_offset_x = EXCLUDED.pair_offset_x;

    -- Storm debris lands before the Bloomery's mouth and the cottage's door.
    DELETE FROM asset_slot WHERE asset_id IN (bloomery, cottage, pit);
    INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('debris', -24, 46, bloomery), ('debris', 0, 40, cottage);

    -- Checks.
    -- IS NOT DISTINCT FROM, so the NULL offsets compare as authored.
    SELECT count(*) INTO bad FROM asset a
     WHERE (a.id = bloomery AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
                                 a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y,
                                 a.visible_when_inside, a.stand_offset_x, a.stand_offset_y)
            IS NOT DISTINCT FROM ('Bloomery', 'structure', 'default', (103.0 / 208.0)::double precision, (142.0 / 192.0)::double precision, true, 1::double precision,
                                  3, 3, 4, 1, -1, 1, true, NULL::integer, NULL::integer))
        OR (a.id = cottage AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
                                a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y,
                                a.visible_when_inside, a.stand_offset_x, a.stand_offset_y)
            IS NOT DISTINCT FROM ('Ironmaster''s Cottage', 'structure', 'default', (106.0 / 188.0)::double precision, (124.0 / 164.0)::double precision, true, 1::double precision,
                                  3, 2, 4, 1, -1, 1, false, NULL::integer, NULL::integer))
        OR (a.id = pit AND (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.is_obstacle, a.render_scale,
                            a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom, a.door_offset_x, a.door_offset_y,
                            a.visible_when_inside, a.stand_offset_x, a.stand_offset_y)
            IS NOT DISTINCT FROM ('Bog Ore Pit', 'nature', 'stocked', (62.0 / 120.0)::double precision, (49.0 / 80.0)::double precision, false, 1::double precision,
                                  0, 0, 0, 0, NULL::integer, NULL::integer, false, NULL::integer, NULL::integer));
    IF bad <> 3 THEN
        RAISE EXCEPTION 'LLM-1261: the asset rows are not as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state s JOIN llm1261_state n ON n.asset_id = s.asset_id AND n.state = s.state
         WHERE (s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)
               = (n.sheet, n.src_x, n.src_y, n.src_w, n.src_h, n.frame_count, n.frame_rate)) <> 6
       OR (SELECT count(*) FROM asset_state WHERE asset_id IN (bloomery, cottage, pit)) <> 6 THEN
        RAISE EXCEPTION 'LLM-1261: the states are not as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
          JOIN llm1261_state n ON n.asset_id = s.asset_id AND n.state = s.state AND n.tag = t.tag) <> 6
       OR (SELECT count(*) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id
            WHERE s.asset_id IN (bloomery, cottage, pit)) <> 6 THEN
        RAISE EXCEPTION 'LLM-1261: the state tags are not as authored';
    END IF;
    IF (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
         WHERE s.state = 'lit'
           AND ((s.asset_id = bloomery AND (l.color, l.radius, l.offset_x, l.offset_y) = ('#FFA050', 150, -25, -4))
             OR (s.asset_id = cottage AND (l.color, l.radius, l.offset_x, l.offset_y) = ('#FFB872', 110, 4, -18)))) <> 2
       OR (SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
            WHERE s.asset_id IN (bloomery, cottage, pit)) <> 2 THEN
        RAISE EXCEPTION 'LLM-1261: the lights are not one on each building''s lit state, as authored';
    END IF;
    IF (SELECT count(*) FROM asset_slot WHERE asset_id IN (bloomery, cottage, pit)) <> 2
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = bloomery AND slot_name = 'debris' AND offset_x = -24 AND offset_y = 46)
       OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = cottage AND slot_name = 'debris' AND offset_x = 0 AND offset_y = 40) THEN
        RAISE EXCEPTION 'LLM-1261: the debris slots are not as authored';
    END IF;
END $$;

COMMIT;
