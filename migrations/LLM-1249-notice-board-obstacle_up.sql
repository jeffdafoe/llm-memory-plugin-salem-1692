-- LLM-1249: villagers walk through the notice board. The Notice Board asset
-- has always been is_obstacle = false, so the walk grid (buildWalkGrid) never
-- stamped its footprint and paths ran straight across it. Since LLM-1224 put
-- the Tavern-side board east of the Tavern, on the way to its door, it shows.
--
-- The up makes the board an obstacle over its authored footprint: the row of
-- its two posts, three tiles wide, and the row behind them. The crier's stop
-- and a player's visit still reach it: a route stop falls back to a walkable
-- tile beside the footprint, and the default loiter pin is two tiles south of
-- the posts, outside it.
--
-- The Notice Board is a live-only asset (made in the editor, not by a
-- migration); on a database without it this does nothing.
--
-- ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs stop ->
-- migrate -> start. Convergent: a rerun ends in the same place.

BEGIN;

UPDATE asset
   SET is_obstacle = true,
       footprint_left = 1,
       footprint_right = 1,
       footprint_top = 1,
       footprint_bottom = 0
 WHERE id = 'df06e1c7-3912-4846-b828-6c0435af8c01';   -- Notice Board

COMMIT;
