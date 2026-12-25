-- LLM-1582: many carts in place of the one ox cart.
--
-- world_state.carts is the list of the carts in the village, each with its id, kind and
-- owner: [{"id": "ox-cart", "kind": "ox", "x": 12, "y": -30, "facing": "west",
-- "load": {"wood": 3, "boards": 1}}]. x and y are a village tile, like every saved place.
-- NULL is no cart. Who leads one is on his own row (actor.move_destination, kind cart,
-- with cart_id), written in the same checkpoint.
--
-- An ox cart that stands in the village, or is on the road, is carried over.
--
-- ENGINE-OWNED tables; deploy.sh runs stop -> migrate -> start, so this applies
-- engine-STOPPED. Rerun-safe: the old column is gone after the first run. Loud
-- validation at the end.

BEGIN;

ALTER TABLE world_state ADD COLUMN IF NOT EXISTS carts jsonb;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
                WHERE table_name = 'world_state' AND column_name = 'ox_cart') THEN
        UPDATE world_state
           SET carts = jsonb_build_array(jsonb_build_object(
                   'id', 'ox-cart', 'kind', 'ox',
                   'x', ox_cart->'x', 'y', ox_cart->'y', 'facing', ox_cart->'facing',
                   -- A level of 0 is nothing on the cart, and is left out.
                   'load', jsonb_strip_nulls(jsonb_build_object(
                       'wood', NULLIF((ox_cart->>'wood')::int, 0),
                       'boards', NULLIF((ox_cart->>'boards')::int, 0)))))
         WHERE ox_cart IS NOT NULL AND jsonb_typeof(ox_cart) = 'object';
        ALTER TABLE world_state DROP COLUMN ox_cart;
    END IF;
END $$;

UPDATE actor
   SET move_destination = move_destination || '{"kind": "cart", "cart_id": "ox-cart"}'::jsonb
 WHERE move_destination->>'kind' = 'ox_cart';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_name = 'world_state' AND column_name = 'carts') THEN
        RAISE EXCEPTION 'LLM-1582: world_state.carts missing';
    END IF;
    IF EXISTS (SELECT 1 FROM actor WHERE move_destination->>'kind' = 'ox_cart') THEN
        RAISE EXCEPTION 'LLM-1582: a walk of the old kind is left';
    END IF;
END $$;

COMMIT;
