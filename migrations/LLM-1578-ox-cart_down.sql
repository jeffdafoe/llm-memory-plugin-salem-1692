-- LLM-1578 down: no ox cart. A driver who was on the road with it has a
-- move_destination that an older engine does not know; that engine drops it by itself,
-- and so does this.

BEGIN;

UPDATE actor SET move_destination = NULL WHERE move_destination->>'kind' = 'ox_cart';
ALTER TABLE world_state DROP COLUMN IF EXISTS ox_cart;

COMMIT;
