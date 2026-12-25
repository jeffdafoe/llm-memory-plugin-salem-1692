-- LLM-1578 down: the cart goes, wherever it is, and the stocks are what they were; a line
-- that somebody has changed since stays. A load that is paid for waits, and is paid back
-- when its two days are over.

BEGIN;

LOCK TABLE actor_attribute, world_state IN SHARE ROW EXCLUSIVE MODE;

UPDATE actor SET move_destination = NULL WHERE move_destination ->> 'kind' = 'cart' AND move_destination ->> 'cart_id' = 'ox-cart';
UPDATE world_state SET carts = (SELECT jsonb_agg(c) FROM jsonb_array_elements(carts) c WHERE c ->> 'id' <> 'ox-cart')
 WHERE carts @> '[{"id": "ox-cart"}]';

DO $$
BEGIN
    IF to_regclass('public.llm1578_stock') IS NULL THEN
        RETURN;
    END IF;
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', (
               SELECT jsonb_agg(CASE WHEN s.was IS NULL THEN e.line ELSE e.line || jsonb_build_object('max', s.was) END ORDER BY e.n)
                 FROM jsonb_array_elements(t.params -> 'restock') WITH ORDINALITY e (line, n)
                 LEFT JOIN llm1578_stock s ON s.actor_id = t.actor_id::text AND s.slug = t.slug AND s.item = e.line ->> 'item' AND e.line ->> 'source' = 'buy'
                      AND (e.line ->> 'max')::integer IN (8, 12, 16)))
     WHERE jsonb_typeof(t.params -> 'restock') = 'array' AND EXISTS (SELECT 1 FROM llm1578_stock s WHERE s.actor_id = t.actor_id::text AND s.slug = t.slug);
    DROP TABLE llm1578_stock;
END $$;

COMMIT;
