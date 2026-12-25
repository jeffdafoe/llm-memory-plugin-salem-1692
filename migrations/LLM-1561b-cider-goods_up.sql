-- LLM-1561, part 3: cider and kegs of cider, who buys them, and twenty more apple trees.
--
-- THE GOODS. Ten apples and four hours at the press make one keg; a keg is tapped into
-- twenty mugs in half an hour. Two goods, because the price engine (LLM-1379) reads
-- stock against sales: a winter's store counted as mugs would push the mug's price to
-- its floor. A mug is 2 coins at the mill and 3 at the Inn, the Tavern and the store.
-- The keg's price is pinned at 40 coins, twenty mugs at 2: nobody sells kegs often
-- enough for a market price, and the pin also keeps a mug's price from falling under 2
-- (its makings are a twentieth of a keg). The maker's own policy comes with him, in part 4.
--
-- WHO BUYS. Hannah Boggs, John Ellis (a few: he has his own ale) and Josiah Thorne get a
-- buy line for mugs. Until somebody has cider the engine shows them nothing of it.
--
-- THE ORCHARD. It grows east by twenty trees of the three kinds that stand there, each a
-- copy of an old one: its owner Prudence Ward, its look in this season, its fruit and its
-- regrowth. The field's bare earth grows with it (x 124 to 145, y -22 to -2); the old
-- ground is kept in llm1561b_ground. Her apple line goes from 10 to 40: at 10 she would
-- pick no more than before.
--
-- THE HEAP at the mill shows its owner's apples: the engine reads the state tags
-- 'stock-<good>-<number>' (sim/yard_stock.go), "at least that many".
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent: a
-- rerun writes the goods back as authored, and leaves the trees and the buy lines alone.

BEGIN;

LOCK TABLE actor, actor_attribute, asset, asset_state_tag, item_kind, item_recipe, item_satisfies, object_refresh, setting, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO item_kind (name, display_label, category, sort_order, capabilities, display_label_singular, display_label_plural, description) VALUES
    ('cider', 'Cider', 'drink', 12, '{portable}', 'mug of cider', 'mugs of cider', 'A mug of cider, pressed in the village and drawn from the keg.'),
    ('cider_keg', 'Keg of cider', 'material', 415, '{portable}', 'keg of cider', 'kegs of cider', 'An oak keg of cider with its bung driven home. It fills twenty mugs.')
ON CONFLICT (name) DO UPDATE
   SET display_label = EXCLUDED.display_label, category = EXCLUDED.category, sort_order = EXCLUDED.sort_order, capabilities = EXCLUDED.capabilities,
       display_label_singular = EXCLUDED.display_label_singular, display_label_plural = EXCLUDED.display_label_plural, description = EXCLUDED.description;

-- Better against thirst than ale (4), less than water (8).
INSERT INTO item_satisfies (item_kind, attribute, amount) VALUES ('cider', 'thirst', 6), ('cider', 'hunger', 2)
ON CONFLICT (item_kind, attribute) DO UPDATE SET amount = EXCLUDED.amount;

INSERT INTO item_recipe (output_item, output_qty, rate_qty, rate_per_hours, inputs, wholesale_price, retail_price) VALUES
    ('cider_keg', 1, 1, 4, '[{"item": "apples", "qty": 10}]', 36, 44),
    ('cider', 20, 40, 1, '[{"item": "cider_keg", "qty": 1}]', 2, 3)
ON CONFLICT (output_item) DO UPDATE
   SET output_qty = EXCLUDED.output_qty, rate_qty = EXCLUDED.rate_qty, rate_per_hours = EXCLUDED.rate_per_hours, inputs = EXCLUDED.inputs,
       wholesale_price = EXCLUDED.wholesale_price, retail_price = EXCLUDED.retail_price, updated_at = now();

-- An operator's own override of the keg stays.
INSERT INTO setting (key, value) VALUES ('pricing_overrides', '{"cider_keg":{"pin":40}}')
ON CONFLICT (key) DO UPDATE SET value = ('{"cider_keg":{"pin":40}}'::jsonb || COALESCE(NULLIF(btrim(setting.value), ''), '{}')::jsonb)::text;

INSERT INTO asset_state_tag (state_id, tag)
SELECT s.id, t.tag FROM asset_state s JOIN (VALUES ('empty', 'stock-apples-0'), ('low', 'stock-apples-1'), ('half', 'stock-apples-15'), ('full', 'stock-apples-30')) t (state, tag) ON t.state = s.state
 WHERE s.asset_id = '4a10a8f7-bc02-5dba-ae9f-2c4a814f5fa5'
ON CONFLICT DO NOTHING;

DO $$
DECLARE
    prudence CONSTANT uuid := '019dbcec-1149-7149-8a49-2cdb54680b86';
    line record;
    tile record;
    land bytea;
    wide integer;
    high integer;
    spot integer;
    old integer;
    object_gen bigint;
    refresh_gen bigint;
    n integer;
BEGIN
    -- The buy lines, each on its own keeper by id. A village without them has none.
    FOR line IN SELECT * FROM (VALUES
        ('70419d0c-3668-428c-8bd8-633993c3aa60'::uuid, 'innkeeper', 8),        -- Hannah Boggs, the Inn
        ('019da6b2-7074-7b19-ab19-89b6fc3a29a1'::uuid, 'tavernkeeper', 6),     -- John Ellis, the Tavern
        ('019dcac2-e78a-715e-91b7-101f339b0891'::uuid, 'merchant', 8)          -- Josiah Thorne, the General Store
    ) v (actor, slug, cap) LOOP
        CONTINUE WHEN NOT EXISTS (SELECT 1 FROM actor WHERE id = line.actor);
        UPDATE actor_attribute SET params = jsonb_set(params, '{restock}', COALESCE(params->'restock', '[]') || jsonb_build_array(jsonb_build_object('item', 'cider', 'source', 'buy', 'max', line.cap)))
         WHERE actor_id = line.actor AND slug = line.slug AND NOT COALESCE(params->'restock', '[]') @> '[{"item": "cider"}]';
        IF NOT EXISTS (SELECT 1 FROM actor_attribute WHERE actor_id = line.actor AND slug = line.slug AND params->'restock' @> '[{"item": "cider"}]') THEN
            RAISE EXCEPTION 'LLM-1561: % has no % line to hold the cider', line.actor, line.slug;
        END IF;
    END LOOP;

    CREATE TEMP TABLE llm1561b_tree (id uuid PRIMARY KEY, like_id uuid NOT NULL, x double precision NOT NULL, y double precision NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1561b_tree VALUES
        ('1d6513ee-ea05-56fc-b63c-74e19925f03b', '019da68d-f208-77af-b331-b64de9723109', 4115, -598),
        ('deb90a48-d595-58f8-91f0-19677d765016', '019da68b-e156-776e-a0e4-46c8c3b2f2f5', 4268, -602),
        ('2536730c-d29d-5564-a5af-28081213e9ba', '019da68e-1ac4-75f4-9164-ad6bfb303a5d', 4465, -584),
        ('ba347ae3-cab3-526d-b231-ef8e51b41931', '019da68d-f208-77af-b331-b64de9723109', 4629, -592),
        ('9a6e5e1f-f5f5-5055-8d4d-1dd91f780cce', '019da68e-1ac4-75f4-9164-ad6bfb303a5d', 4108, -474),
        ('bed65767-b75e-5d98-902b-3815e351e756', '019da68d-f208-77af-b331-b64de9723109', 4273, -456),
        ('45ee201b-952f-5d6b-892d-779532484595', '019da68b-e156-776e-a0e4-46c8c3b2f2f5', 4469, -464),
        ('0b5c4dc3-545d-53be-9153-10c8c964d350', '019da68e-1ac4-75f4-9164-ad6bfb303a5d', 4631, -455),
        ('d553e616-68ad-5262-854e-b7eb046095fd', '019da68b-e156-776e-a0e4-46c8c3b2f2f5', 4113, -328),
        ('fa37a9bf-0abb-5b6c-bdfd-34a7a4f91c50', '019da68e-1ac4-75f4-9164-ad6bfb303a5d', 4277, -336),
        ('d35a91c0-6b8e-5963-a246-05a961e62c5a', '019da68d-f208-77af-b331-b64de9723109', 4471, -327),
        ('de0992ab-ec37-508d-8042-737312a76eaa', '019da68b-e156-776e-a0e4-46c8c3b2f2f5', 4617, -339),
        ('90cd52b9-b8ce-52e6-865d-df663032de1a', '019da68d-f208-77af-b331-b64de9723109', 4117, -208),
        ('5f67628c-6ec8-5ea5-a00c-299db4ec4007', '019da68b-e156-776e-a0e4-46c8c3b2f2f5', 4279, -199),
        ('6f691a97-faea-51d9-9bbb-c4b3d57becdf', '019da68e-1ac4-75f4-9164-ad6bfb303a5d', 4457, -211),
        ('a55996c7-b52d-511b-94e5-d64ed5879f35', '019da68d-f208-77af-b331-b64de9723109', 4614, -202),
        ('b384f1b6-fd22-52c1-89a3-5a5950033e1d', '019da68e-1ac4-75f4-9164-ad6bfb303a5d', 4119, -71),
        ('27d19e99-e5af-5492-b49a-bb2189034342', '019da68d-f208-77af-b331-b64de9723109', 4265, -83),
        ('7440582b-697c-5007-9df7-5a131893bf4d', '019da68b-e156-776e-a0e4-46c8c3b2f2f5', 4454, -74),
        ('fca103f2-085e-5ce6-a40a-5e7f862e17d7', '019da68e-1ac4-75f4-9164-ad6bfb303a5d', 4615, -76);
    SELECT count(DISTINCT like_id) INTO n FROM llm1561b_tree t JOIN village_object o ON o.id = t.like_id;
    IF n = 0 OR to_regclass('llm1561b_ground') IS NOT NULL THEN
        RETURN;     -- a village without the orchard, or a rerun
    END IF;
    IF n <> 3 OR (SELECT count(*) FROM llm1561b_tree t JOIN village_object o ON o.id = t.like_id JOIN asset a ON a.id = o.asset_id JOIN object_refresh r ON r.object_id = o.id
                   WHERE o.owner_actor_id::text = prudence::text AND a.name LIKE 'Apple Tree%' AND r.gather_item = 'apples' AND r.max_quantity = 3) <> 20 THEN
        RAISE EXCEPTION 'LLM-1561: the orchard is not as it was: its three pattern trees must be Prudence Ward''s apple trees with one row of fruit each';
    END IF;
    SELECT count(*) INTO n FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL
       AND floor(o.x / 32) - a.footprint_left <= 145 AND floor(o.x / 32) + a.footprint_right >= 124
       AND floor(o.y / 32) - a.footprint_top <= -2 AND floor(o.y / 32) + a.footprint_bottom >= -22;
    IF n > 0 THEN
        RAISE EXCEPTION 'LLM-1561: % other thing(s) stand where the orchard grows', n;
    END IF;

    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1561: the land is % by %, not one this knows', wide, high;
    END IF;
    CREATE TABLE llm1561b_ground (x integer NOT NULL, y integer NOT NULL, was integer NOT NULL, PRIMARY KEY (x, y));
    FOR tile IN SELECT x, y FROM generate_series(124, 145) x, generate_series(-22, -2) y LOOP
        spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
        old := get_byte(land, spot);
        IF old NOT IN (1, 2, 3, 4) THEN
            RAISE EXCEPTION 'LLM-1561: tile (%, %) is %, not open ground', tile.x, tile.y, old;
        ELSIF old IN (2, 3) THEN
            INSERT INTO llm1561b_ground VALUES (tile.x, tile.y, old);
            land := set_byte(land, spot, 1);
        END IF;
    END LOOP;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1561b', updated_at = now() WHERE id = 1;

    -- snapshot_gen rides the newest, so the first checkpoint keeps the rows.
    SELECT max(snapshot_gen) INTO object_gen FROM village_object;
    SELECT max(snapshot_gen) INTO refresh_gen FROM object_refresh;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, snapshot_gen)
    SELECT t.id, t.x, t.y, 'home', o.current_state, o.display_name, o.asset_id, o.owner_actor_id, o.entry_policy, object_gen
      FROM llm1561b_tree t JOIN village_object o ON o.id = t.like_id;
    INSERT INTO object_refresh (object_id, attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, last_refresh_at, gather_item, snapshot_gen)
    SELECT t.id, r.attribute, r.amount, r.available_quantity, r.max_quantity, r.refresh_mode, r.refresh_period_hours, r.last_refresh_at, r.gather_item, refresh_gen
      FROM llm1561b_tree t JOIN object_refresh r ON r.object_id = t.like_id;
    -- Whoever stands where a tree comes steps one tile down.
    UPDATE actor a SET current_y = a.current_y + 1
      FROM llm1561b_tree t WHERE a.inside_structure_id IS NULL AND floor(a.current_x) = floor(t.x / 32) AND floor(a.current_y) = floor(t.y / 32);

    UPDATE actor_attribute SET params = jsonb_set(params, '{restock}', (
               SELECT jsonb_agg(CASE WHEN e->>'item' = 'apples' AND e->>'source' = 'forage' AND e->>'max' = '10' THEN e || '{"max": 40}' ELSE e END ORDER BY i)
                 FROM jsonb_array_elements(params->'restock') WITH ORDINALITY v (e, i)))
     WHERE actor_id = prudence AND slug = 'herbalist' AND params->'restock' @> '[{"item": "apples", "source": "forage"}]';
    IF NOT FOUND THEN
        RAISE EXCEPTION 'LLM-1561: Prudence Ward has no line for picking apples';
    END IF;
END $$;

COMMIT;
