-- LLM-1529: a woodpile is in use or it is gone (Jeff, 2026-12-25), now that the sawmill
-- sells firewood (LLM-1528).
--
-- WHOEVER BUYS WOOD HAS A WOODPILE, and that is what gets refilled. It shows what he has:
-- buying fills it, burning empties it. The wood itself stays in his pack; the pile only
-- shows it, by the tags 'stock-firewood-<number>' (sim/yard_stock.go), as the sawmill's
-- stacks do: full from 3 bundles, low from 1, bare poles at none. Two assets for it, on
-- every database, our own art: "Firewood Pile", and "Furnace Firewood" with the look of the
-- bloomery's pile. Neither is a place to the villagers (no display_name), and neither gives
-- wood by itself.
--
-- THE REST ONLY WHERE THE SAWMILL HAS ITS SAWYER, so it comes in the same deploy as
-- LLM-1528c or after it.
--   * One pile each beside the Inn, the Tavern, the General Store and the Bloomery, for
--     whoever owns the place and keeps a buy line for firewood: Hannah Boggs, John Ellis,
--     Josiah Thorne and Malcolm Reid.
--   * Three free piles go, each of which gave up to 10 bundles a day for nothing: Ezekiel
--     Crane's in the village; the old Furnace Wood Pile, that nobody took from; and one of
--     Joseph Scott's two by the Mill. HE KEEPS THE OTHER (Jeff): its 10 a day are more than
--     he took from both, and without wood to sell he would be about 30 coins a week short.
--   * Ezekiel no longer gathers firewood to sell. He keeps what he has. He needs none:
--     nothing that he makes takes wood, and a home's fire burns none (sim/home_fire.go).
--
-- What a "Wood Pile (Large)" gets when it is placed (asset_refresh_default) is left as it
-- is: a village without a sawmill has no other wood.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent: a
-- rerun writes the catalog back as authored and puts no second pile anywhere.

BEGIN;

LOCK TABLE actor_attribute, asset, asset_state, asset_state_tag, object_refresh, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    pile    CONSTANT uuid := 'cc30f31c-84fb-5f67-bf9d-c7a0f218aa6d';
    furnace CONSTANT uuid := '39f82cee-07f6-58c1-ac66-bb40f82161dd';
    free    CONSTANT uuid[] := ARRAY['a3466561-f9e2-45b8-a4a0-61dd6fd0f6ba', 'e726445c-0495-451b-9b0d-180695681d59', '9db54c39-acea-4d85-9ebf-69241fdc1a02']::uuid[];
    mill    CONSTANT uuid := '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
    gen bigint;
BEGIN
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT id, name, 'prop', 'default', anchor_x, anchor_y, 'objects', NULL, false, NULL,
           NULL, 'random_per_object', 0, false, false, 10, 0, 0, 0, 0, NULL, NULL, false, NULL, NULL, 1, false, 1
      FROM (VALUES (pile, 'Firewood Pile', 0.5::double precision, 0.85::double precision),
                   (furnace, 'Furnace Firewood', 23.0::double precision / 52, 28.0::double precision / 40)) a (id, name, anchor_x, anchor_y)
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state, anchor_x = EXCLUDED.anchor_x,
           anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle, render_scale = EXCLUDED.render_scale;
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT a.id, s.state, a.sheet, s.k * a.w, 0, a.w, a.h, 1, 0
      FROM (VALUES (pile, 'res://assets/trees/wood-pile.png', 64, 64), (furnace, 'res://assets/trees/bloomery_woodpile.png', 52, 40)) a (id, sheet, w, h)
     CROSS JOIN (VALUES ('default', 0), ('low', 1), ('empty', 2)) s (state, k)
     ORDER BY a.sheet, s.k
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
           frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id IN (pile, furnace);
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT id, 'stock-firewood-' || CASE state WHEN 'default' THEN 3 WHEN 'low' THEN 1 ELSE 0 END FROM asset_state WHERE asset_id IN (pile, furnace) AND state IN ('default', 'low', 'empty');

    IF NOT EXISTS (SELECT 1 FROM actor a JOIN village_object o ON o.owner_actor_id = a.id::text JOIN asset s ON s.id = o.asset_id
                    WHERE o.id = mill AND s.name = 'Sawmill' AND a.work_structure_id::text = mill::text) THEN
        RETURN;
    END IF;

    -- The buyers' piles, so many pixels from the place's own spot. snapshot_gen is that of
    -- the last checkpoint, so the next one keeps the rows.
    SELECT last_value INTO gen FROM village_object_snapshot_gen_seq;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, snapshot_gen)
    SELECT p.id, o.x + p.dx, o.y + p.dy, 'home', 'default', '', p.asset_id, o.owner_actor_id, 'closed', gen
      FROM (VALUES ('668dedcc-25da-5c61-bbfd-c2d9a86ec639'::uuid, '019d98af-ac9b-7833-8e03-5a7015bb5b0c'::uuid, pile, 168, 30),        -- the Inn
                   ('10df0b54-3250-534f-8ca2-beaf29b17db9', '019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9', pile, 152, -114),                   -- the Tavern
                   ('f3809be2-ba55-53bb-b566-cfc14d73337a', '019d79ef-d9df-7f74-b155-4b413d04c1bd', pile, -86, -48),                    -- the General Store
                   ('1f9853a7-abfe-5e14-b113-70dee2712cca', 'f8cfa3c4-29f4-495e-aa4e-9a91005acde8', furnace, -110, -3)) p (id, place, asset_id, dx, dy)   -- the Bloomery
      JOIN village_object o ON o.id = p.place
     WHERE EXISTS (SELECT 1 FROM actor_attribute t WHERE t.actor_id::text = o.owner_actor_id AND t.params -> 'restock' @> '[{"item": "firewood", "source": "buy"}]')
    ON CONFLICT (id) DO NOTHING;

    -- A pile is kept as it was the first time, with its stock: a rerun that takes away one
    -- that was put back by hand writes nothing.
    CREATE TABLE IF NOT EXISTS llm1529_removed (what text NOT NULL, key text NOT NULL, row_data jsonb NOT NULL, PRIMARY KEY (what, key));
    INSERT INTO llm1529_removed
    SELECT 'object_refresh', r.id::text, to_jsonb(r) FROM object_refresh r
     WHERE r.object_id = ANY (free) AND NOT EXISTS (SELECT 1 FROM llm1529_removed m WHERE m.what = 'village_object' AND m.key = r.object_id::text);
    -- Whoever owns the village's pile and gathers from it; then the piles, and with them
    -- their stock (ON DELETE CASCADE).
    INSERT INTO llm1529_removed
    SELECT 'actor_attribute', t.actor_id || ' ' || t.slug, to_jsonb(t)
      FROM actor_attribute t JOIN village_object o ON o.owner_actor_id = t.actor_id::text
     WHERE o.id = free[1] AND t.params -> 'restock' @> '[{"item": "firewood", "source": "forage"}]'
    ON CONFLICT DO NOTHING;
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', COALESCE((SELECT jsonb_agg(line ORDER BY n) FROM jsonb_array_elements(t.params -> 'restock') WITH ORDINALITY e (line, n)
                                                                WHERE NOT line @> '{"item": "firewood", "source": "forage"}'), '[]'))
      FROM village_object o
     WHERE o.id = free[1] AND o.owner_actor_id = t.actor_id::text AND t.params -> 'restock' @> '[{"item": "firewood", "source": "forage"}]';
    INSERT INTO llm1529_removed
    SELECT 'village_object', o.id::text, to_jsonb(o) FROM village_object o WHERE o.id = ANY (free)
    ON CONFLICT DO NOTHING;
    DELETE FROM village_object WHERE id = ANY (free);
END $$;

COMMIT;
