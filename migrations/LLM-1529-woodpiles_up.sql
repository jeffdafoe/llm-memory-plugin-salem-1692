-- LLM-1529: a woodpile is in use or it is gone (Jeff, 2026-12-25), now that the sawmill
-- sells firewood (LLM-1528).
--
-- WHOEVER BUYS WOOD HAS A WOODPILE, and that is what gets refilled. It shows what he has:
-- buying fills it, burning empties it. The wood itself stays in his pack; the pile only
-- shows it, by the tags 'stock-firewood-<number>' (sim/yard_stock.go), as the sawmill's
-- stacks do: full from 3 bundles, low from 1, bare at none. Three kinds, each at its own
-- angle, so that they do not all look the same; our own art, tools/structure-art/woodpiles.py
-- (its --check compares the numbers here with the art). They are obstacles: people walk
-- round them. None is a place to the villagers (no display_name), and none gives wood.
-- A fourth, "Woodpile (Free)", gives wood and shows by the tags 'berries' and 'bare'
-- (sim/berry_state.go) whether there is any on it.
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
--     It keeps its id, its name and its stock, becomes a "Woodpile (Free)" and moves half
--     way to where the other was, tile (97, -67); he takes from it standing before it.
--   * Ezekiel no longer gathers firewood to sell. He keeps what he has. He needs none:
--     nothing that he makes takes wood, and a home's fire burns none (sim/home_fire.go).
--
-- "Wood Pile (Large)" stays in the catalog as it is: a village without a sawmill has its
-- free piles, and the camp has one.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent: a
-- rerun writes the catalog back as authored and puts no second pile anywhere.

BEGIN;

LOCK TABLE actor_attribute, asset, asset_state, asset_state_tag, object_refresh, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    free    CONSTANT uuid[] := ARRAY['a3466561-f9e2-45b8-a4a0-61dd6fd0f6ba', 'e726445c-0495-451b-9b0d-180695681d59', '9db54c39-acea-4d85-9ebf-69241fdc1a02']::uuid[];
    josephs CONSTANT uuid := 'db542217-2f17-4874-83f6-6300e770bf12';
    mill    CONSTANT uuid := '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
    gen bigint;
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1529_asset (id uuid PRIMARY KEY, name text, deep integer, sheet text, anchor_px integer, anchor_py integer, w integer, h integer) ON COMMIT DROP;
    INSERT INTO llm1529_asset VALUES        -- deep: how many rows of tiles it covers behind the first
        ('2ff1789a-056e-59d0-ae42-dbb05de88544', 'Woodpile (Axe)', 1, 'woodpile-axe', 42, 52, 110, 74),
        ('428e05f7-6b48-5930-907c-16a688a4b55c', 'Woodpile (Basket)', 1, 'woodpile-basket', 50, 56, 106, 80),
        ('c56d393e-2702-5b6f-8a8e-dad039277714', 'Woodpile (Saw)', 0, 'woodpile-saw', 46, 40, 112, 59),
        ('a9fad924-ccc3-5d7b-a793-3e94cddaa91a', 'Woodpile (Free)', 1, 'woodpile-basket', 50, 56, 106, 80);
    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT id, name, 'prop', 'default', anchor_px::double precision / w, anchor_py::double precision / h, 'objects', NULL, false, NULL,
           NULL, 'random_per_object', 0, true, false, 10, 1, 1, deep, 0, NULL, NULL, false, NULL, NULL, 1, false, 1
      FROM llm1529_asset
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state, anchor_x = EXCLUDED.anchor_x,
           anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle, footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
           footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom, render_scale = EXCLUDED.render_scale;
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT a.id, s.state, 'res://assets/structures/' || a.sheet || '.png', s.k * a.w, 0, a.w, a.h, 1, 0
      FROM llm1529_asset a CROSS JOIN (VALUES ('default', 0), ('low', 1), ('empty', 2)) s (state, k)
     WHERE a.name <> 'Woodpile (Free)' OR s.state <> 'low'
     ORDER BY a.name, s.k
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
           frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    DELETE FROM asset_state_tag t USING asset_state s, llm1529_asset a WHERE s.id = t.state_id AND s.asset_id = a.id;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE WHEN a.name = 'Woodpile (Free)' THEN CASE s.state WHEN 'default' THEN 'berries' ELSE 'bare' END
                      ELSE 'stock-firewood-' || CASE s.state WHEN 'default' THEN 3 WHEN 'low' THEN 1 ELSE 0 END END
      FROM asset_state s JOIN llm1529_asset a ON a.id = s.asset_id WHERE s.state IN ('default', 'low', 'empty');

    IF NOT EXISTS (SELECT 1 FROM actor a JOIN village_object o ON o.owner_actor_id = a.id::text JOIN asset s ON s.id = o.asset_id
                    WHERE o.id = mill AND s.name = 'Sawmill' AND a.work_structure_id::text = mill::text) THEN
        RETURN;
    END IF;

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

    -- Joseph's pile.
    INSERT INTO llm1529_removed
    SELECT 'moved', o.id::text, to_jsonb(o) FROM village_object o WHERE o.id = josephs AND o.asset_id <> 'a9fad924-ccc3-5d7b-a793-3e94cddaa91a'
    ON CONFLICT DO NOTHING;
    UPDATE village_object SET asset_id = 'a9fad924-ccc3-5d7b-a793-3e94cddaa91a', current_state = 'default', x = 97 * 32 + 16, y = -67 * 32 + 16, loiter_offset_x = 0, loiter_offset_y = 1
     WHERE id = josephs AND asset_id <> 'a9fad924-ccc3-5d7b-a793-3e94cddaa91a';

    -- The buyers' piles, so many pixels from the place's own spot. snapshot_gen is that of
    -- the last checkpoint, so the next one keeps the rows.
    SELECT last_value INTO gen FROM village_object_snapshot_gen_seq;
    CREATE TEMP TABLE llm1529_pile (id uuid PRIMARY KEY, place uuid, asset_id uuid, dx integer, dy integer) ON COMMIT DROP;
    INSERT INTO llm1529_pile VALUES
        ('668dedcc-25da-5c61-bbfd-c2d9a86ec639', '019d98af-ac9b-7833-8e03-5a7015bb5b0c', 'c56d393e-2702-5b6f-8a8e-dad039277714', 123, 56),       -- the Inn
        ('10df0b54-3250-534f-8ca2-beaf29b17db9', '019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9', '2ff1789a-056e-59d0-ae42-dbb05de88544', 162, -126),     -- the Tavern
        ('f3809be2-ba55-53bb-b566-cfc14d73337a', '019d79ef-d9df-7f74-b155-4b413d04c1bd', '428e05f7-6b48-5930-907c-16a688a4b55c', -108, -46),     -- the General Store
        ('1f9853a7-abfe-5e14-b113-70dee2712cca', 'f8cfa3c4-29f4-495e-aa4e-9a91005acde8', '2ff1789a-056e-59d0-ae42-dbb05de88544', -140, 9);       -- the Bloomery
    WITH placed AS (
        INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, snapshot_gen)
        SELECT p.id, o.x + p.dx, o.y + p.dy, 'home', 'default', '', p.asset_id, o.owner_actor_id, 'closed', gen
          FROM llm1529_pile p JOIN village_object o ON o.id = p.place
         WHERE EXISTS (SELECT 1 FROM actor_attribute t WHERE t.actor_id::text = o.owner_actor_id AND t.params -> 'restock' @> '[{"item": "firewood", "source": "buy"}]')
        ON CONFLICT (id) DO NOTHING
        RETURNING id
    )
    INSERT INTO llm1529_removed SELECT 'placed', id::text, '{}' FROM placed ON CONFLICT DO NOTHING;

    -- The five are solid now: none of them may stand in a door or before it, or where
    -- people wait or work; and the tile before its middle must be free of other things.
    SELECT count(*) INTO bad
      FROM village_object p JOIN asset pa ON pa.id = p.asset_id JOIN llm1529_asset mine ON mine.id = pa.id
      JOIN village_object o ON o.id <> p.id AND o.attached_to IS NULL JOIN asset a ON a.id = o.asset_id
     WHERE a.is_obstacle AND floor(p.x / 32) BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
       AND floor(p.y / 32) + pa.footprint_bottom + 1 BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1529: no free ground before % woodpile(s)', bad;
    END IF;
    SELECT count(*) INTO bad
      FROM village_object p JOIN asset pa ON pa.id = p.asset_id JOIN llm1529_asset mine ON mine.id = pa.id
      JOIN village_object o ON o.id <> p.id AND o.attached_to IS NULL JOIN asset a ON a.id = o.asset_id
     CROSS JOIN LATERAL (VALUES
           (a.door_offset_x IS NOT NULL, a.door_offset_x, a.door_offset_x, a.door_offset_y, a.door_offset_y + 1),
           (o.loiter_offset_x IS NOT NULL, o.loiter_offset_x, o.loiter_offset_x, o.loiter_offset_y, o.loiter_offset_y)) g (holds, l, r, t, b)
     WHERE g.holds
       AND floor(o.x / 32) + g.l <= floor(p.x / 32) + pa.footprint_right AND floor(o.x / 32) + g.r >= floor(p.x / 32) - pa.footprint_left
       AND floor(o.y / 32) + g.t <= floor(p.y / 32) + pa.footprint_bottom AND floor(o.y / 32) + g.b >= floor(p.y / 32) - pa.footprint_top;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1529: a woodpile stands in the way of % other thing(s)', bad;
    END IF;
    -- Whoever stands where one comes steps out before it, to that tile.
    UPDATE actor a SET current_x = floor(p.x / 32), current_y = floor(p.y / 32) + pa.footprint_bottom + 1
      FROM village_object p JOIN asset pa ON pa.id = p.asset_id JOIN llm1529_asset mine ON mine.id = pa.id
     WHERE a.inside_structure_id IS NULL
       AND floor(a.current_x) BETWEEN floor(p.x / 32) - pa.footprint_left AND floor(p.x / 32) + pa.footprint_right
       AND floor(a.current_y) BETWEEN floor(p.y / 32) - pa.footprint_top AND floor(p.y / 32) + pa.footprint_bottom;
END $$;

COMMIT;
