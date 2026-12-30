-- LLM-1623: the village eats corn. The crib stands at the head of Moses James's field with
-- 400 of 480 baskets in it, and four trades have lines for what comes out of it.
--
-- THE GOODS. Corn (2 coins) is ground into cornmeal (4 from the mill, 5 in the shop). It has
-- two uses (Jeff, 2026-12-29): Hannah Boggs's journeycakes take it in place of wheat flour,
-- as in 1692, and John Ellis cooks a new dish, hasty pudding, from cornmeal, milk and water.
-- About ten baskets a week are used, so the crib lasts until the next autumn.
--
-- THE PRICES are near wheat's and flour's, so that the cook does not spend less than before
-- and her coins still reach the others. Corn and cornmeal are pinned, as flour is: their
-- shelves hold more than a few days' use, which the price engine (LLM-1379) reads as a glut.
--
-- WHO. Moses James takes corn from the crib as he takes wheat from the field; Joseph Scott
-- buys it from him and grinds it; Josiah Thorne sells the meal in his shop.
--
-- THE CRIB is a store: one row of 'corn' without a period, so nothing comes back by itself
-- (sim/object_refresh.go, spentStore). The harvest fills it, once a year. It carries the tag
-- of its field, so that the field can be handled as one thing later (LLM-1635).
--
-- A village without Moses gets the goods, and keeps its journeycakes as they are. A rerun
-- writes the goods back as authored, adds a line or a crib that is missing, and leaves those
-- that are there as they are, with their stock. Whoever stands where the crib goes steps
-- before it, and a down does not move him back.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE actor, actor_attribute, item_kind, item_recipe, item_satisfies, object_refresh, setting, village_object IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO item_kind (name, display_label, category, sort_order, capabilities, display_label_singular, display_label_plural, description, consume_dwell_narration) VALUES
    ('corn', 'Corn', 'material', 215, '{portable}', 'basket of corn', 'baskets of corn', 'Ears of corn, dried on the stalk and husked, gold with a red one here and there.', NULL),
    ('cornmeal', 'Cornmeal', 'material', 225, '{portable}', 'sack of cornmeal', 'sacks of cornmeal', 'Coarse yellow meal, corn ground at the mill.', NULL),
    ('hasty_pudding', 'Hasty pudding', 'food', 116, '{}', 'bowl of hasty pudding', 'bowls of hasty pudding', 'A bowl of cornmeal boiled thick, with milk poured into the middle.',
     'A bowl of hasty pudding, hot from the pot, the milk pooled in the middle; you settle in to eat.')
ON CONFLICT (name) DO UPDATE
   SET display_label = EXCLUDED.display_label, category = EXCLUDED.category, sort_order = EXCLUDED.sort_order, capabilities = EXCLUDED.capabilities,
       display_label_singular = EXCLUDED.display_label_singular, display_label_plural = EXCLUDED.display_label_plural,
       description = EXCLUDED.description, consume_dwell_narration = EXCLUDED.consume_dwell_narration;

-- As filling as porridge, and eaten as slowly.
INSERT INTO item_satisfies (item_kind, attribute, amount, dwell_amount, dwell_period_minutes, dwell_total_ticks) VALUES ('hasty_pudding', 'hunger', 10, 1, 2, 6)
ON CONFLICT (item_kind, attribute) DO UPDATE
   SET amount = EXCLUDED.amount, dwell_amount = EXCLUDED.dwell_amount, dwell_period_minutes = EXCLUDED.dwell_period_minutes, dwell_total_ticks = EXCLUDED.dwell_total_ticks;

-- Corn is not made by anybody: its row carries the price, as wheat's does.
INSERT INTO item_recipe (output_item, output_qty, rate_qty, rate_per_hours, inputs, boost_state, wholesale_price, retail_price) VALUES
    ('corn', 1, 3, 1, '[]', '[]', 2, 2),
    ('cornmeal', 5, 4, 1, '[{"item": "corn", "qty": 5}]', '[]', 4, 5),
    ('hasty_pudding', 6, 8, 1, '[{"item": "cornmeal", "qty": 2}, {"item": "milk", "qty": 2}, {"item": "water", "qty": 3}]', '[{"state": "hearth_lit", "bonus_qty": 2}]', 3, 4)
ON CONFLICT (output_item) DO UPDATE
   SET output_qty = EXCLUDED.output_qty, rate_qty = EXCLUDED.rate_qty, rate_per_hours = EXCLUDED.rate_per_hours, inputs = EXCLUDED.inputs,
       boost_state = EXCLUDED.boost_state, wholesale_price = EXCLUDED.wholesale_price, retail_price = EXCLUDED.retail_price, updated_at = now();

-- An operator's own override stays.
INSERT INTO setting (key, value) VALUES ('pricing_overrides', '{"corn":{"pin":2},"cornmeal":{"pin":5}}')
ON CONFLICT (key) DO UPDATE SET value = ('{"corn":{"pin":2},"cornmeal":{"pin":5}}'::jsonb || COALESCE(NULLIF(btrim(setting.value), ''), '{}')::jsonb)::text;

DO $$
DECLARE
    moses CONSTANT uuid := '019da6ae-3376-73fc-8872-1cbb3ada1c78';
    crib CONSTANT uuid := '16230000-0000-4000-8000-0000000000c1';
    line record;
    n integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM actor WHERE id = moses) THEN
        RETURN;
    END IF;

    FOR line IN SELECT * FROM (VALUES
        (moses, 'farmer', '{"max": 10, "item": "corn", "source": "forage"}'::jsonb),
        ('019da6b7-a853-79fb-91eb-645e5d9915c1'::uuid, 'merchant', '{"max": 10, "item": "cornmeal", "source": "produce"}'),        -- Joseph Scott, the Mill
        ('019da6b7-a853-79fb-91eb-645e5d9915c1', 'merchant', '{"max": 20, "item": "corn", "source": "buy"}'),
        ('019dcac2-e78a-715e-91b7-101f339b0891', 'merchant', '{"max": 10, "item": "cornmeal", "source": "buy"}'),                  -- Josiah Thorne, the General Store
        ('70419d0c-3668-428c-8bd8-633993c3aa60', 'innkeeper', '{"max": 6, "item": "cornmeal", "source": "buy"}'),                  -- Hannah Boggs, the Inn
        ('019da6b2-7074-7b19-ab19-89b6fc3a29a1', 'tavernkeeper', '{"max": 12, "item": "hasty_pudding", "source": "produce"}'),     -- John Ellis, the Tavern
        ('019da6b2-7074-7b19-ab19-89b6fc3a29a1', 'tavernkeeper', '{"max": 6, "item": "cornmeal", "source": "buy"}')
    ) v (actor, slug, entry) LOOP
        IF NOT EXISTS (SELECT 1 FROM actor_attribute WHERE actor_id = line.actor AND slug = line.slug AND jsonb_typeof(params->'restock') = 'array') THEN
            RAISE EXCEPTION 'LLM-1623: % has no % trade that could take %', line.actor, line.slug, line.entry;
        END IF;
        UPDATE actor_attribute SET params = jsonb_set(params, '{restock}', params->'restock' || jsonb_build_array(line.entry))
         WHERE actor_id = line.actor AND slug = line.slug AND NOT params->'restock' @> jsonb_build_array(jsonb_build_object('item', line.entry->'item'));
    END LOOP;

    UPDATE item_recipe SET inputs = '[{"item": "cornmeal", "qty": 2}, {"item": "water", "qty": 2}]', updated_at = now()
     WHERE output_item = 'journeycake' AND inputs @> '[{"item": "flour", "qty": 2}, {"item": "water", "qty": 2}]' AND jsonb_array_length(inputs) = 2;
    IF NOT FOUND AND NOT EXISTS (SELECT 1 FROM item_recipe WHERE output_item = 'journeycake' AND inputs @> '[{"item": "cornmeal"}]') THEN
        RAISE EXCEPTION 'LLM-1623: a journeycake is not made of 2 flour and 2 water any more';
    END IF;

    IF EXISTS (SELECT 1 FROM village_object WHERE id = crib) THEN
        RETURN;
    END IF;
    -- The crib covers the tiles (-60, -47) to (-57, -46); he takes from it standing before it.
    SELECT count(*) INTO n FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL
       AND floor(o.x / 32) - a.footprint_left <= -57 AND floor(o.x / 32) + a.footprint_right >= -60
       AND floor(o.y / 32) - a.footprint_top <= -46 AND floor(o.y / 32) + a.footprint_bottom >= -47;
    IF n > 0 THEN
        RAISE EXCEPTION 'LLM-1623: % other thing(s) stand where the crib goes', n;
    END IF;
    -- snapshot_gen rides the newest, so the first checkpoint keeps the rows.
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, loiter_offset_x, loiter_offset_y, tags, snapshot_gen)
    VALUES (crib, -58 * 32 + 16, -46 * 32 + 16, 'home', 'fill4', 'Corn Crib', '16230000-0000-4000-8000-000000000004', moses, 'closed', 0, 1,
            '{field:16230000-0000-4000-8000-0000000000f1}', (SELECT max(snapshot_gen) FROM village_object));
    INSERT INTO object_refresh (object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item, snapshot_gen)
    VALUES (crib, 0, 400, 480, 'periodic', NULL, 'corn', (SELECT max(snapshot_gen) FROM object_refresh));
    UPDATE actor SET current_y = -45 WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN -60 AND -57 AND floor(current_y) BETWEEN -47 AND -46;
END $$;

COMMIT;
