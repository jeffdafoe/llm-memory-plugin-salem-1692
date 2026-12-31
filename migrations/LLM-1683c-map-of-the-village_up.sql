-- LLM-1646: a map of the village is a good that players can buy.
--
-- The file has the number 1683 because migrations run in the order of their tickets, and this one
-- needs the table thing (LLM-1682) and the column of_village (LLM-1683).
--
--   1. The kind `map`. of_village: each village has its own one, so a map that somebody takes to
--      another village stays the map of this one. The capability `map` (sim.CapabilityMap) opens
--      it. The labels are without the village, and the engine adds it: "Map of Salem". One person
--      carries up to 5 (LLM-1658), as with lanterns; a second run keeps a limit that was changed.
--   2. A price: 4 in the trade and 8 at the counter, like the witch bottle. The recipe without
--      inputs is only the price, nobody makes one.
--   3. The distributor (in our village Josiah Thorne) buys it from the traders who come through,
--      up to 3, and has 3 to begin with. A player buys one and keeps it, so few are enough.
--
-- To let somebody else sell it, move the line in actor_attribute (restock/set).
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard deploy
-- order): the checkpoint writes thing and actor_attribute.

BEGIN;

-- The owner of a village can have added a good with this key. His good, its price and what people
-- have of it stay as they are. After a run of this file the kind has the capability.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.item_kind WHERE name = 'map' AND NOT 'map' = ANY(capabilities)) THEN
        RAISE EXCEPTION 'LLM-1646: this village has a good of its own with the key "map". Give it another key (UPDATE item_kind SET name = ..., and in the restock lines of actor_attribute), and run the migrations again';
    END IF;
END $$;

INSERT INTO public.item_kind
    (name, display_label, display_label_singular, display_label_plural, category, sort_order, capabilities, of_village, carry_max, description)
VALUES
    ('map', 'Map', 'map', 'maps', 'gear', 403, '{portable,map}', true, 5,
     'The whole village on one sheet: the houses, the roads and the water. Press a place on it to look there.')
ON CONFLICT (name) DO UPDATE SET
    display_label          = EXCLUDED.display_label,
    display_label_singular = EXCLUDED.display_label_singular,
    display_label_plural   = EXCLUDED.display_label_plural,
    category               = EXCLUDED.category,
    sort_order             = EXCLUDED.sort_order,
    capabilities           = EXCLUDED.capabilities,
    of_village             = EXCLUDED.of_village,
    description            = EXCLUDED.description;

INSERT INTO public.item_recipe
    (output_item, output_qty, rate_qty, rate_per_hours, inputs, wholesale_price, retail_price)
VALUES
    ('map', 1, 1, 1, '[]'::jsonb, 4, 8)
ON CONFLICT (output_item) DO UPDATE SET
    output_qty      = EXCLUDED.output_qty,
    rate_qty        = EXCLUDED.rate_qty,
    rate_per_hours  = EXCLUDED.rate_per_hours,
    inputs          = EXCLUDED.inputs,
    wholesale_price = EXCLUDED.wholesale_price,
    retail_price    = EXCLUDED.retail_price,
    updated_at      = now();

DO $$
DECLARE
    distributor_id uuid;
    added          int;
BEGIN
    -- By his tag: in a village from the starter files he has another name.
    SELECT o.owner_actor_id::uuid INTO distributor_id
      FROM public.village_object o
     WHERE 'distributor' = ANY(o.tags)
       AND o.owner_actor_id IS NOT NULL
     LIMIT 1;
    IF distributor_id IS NULL THEN
        RETURN; -- a database with the schema only
    END IF;
    IF NOT EXISTS (SELECT 1 FROM public.actor_attribute
                    WHERE actor_id = distributor_id AND slug = 'merchant') THEN
        RAISE EXCEPTION 'LLM-1646: the distributor has no merchant row in actor_attribute for the line of the map';
    END IF;
    UPDATE public.actor_attribute aa
       SET params = jsonb_set(aa.params, '{restock}',
               COALESCE(aa.params->'restock', '[]'::jsonb) || '[{"item": "map", "source": "buy", "max": 3}]'::jsonb)
     WHERE aa.actor_id = distributor_id
       AND aa.slug = 'merchant'
       AND NOT (COALESCE(aa.params->'restock', '[]'::jsonb) @> '[{"item": "map"}]'::jsonb);
    GET DIAGNOSTICS added = ROW_COUNT;
    -- Only together with the line: a second run after the maps are sold brings no new ones.
    IF added > 0 THEN
        INSERT INTO public.thing (id, kind, qty, actor_id, place)
        SELECT COALESCE(max(id), 0) + 1, 'map', 3, distributor_id, 'pack' FROM public.thing;
    END IF;
END $$;

COMMIT;
