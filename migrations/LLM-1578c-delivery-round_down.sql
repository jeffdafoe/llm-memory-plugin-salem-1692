-- LLM-1578 down: the cart that the up put there goes, wherever it is, and the stocks are
-- what they were. A line that somebody has changed since stays, and so does a cart that did
-- not come from there. A load that is paid for waits, and is paid back when its two days are
-- over.

BEGIN;

LOCK TABLE actor, actor_attribute, world_state IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF to_regclass('public.llm1578_changed') IS NULL THEN
        RETURN;
    END IF;
    -- Its home says that it is still the one: it keeps that wherever it goes, and one that
    -- an operator has put in its stead has another.
    IF EXISTS (SELECT 1 FROM llm1578_changed WHERE item = 'ox-cart')
       AND EXISTS (SELECT 1 FROM world_state WHERE carts @> '[{"id": "ox-cart", "home": {"x": -30, "y": -11, "facing": "west"}}]') THEN
        UPDATE actor SET move_destination = NULL WHERE move_destination ->> 'kind' = 'cart' AND move_destination ->> 'cart_id' = 'ox-cart';
        UPDATE world_state SET carts = (SELECT jsonb_agg(c) FROM jsonb_array_elements(carts) c WHERE c ->> 'id' <> 'ox-cart')
         WHERE carts @> '[{"id": "ox-cart"}]';
    END IF;
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', (
               SELECT jsonb_agg(CASE WHEN s.was IS NULL THEN e.line ELSE e.line || jsonb_build_object('max', s.was) END ORDER BY e.n)
                 FROM jsonb_array_elements(t.params -> 'restock') WITH ORDINALITY e (line, n)
                 LEFT JOIN llm1578_changed s ON s.actor_id = t.actor_id::text AND s.slug = t.slug AND s.item = e.line ->> 'item' AND e.line ->> 'source' = 'buy'
                      AND (e.line ->> 'max')::integer = s.now))
     WHERE jsonb_typeof(t.params -> 'restock') = 'array' AND jsonb_array_length(t.params -> 'restock') > 0
       AND EXISTS (SELECT 1 FROM llm1578_changed s WHERE s.actor_id = t.actor_id::text AND s.slug = t.slug);
    DROP TABLE llm1578_changed;
END $$;

COMMIT;
