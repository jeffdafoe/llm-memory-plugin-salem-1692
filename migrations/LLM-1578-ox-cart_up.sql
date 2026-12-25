-- LLM-1578: the lumberyard's ox cart, remembered across restarts.
--
-- There is one cart or none. The village restarts several times a day, also while
-- the cart is on the road, so where it stands and what is seen on it ride
-- world_state with the rest of the checkpointed environment:
-- {"x": 12, "y": -30, "facing": "west", "wood": 3, "boards": 1}. x and y are a
-- village tile, like every saved place. NULL is no cart. Who leads it is on his own
-- row (actor.move_destination, kind ox_cart), written in the same checkpoint.
--
-- This puts no cart in the village: an operator does (umbilical /ox-cart/place).
--
-- ENGINE-OWNED table; deploy.sh runs stop -> migrate -> start, so this applies
-- engine-STOPPED. Rerun-safe: ADD COLUMN IF NOT EXISTS. Loud validation at the end.

BEGIN;

ALTER TABLE world_state ADD COLUMN IF NOT EXISTS ox_cart jsonb;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_name = 'world_state' AND column_name = 'ox_cart') THEN
        RAISE EXCEPTION 'LLM-1578: world_state.ox_cart missing after ALTER';
    END IF;
END $$;

COMMIT;
