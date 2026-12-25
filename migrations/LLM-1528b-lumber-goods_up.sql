-- LLM-1528, part 2: boards, firewood out of logs, and boards in the wright's repairs.
--
-- THE GOODS. Two logs and two hours at the saw make four boards; two logs and an hour
-- make six bundles of firewood, which until now had a recipe that took nothing and that
-- nobody used. A log is 2 coins to the sawyer and 3 to others, a board 2 and 3, firewood 1
-- and 2 as before. `log` comes with the forest (LLM-1527); it is written here too, the
-- same, so that this file does not depend on it, and left alone where it is already there.
-- Who makes and buys them comes with the people, in part 3.
--
-- THE REPAIR, only in the village where the Sawmill stands. The wright's paid repair of a
-- business takes 2 boards besides its 5 nails (setting stall_boards_per_repair, which is 0
-- where there is none), and its price goes from 16 to 22, so that he keeps the 6 coins he
-- had for his work. An owner who mends his own badly worn business takes only nails, as
-- before: nobody is stuck for want of a board (the LLM-446 rule).
--
-- THE STACKS of the yard get two more looks, nearly sold out and empty. The engine shows
-- the one that fits what the stack's owner holds, by the tags 'stock-<good>-<number>'
-- (sim/yard_stock.go), "at least that many". Without an owner they are empty.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent:
-- a rerun writes the goods and how they are made back as authored, and leaves a price or a
-- setting that somebody has changed since.

BEGIN;

LOCK TABLE asset_state, asset_state_tag, item_kind, item_recipe, setting, village_object IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO item_kind (name, display_label, category, sort_order, capabilities, display_label_singular, display_label_plural, description)
VALUES ('log', 'Log', 'material', 399, '{portable}', 'log', 'logs',
        'A length of trunk from the western wood, felled and trimmed, ready for the saw.')
ON CONFLICT (name) DO NOTHING;
INSERT INTO item_kind (name, display_label, category, sort_order, capabilities, display_label_singular, display_label_plural, description)
VALUES ('board', 'Board', 'material', 400, '{portable}', 'board', 'boards',
        'A sawn board of oak or pine, straight and an inch thick, for building and mending.')
ON CONFLICT (name) DO UPDATE
   SET display_label = EXCLUDED.display_label, category = EXCLUDED.category, sort_order = EXCLUDED.sort_order, capabilities = EXCLUDED.capabilities,
       display_label_singular = EXCLUDED.display_label_singular, display_label_plural = EXCLUDED.display_label_plural, description = EXCLUDED.description;

INSERT INTO item_recipe (output_item, output_qty, rate_qty, rate_per_hours, inputs, wholesale_price, retail_price) VALUES
    ('log', 1, 1, 1, '[]', 2, 3)
ON CONFLICT (output_item) DO NOTHING;
INSERT INTO item_recipe (output_item, output_qty, rate_qty, rate_per_hours, inputs, wholesale_price, retail_price) VALUES
    ('board', 4, 2, 1, '[{"item": "log", "qty": 2}]', 2, 3)
ON CONFLICT (output_item) DO UPDATE
   SET output_qty = EXCLUDED.output_qty, rate_qty = EXCLUDED.rate_qty, rate_per_hours = EXCLUDED.rate_per_hours, inputs = EXCLUDED.inputs, updated_at = now();
-- Firewood, which a village made from the bare schema does not have yet. Where it is, it
-- keeps its words and its prices.
INSERT INTO item_kind (name, display_label, category, sort_order, capabilities, display_label_singular, display_label_plural, description)
VALUES ('firewood', 'Firewood', 'material', 0, '{portable}', 'bundle of firewood', 'bundles of firewood',
        'Split logs of oak and maple, seasoned dry enough to burn well.')
ON CONFLICT (name) DO NOTHING;
INSERT INTO item_recipe (output_item, output_qty, rate_qty, rate_per_hours, inputs, wholesale_price, retail_price) VALUES
    ('firewood', 6, 6, 1, '[{"item": "log", "qty": 2}]', 1, 2)
ON CONFLICT (output_item) DO UPDATE
   SET output_qty = EXCLUDED.output_qty, rate_qty = EXCLUDED.rate_qty, rate_per_hours = EXCLUDED.rate_per_hours, inputs = EXCLUDED.inputs, updated_at = now();

DO $$
DECLARE
    bad integer;
BEGIN
    -- The looks: full, low and empty lie side by side on each stack's sheet.
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT s.asset_id, k.state, s.sheet, k.n * s.src_w, 0, s.src_w, s.src_h, 1, 0
      FROM asset_state s JOIN asset a ON a.id = s.asset_id CROSS JOIN (VALUES ('low', 1), ('empty', 2)) k (state, n)
     WHERE a.category = 'sawmill' AND s.state = 'default'
     ORDER BY s.asset_id, k.n
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
           frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    DELETE FROM asset_state_tag t USING asset_state s, asset a WHERE s.id = t.state_id AND a.id = s.asset_id AND a.category = 'sawmill' AND t.tag LIKE 'stock-%';
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'stock-' || g.good || '-' || CASE s.state WHEN 'empty' THEN 0 WHEN 'low' THEN 1 ELSE g.many END
      FROM (VALUES ('Log Stack', 'log', 6), ('Board Stack', 'board', 8), ('Firewood Rick', 'firewood', 12)) g (name, good, many)
      JOIN asset a ON a.name = g.name AND a.category = 'sawmill' JOIN asset_state s ON s.asset_id = a.id;
    GET DIAGNOSTICS bad = ROW_COUNT;
    IF bad <> 9 THEN
        RAISE EXCEPTION 'LLM-1528b: % looks of the stacks, want 9', bad;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM village_object WHERE asset_id = '7d0e4b52-1528-5a11-9c01-5a3711d00001') THEN
        RETURN;     -- no sawmill here: a repair takes nails alone
    END IF;
    INSERT INTO setting (key, value) VALUES ('stall_boards_per_repair', '2') ON CONFLICT (key) DO NOTHING;
    UPDATE item_recipe SET retail_price = 22, updated_at = now() WHERE output_item = 'business_repair' AND retail_price = 16;
END $$;

COMMIT;
