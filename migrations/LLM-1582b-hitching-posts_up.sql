-- LLM-1582: hitching posts at the cider mill, the Inn, the Tavern and the General Store.
--
-- A post is a thing of its own in the catalog, so an operator can put more of them in the
-- village. The engine knows it by its name (engine/sim/hitching_post.go): a team is tied up
-- beside it, on its east or its west side. It blocks the tile it stands on.
--
-- Each of the four stands across the street from its building, on ground where a horse with
-- its cart has room beside it and does not stand in the street (found with the engine's
-- cart search on a copy of the live map, 2026-12-25). x and y below are village tiles. A
-- building that is not in this village, or not near its post any more, gets none: a post
-- left out is no harm, and an operator can place one.
--
-- ENGINE-OWNED tables; deploy.sh runs stop -> migrate -> start. Rerun-safe.

BEGIN;

LOCK TABLE asset, asset_state, village_object IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                   source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                   footprint_left, footprint_right, footprint_top, footprint_bottom,
                   visible_when_inside, occupied_min_count, occupied_night_only, render_scale)
VALUES ('d199aa13-a6ec-5054-9f32-27f4fc97b115', 'Hitching Post', 'prop', 'default', 0.5, 1, 'objects', NULL, false, NULL,
        NULL, 'random_per_object', 0, true, false, 10, 0, 0, 0, 0, false, 1, false, 1)
ON CONFLICT (id) DO UPDATE
   SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
       anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle, render_scale = EXCLUDED.render_scale;

-- The post on the horse cart's sheet (client/scripts/horse_cart_table.gd CART["post"]).
INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
VALUES ('d199aa13-a6ec-5054-9f32-27f4fc97b115', 'default', 'res://assets/horse-cart/horse-cart.png', 81, 133, 12, 44, 1, 0)
ON CONFLICT (asset_id, state) DO UPDATE
   SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h;

DO $$
DECLARE
    gen bigint;
    missing integer;
BEGIN
    CREATE TEMP TABLE llm1582_post (id uuid PRIMARY KEY, building uuid, x integer, y integer) ON COMMIT DROP;
    INSERT INTO llm1582_post VALUES
        ('9b6ffe52-9c3d-535d-a6c1-c3ee5938efc9', '019d98b1-5e4d-73fa-9fd3-21b119c37965', 75, 8),
        ('b2ff99cf-fd0d-5d69-9123-97125cd44b60', '019d98af-ac9b-7833-8e03-5a7015bb5b0c', 67, 23),
        ('4d34c6e6-169e-55aa-a4f4-9cdb301c1519', '019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9', 47, 25),
        ('ed1067c4-65cd-5023-96e6-81f361dfdb74', '019d79ef-d9df-7f74-b155-4b413d04c1bd', 30, 17);
    -- The newest snapshot_gen, so that the first checkpoint keeps the rows. An unnamed
    -- thing has an empty name, never NULL: the engine will not start on one.
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM village_object;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, entry_policy, snapshot_gen)
    SELECT p.id, p.x * 32 + 16, p.y * 32 + 28, 'home', 'default', '', 'd199aa13-a6ec-5054-9f32-27f4fc97b115', 'closed', gen
      FROM llm1582_post p JOIN village_object b ON b.id = p.building
     WHERE abs(floor(b.x / 32) - p.x) <= 14 AND abs(floor(b.y / 32) - p.y) <= 14
       AND NOT EXISTS (SELECT 1 FROM village_object o JOIN asset a ON a.id = o.asset_id
                        WHERE o.attached_to IS NULL AND o.id <> p.id
                          AND p.x BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
                          AND p.y BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom)
    ON CONFLICT (id) DO NOTHING;
    SELECT count(*) INTO missing FROM llm1582_post p WHERE NOT EXISTS (SELECT 1 FROM village_object o WHERE o.id = p.id);
    IF missing > 0 THEN
        RAISE NOTICE 'LLM-1582: % of 4 hitching posts have no place here', missing;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset a JOIN asset_state s ON s.asset_id = a.id AND s.state = a.default_state WHERE a.id = 'd199aa13-a6ec-5054-9f32-27f4fc97b115') THEN
        RAISE EXCEPTION 'LLM-1582: the hitching post has no picture';
    END IF;
END $$;

COMMIT;
