-- LLM-1249 down: the Notice Board is walk-through again. The footprint stays;
-- the up wrote the values it already had.

BEGIN;

UPDATE asset
   SET is_obstacle = false
 WHERE id = 'df06e1c7-3912-4846-b828-6c0435af8c01';   -- Notice Board

COMMIT;
