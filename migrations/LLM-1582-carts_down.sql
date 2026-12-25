-- LLM-1582 down: one ox cart or none, as LLM-1578 had it. Other carts are lost, and so
-- is a trip that is under way.

BEGIN;

ALTER TABLE world_state ADD COLUMN IF NOT EXISTS ox_cart jsonb;
UPDATE world_state
   SET ox_cart = (SELECT jsonb_build_object('x', c->'x', 'y', c->'y', 'facing', c->'facing',
                                            'wood', COALESCE((c->'load'->>'wood')::int, 0), 'boards', COALESCE((c->'load'->>'boards')::int, 0))
                    FROM jsonb_array_elements(carts) AS c WHERE c->>'kind' = 'ox' LIMIT 1)
 WHERE carts IS NOT NULL;
ALTER TABLE world_state DROP COLUMN IF EXISTS carts;
UPDATE actor SET move_destination = NULL WHERE move_destination->>'kind' = 'cart';

COMMIT;
