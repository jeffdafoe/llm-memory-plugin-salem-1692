-- LLM-1261 slice 3: the ironmaster sets up at the Bloomery.
--
-- Bar iron reached the village only through visiting factors, and their loads
-- thinned from mid-November until the forge ran dry (the ticket has the
-- evidence). Malcolm Reid, a resident ironmaster, now smelts bog ore into bar
-- iron at the Bloomery by the east pond and sells it wholesale to Josiah's
-- General Store, which sells it on to the forge.
--
-- WHAT IS LIVE ALREADY (placed through the umbilical's admin bridge, LLM-1268,
-- on 2026-12-07, so this migration only refers to their ids):
--   * the Bloomery        f8cfa3c4-29f4-495e-aa4e-9a91005acde8 at (3250, 330):
--     a structure, owned by Malcolm, tagged business / wholesaler / bloomery
--     (village_object.tags, the ones the engine reads), entry open;
--   * the Reid Residence  e9ef7763-c980-4174-bab3-b85b92d1fcac at (2960, 380):
--     his cottage, a structure, owned by him, owner-only;
--   * the Bog Ore Pit     46877000-5e16-4360-9a3f-e579b4d070a0 at (3455, 300),
--     owned by him, so only he digs it;
--   * Malcolm Reid        5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f, home the
--     cottage, work the Bloomery, hours 06:00-19:00.
-- Placements and the actor are live-only, like every placement and resident
-- before them (LLM-514): a schema-only database has none of them, so every
-- statement about them below is guarded on the row existing.
--
-- WHAT THIS MIGRATION DOES:
--   1. bog_ore, a new portable material, with a price anchor (1 / 2, firewood's).
--   2. The iron recipe gains its inputs: 2 bog_ore + 1 firewood -> 1 bar iron,
--      one batch per 1.5 h (output_qty 1 at rate 2 per 3 h; CycleDurationSeconds
--      = 3*3600*1/2 = 5400 s). Its price anchor is slice 1's and is not touched.
--      This file is named to sort after slice 1's (ticket, then name).
--   3. The pit's stock: 6 bog ore, refilled to 6 every 6 h. The asset default
--      (asset_refresh_default) so any later pit starts stocked, and the placed
--      pit's own row (object_refresh), which placement through the engine
--      copies from the default but which this pit, placed before the default
--      existed, does not have.
--   4. Malcolm's own stateful agent, zbbs-malcolm-reid (which must exist in
--      llm-memory before this deploys), linked on every up. And ONCE: the role
--      ironmaster, 20 coins added to his purse and a starting kit of 4 bog ore
--      and 2 firewood. The role is the mark that he has had them: it is written
--      in the same statement as the purse and kit, and nothing clears it (not
--      the down, not an unlink), so a re-apply never resets what he has earned
--      or spent, nor issues the kit again.
--   5. His trade, which a re-apply puts right if it was hand-edited: a business
--      owner's manner ("reserved", the smiths' flavour), and his trade list: he
--      makes iron (up to 10 bars), digs bog ore (keeps up to 8), and buys
--      firewood (keeps up to 4).
--   6. Factor iron per visit 10 -> 4 (visitor_factor_iron_units), so the
--      Bloomery carries most of the demand and factors are the backstop. Every
--      up cuts a 10 to 4, a 10 an operator restored after a down included; any
--      other value is the operator's and is left alone.
--
-- WHY THE FACTOR CUT SHIPS WITH THE BLOOMERY: Josiah holds no iron, so nothing
-- on a shelf covers the gap. The cut is safe because Malcolm's starting kit is
-- two whole batches: his first bar can land about 1.5 h after the deploy,
-- without waiting on the pit or a firewood purchase. Factors still bring 4-6
-- bars, and the smaller load also lets a factor's sell errand settle sooner.
--
-- actor, actor_attribute, actor_inventory, object_refresh and setting are
-- checkpoint-written: deploy.sh stops the engine, migrates, then starts it, so
-- this applies with no checkpoint to overwrite it. Do not apply it by hand
-- against a running engine.

BEGIN;

-- 1. bog_ore and its price anchor.
INSERT INTO item_kind
    (name, display_label, display_label_singular, display_label_plural,
     category, sort_order, capabilities, description)
VALUES
    ('bog_ore', 'Bog ore', 'lump of bog ore', 'bog ore',
     'material', 398, '{portable}'::text[],
     'Rust-brown lumps dug from the bog''s edge, the iron in them laid down by the standing water. Smelted with firewood, they give bar iron.')
ON CONFLICT (name) DO UPDATE SET
    display_label          = EXCLUDED.display_label,
    display_label_singular = EXCLUDED.display_label_singular,
    display_label_plural   = EXCLUDED.display_label_plural,
    category               = EXCLUDED.category,
    sort_order             = EXCLUDED.sort_order,
    capabilities           = EXCLUDED.capabilities,
    description            = EXCLUDED.description;

INSERT INTO item_recipe
    (output_item, output_qty, rate_qty, rate_per_hours, inputs,
     wholesale_price, retail_price, boost_inputs, boost_state, speed_inputs)
VALUES
    ('bog_ore', 1, 2, 1, '[]'::jsonb, 1, 2, '[]'::jsonb, '[]'::jsonb, '[]'::jsonb)
ON CONFLICT (output_item) DO UPDATE SET
    output_qty      = EXCLUDED.output_qty,
    rate_qty        = EXCLUDED.rate_qty,
    rate_per_hours  = EXCLUDED.rate_per_hours,
    inputs          = EXCLUDED.inputs,
    wholesale_price = EXCLUDED.wholesale_price,
    retail_price    = EXCLUDED.retail_price,
    boost_inputs    = EXCLUDED.boost_inputs,
    boost_state     = EXCLUDED.boost_state,
    speed_inputs    = EXCLUDED.speed_inputs,
    updated_at      = now();

-- 2. The iron recipe's inputs and rate. Prices, boosts and speed inputs stay as
--    they are.
UPDATE item_recipe
   SET inputs         = '[{"item": "bog_ore", "qty": 2}, {"item": "firewood", "qty": 1}]'::jsonb,
       output_qty     = 1,
       rate_qty       = 2,
       rate_per_hours = 3,
       updated_at     = now()
 WHERE output_item = 'iron';

-- 3. The pit's stock. The asset default first (keyed by asset + gather item).
INSERT INTO asset_refresh_default
    (asset_id, attribute, amount, available_quantity, max_quantity,
     refresh_mode, refresh_period_hours, gather_item)
SELECT 'e36933ce-6874-42bf-8a8e-79be9432878a', NULL, 0, 6, 6, 'periodic', 6, 'bog_ore'
WHERE NOT EXISTS (
    SELECT 1 FROM asset_refresh_default
     WHERE asset_id = 'e36933ce-6874-42bf-8a8e-79be9432878a'
       AND attribute IS NULL AND gather_item = 'bog_ore');

-- The placed pit's own row, full on arrival.
INSERT INTO object_refresh
    (object_id, attribute, amount, available_quantity, max_quantity,
     refresh_mode, refresh_period_hours, last_refresh_at, gather_item)
SELECT '46877000-5e16-4360-9a3f-e579b4d070a0', NULL, 0, 6, 6, 'periodic', 6, now(), 'bog_ore'
WHERE EXISTS (SELECT 1 FROM village_object WHERE id = '46877000-5e16-4360-9a3f-e579b4d070a0')
  AND NOT EXISTS (
    SELECT 1 FROM object_refresh
     WHERE object_id = '46877000-5e16-4360-9a3f-e579b4d070a0'
       AND attribute IS NULL AND gather_item = 'bog_ore');

-- 4. Malcolm's purse and kit, once, marked by his role (see the header).
WITH activated AS (
    UPDATE actor
       SET role  = 'ironmaster',
           coins = coins + 20
     WHERE id = '5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f'
       AND role IS DISTINCT FROM 'ironmaster'
    RETURNING id
)
INSERT INTO actor_inventory (actor_id, item_kind, quantity)
SELECT activated.id, kit.item_kind, kit.quantity
  FROM activated, (VALUES ('bog_ore', 4), ('firewood', 2)) AS kit(item_kind, quantity)
ON CONFLICT (actor_id, item_kind) DO UPDATE
   SET quantity = actor_inventory.quantity + EXCLUDED.quantity;

--    His agent link, on every up. It makes him a stateful NPC at the next load
--    (ClassifyActorKind); deploy.sh restarts the engine after migrating.
UPDATE actor
   SET llm_memory_agent = 'zbbs-malcolm-reid'
 WHERE id = '5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f'
   AND llm_memory_agent IS DISTINCT FROM 'zbbs-malcolm-reid';

-- 5. His trade, upserted, so a re-apply restores a hand-edited list.
INSERT INTO actor_attribute (actor_id, slug, params)
SELECT '5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f', a.slug, a.params
  FROM (VALUES
        ('merchant', '{"restock": [{"item": "iron", "source": "produce", "max": 10}, {"item": "bog_ore", "source": "forage", "max": 8}, {"item": "firewood", "source": "buy", "max": 4}]}'::jsonb),
        ('businessowner', '{"flavor": "reserved"}'::jsonb)
       ) AS a(slug, params)
 WHERE EXISTS (SELECT 1 FROM actor WHERE id = '5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f')
ON CONFLICT (actor_id, slug) DO UPDATE SET params = EXCLUDED.params;

-- 6. Factor iron per visit, from 10 only: an operator's other value is left
--    alone (see the header). The row is live-only
--    (set through the umbilical); a database without it keeps the code default,
--    DefaultVisitorFactorIronUnits.
UPDATE setting SET value = '4'
 WHERE key = 'visitor_factor_iron_units' AND value = '10';

-- Validate. The reference data always; the live rows only on a seeded database
-- (a schema-only one has no actors and skips them). Each check reads the full
-- row it promises, so a half-applied or hand-edited state fails the deploy.
DO $$
DECLARE
    malcolm constant uuid := '5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f';
    pit     constant uuid := '46877000-5e16-4360-9a3f-e579b4d070a0';
    got     text;
BEGIN
    SELECT concat_ws(' ', category, sort_order, capabilities::text) INTO got
      FROM item_kind WHERE name = 'bog_ore';
    IF got IS DISTINCT FROM 'material 398 {portable}' THEN
        RAISE EXCEPTION 'LLM-1261: bog_ore item is %', got;
    END IF;
    -- Rate and inputs only: the prices are slice 1's (LLM-1261-josiah-iron,
    -- which sorts before this file and leaves a drifted price alone).
    SELECT concat_ws(' ', output_qty, rate_qty, rate_per_hours, inputs::text) INTO got
      FROM item_recipe WHERE output_item = 'iron';
    IF got IS DISTINCT FROM '1 2 3 [{"qty": 2, "item": "bog_ore"}, {"qty": 1, "item": "firewood"}]' THEN
        RAISE EXCEPTION 'LLM-1261: iron recipe is %', got;
    END IF;
    SELECT concat_ws(' ', amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours) INTO got
      FROM asset_refresh_default
     WHERE asset_id = 'e36933ce-6874-42bf-8a8e-79be9432878a' AND attribute IS NULL AND gather_item = 'bog_ore';
    IF got IS DISTINCT FROM '0 6 6 periodic 6' THEN
        RAISE EXCEPTION 'LLM-1261: bog ore pit default is %', got;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM actor) THEN
        RETURN;  -- schema-only integration DB: no live rows to check
    END IF;
    IF NOT EXISTS (SELECT 1 FROM actor WHERE id = malcolm) THEN
        RAISE EXCEPTION 'LLM-1261: seeded actors but Malcolm Reid % is missing (stale id?)', malcolm;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = pit) THEN
        RAISE EXCEPTION 'LLM-1261: seeded actors but the Bog Ore Pit % is missing (stale id?)', pit;
    END IF;

    -- Not his coins: they are his own from the moment he is activated.
    SELECT concat_ws(' ', llm_memory_agent, role) INTO got FROM actor WHERE id = malcolm;
    IF got IS DISTINCT FROM 'zbbs-malcolm-reid ironmaster' THEN
        RAISE EXCEPTION 'LLM-1261: Malcolm is %', got;
    END IF;
    SELECT params::text INTO got FROM actor_attribute WHERE actor_id = malcolm AND slug = 'merchant';
    IF got IS DISTINCT FROM '{"restock": [{"max": 10, "item": "iron", "source": "produce"}, {"max": 8, "item": "bog_ore", "source": "forage"}, {"max": 4, "item": "firewood", "source": "buy"}]}' THEN
        RAISE EXCEPTION 'LLM-1261: Malcolm''s merchant attribute is %', got;
    END IF;
    SELECT params::text INTO got FROM actor_attribute WHERE actor_id = malcolm AND slug = 'businessowner';
    IF got IS DISTINCT FROM '{"flavor": "reserved"}' THEN
        RAISE EXCEPTION 'LLM-1261: Malcolm''s businessowner attribute is %', got;
    END IF;
    SELECT concat_ws(' ', amount, max_quantity, refresh_mode, refresh_period_hours) INTO got
      FROM object_refresh WHERE object_id = pit AND attribute IS NULL AND gather_item = 'bog_ore';
    IF got IS DISTINCT FROM '0 6 periodic 6' THEN
        RAISE EXCEPTION 'LLM-1261: the placed pit''s stock row is %', got;
    END IF;
END
$$;

COMMIT;
