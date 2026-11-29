-- LLM-1042: let the engine checkpoint's upserts be HOT updates.
--
-- SaveWorld writes every row of every snapshot table once a minute at a new
-- snapshot_gen, then sweeps `DELETE ... WHERE snapshot_gen < $1`. Each of
-- these twenty tables had a btree index on snapshot_gen. An UPDATE that
-- changes an indexed column cannot be a HOT (heap-only) update, so every row
-- rewrite also inserted into every index on its table: 0% HOT on all twenty
-- (pc_story_mission, which has the column but never had the index, was 100%
-- HOT). This was most of the cluster's WAL.
--
-- 1. Drop the snapshot_gen indexes. Their only readers are the stale sweeps
--    and the village_object stale/fresh check (engine/sim/repo/pg/
--    village_objects.go), which goes through the attached_to index and the
--    primary key. The largest of these tables is a few dozen pages, so a
--    sequential scan for the sweep costs nothing.
-- 2. fillfactor 50. One checkpoint rewrites every row of a page inside one
--    transaction, so the page needs room for two versions of its rows for
--    the new versions to stay on it (HOT needs the same page). The setting
--    does not rewrite existing pages; it applies as tuples move and space is
--    reused. In the test the tables reached it without a VACUUM FULL, because
--    every row is rewritten each minute.
--    pc_story_mission gets it too: it is a snapshot table with the same
--    rewrite pattern, already HOT only because it fits in one page today.
--
-- Measured on copies of the three busiest tables (WSL PG 17, 60 simulated
-- checkpoint rounds): WAL 75 MB -> 20 MB, HOT 0% -> 98%.
--
-- Convergent: IF EXISTS, and setting fillfactor twice is harmless.
--
-- DROP INDEX and ALTER TABLE take ACCESS EXCLUSIVE locks held to COMMIT. The
-- deploy stops the engine first, but another session could still hold a lock,
-- so lock_timeout fails the migration instead of hanging the deploy.

BEGIN;

SET LOCAL lock_timeout = '10s';

DROP INDEX IF EXISTS idx_actor_snapshot_gen;
DROP INDEX IF EXISTS idx_actor_attribute_snapshot_gen;
DROP INDEX IF EXISTS idx_actor_dwell_credit_snapshot_gen;
DROP INDEX IF EXISTS idx_actor_inventory_snapshot_gen;
DROP INDEX IF EXISTS idx_actor_known_place_snapshot_gen;
DROP INDEX IF EXISTS idx_actor_narrative_state_snapshot_gen;
DROP INDEX IF EXISTS idx_actor_need_snapshot_gen;
DROP INDEX IF EXISTS idx_actor_relationship_snapshot_gen;
DROP INDEX IF EXISTS idx_huddle_member_snapshot_gen;
DROP INDEX IF EXISTS idx_labor_contract_snapshot_gen;
DROP INDEX IF EXISTS idx_npc_acquaintance_snapshot_gen;
DROP INDEX IF EXISTS idx_object_refresh_snapshot_gen;
DROP INDEX IF EXISTS idx_room_access_snapshot_gen;
DROP INDEX IF EXISTS idx_scene_snapshot_gen;
DROP INDEX IF EXISTS idx_scene_huddle_snapshot_gen;
DROP INDEX IF EXISTS idx_scene_huddle_ref_snapshot_gen;
DROP INDEX IF EXISTS idx_structure_snapshot_gen;
DROP INDEX IF EXISTS idx_structure_room_snapshot_gen;
DROP INDEX IF EXISTS idx_village_object_snapshot_gen;
DROP INDEX IF EXISTS idx_visitor_snapshot_gen;

ALTER TABLE actor                 SET (fillfactor = 50);
ALTER TABLE actor_attribute       SET (fillfactor = 50);
ALTER TABLE actor_dwell_credit    SET (fillfactor = 50);
ALTER TABLE actor_inventory       SET (fillfactor = 50);
ALTER TABLE actor_known_place     SET (fillfactor = 50);
ALTER TABLE actor_narrative_state SET (fillfactor = 50);
ALTER TABLE actor_need            SET (fillfactor = 50);
ALTER TABLE actor_relationship    SET (fillfactor = 50);
ALTER TABLE huddle_member         SET (fillfactor = 50);
ALTER TABLE labor_contract        SET (fillfactor = 50);
ALTER TABLE npc_acquaintance      SET (fillfactor = 50);
ALTER TABLE object_refresh        SET (fillfactor = 50);
ALTER TABLE pc_story_mission      SET (fillfactor = 50);
ALTER TABLE room_access           SET (fillfactor = 50);
ALTER TABLE scene                 SET (fillfactor = 50);
ALTER TABLE scene_huddle          SET (fillfactor = 50);
ALTER TABLE scene_huddle_ref      SET (fillfactor = 50);
ALTER TABLE structure             SET (fillfactor = 50);
ALTER TABLE structure_room        SET (fillfactor = 50);
ALTER TABLE village_object        SET (fillfactor = 50);
ALTER TABLE visitor               SET (fillfactor = 50);

COMMIT;
