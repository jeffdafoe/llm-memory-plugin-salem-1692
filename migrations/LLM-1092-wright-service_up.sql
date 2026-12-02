-- LLM-1092: the wright's two services become on-site jobs, and business repair
-- becomes one of them.
--
-- Lewis Walker could not make a living: equipment service needed a whetstone in
-- hand before anyone could pay him, and he had neither stone nor coin. Now a
-- service sale is an open order (full prepay or a deposit) that the wright works
-- later at the owner's business, and the repair of a worn business between the
-- repair and degrade thresholds is his paid work too (engine wright_service.go;
-- design record on the Jira ticket).
--
-- WHAT this adds:
--   1. actor.wright_job_kind / actor.wright_job_order_id — the wright's job
--      window survives a restart. The window's object, start and end ride the
--      LLM-737 town_repair_* columns; these two add the job's kind ('repair' or
--      'service') and its order. '' / 0 is the idle sentinel.
--   2. item_kind `business_repair` — the repair service (category `service`,
--      capabilities {service, business_repair}). Sold only by the keeper of a
--      wright-tagged structure (engine gate).
--   3. Its recipe row, an inert price anchor: w6 / r16 (5 nails x 2 + 6, the
--      same margin as equipment service).
--   4. Lewis Walker's worker restock gains {nail, buy, max 10} beside his
--      whetstones (decision 3: the wright carries the nails; a consumable behind
--      a cue needs its restock entry — the LLM-324/LLM-608 rule).
--
-- ENGINE-OWNED tables throughout; deploy.sh runs stop -> migrate -> start, so
-- all of this applies engine-STOPPED.
--
-- Rerun-safe: ADD COLUMN IF NOT EXISTS; catalog upserts ON CONFLICT DO UPDATE
-- (corrective); the restock append strips every nail entry before adding the
-- canonical one. Loud validation at the end.

BEGIN;

-- 1. The saved job window.
ALTER TABLE actor ADD COLUMN IF NOT EXISTS wright_job_kind text NOT NULL DEFAULT '';
ALTER TABLE actor ADD COLUMN IF NOT EXISTS wright_job_order_id bigint NOT NULL DEFAULT 0;

-- 2. The repair service. {service, business_repair}: `service` skips the stock
--    gates (no inventory backing), `business_repair` makes it the wright's
--    repair job (engine WrightServiceOf).
INSERT INTO item_kind
    (name, display_label, display_label_singular, display_label_plural,
     category, sort_order, capabilities, description)
VALUES
    ('business_repair', 'Building repair', 'building repair', 'building repairs',
     'service', 445, '{service,business_repair}'::text[],
     'The wright''s mending of a worn shop or barn: loose boards nailed fast, hinges set true, the roof made tight again.')
ON CONFLICT (name) DO UPDATE SET
    display_label          = EXCLUDED.display_label,
    display_label_singular = EXCLUDED.display_label_singular,
    display_label_plural   = EXCLUDED.display_label_plural,
    category               = EXCLUDED.category,
    sort_order             = EXCLUDED.sort_order,
    capabilities           = EXCLUDED.capabilities,
    description            = EXCLUDED.description;

-- 3. The price anchor (no producer, empty inputs — the equipment_service shape).
INSERT INTO item_recipe
    (output_item, output_qty, rate_qty, rate_per_hours, inputs,
     wholesale_price, retail_price)
VALUES
    ('business_repair', 1, 1, 1, '[]'::jsonb, 6, 16)
ON CONFLICT (output_item) DO UPDATE SET
    output_qty      = EXCLUDED.output_qty,
    rate_qty        = EXCLUDED.rate_qty,
    rate_per_hours  = EXCLUDED.rate_per_hours,
    inputs          = EXCLUDED.inputs,
    wholesale_price = EXCLUDED.wholesale_price,
    retail_price    = EXCLUDED.retail_price,
    updated_at      = now();

-- 4. Lewis Walker's nail buy line. Corrective rewrite: every existing nail entry
--    is stripped before the canonical one is appended, so a rerun converges on
--    exactly one.
UPDATE actor_attribute
   SET params = jsonb_set(
       params,
       '{restock}',
       COALESCE(
           (SELECT jsonb_agg(e)
              FROM jsonb_array_elements(
                   CASE WHEN jsonb_typeof(params->'restock') = 'array'
                        THEN params->'restock' ELSE '[]'::jsonb END) AS e
             WHERE e->>'item' IS DISTINCT FROM 'nail'),
           '[]'::jsonb
       ) || '[{"item": "nail", "source": "buy", "max": 10}]'::jsonb
   )
 WHERE actor_id = '019da6d4-24d2-7461-88b0-72b2b288bd5c'  -- Lewis Walker
   AND slug = 'worker';

-- Validate loud. Catalog rows always land; the actor step is asserted only where
-- the actor exists (a schema-only harness skips it).
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_name = 'actor' AND column_name = 'wright_job_order_id') THEN
        RAISE EXCEPTION 'LLM-1092: actor.wright_job_order_id missing after ALTER';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM item_kind WHERE name = 'business_repair' AND category = 'service'
                      AND 'service' = ANY(capabilities) AND 'business_repair' = ANY(capabilities)) THEN
        RAISE EXCEPTION 'LLM-1092: business_repair item_kind missing or wrong capability shape after insert';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM item_recipe WHERE output_item = 'business_repair'
                      AND wholesale_price = 6 AND retail_price = 16) THEN
        RAISE EXCEPTION 'LLM-1092: business_repair price anchor missing after insert';
    END IF;
    IF EXISTS (SELECT 1 FROM actor WHERE id = '019da6d4-24d2-7461-88b0-72b2b288bd5c') THEN
        IF NOT EXISTS (SELECT 1 FROM actor_attribute
                        WHERE actor_id = '019da6d4-24d2-7461-88b0-72b2b288bd5c' AND slug = 'worker'
                          AND params->'restock' @> '[{"item": "nail", "source": "buy", "max": 10}]'::jsonb) THEN
            RAISE EXCEPTION 'LLM-1092: Lewis''s nail buy entry did not land';
        END IF;
    END IF;
END $$;

COMMIT;
