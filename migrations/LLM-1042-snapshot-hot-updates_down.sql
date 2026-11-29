-- LLM-1042 down: the snapshot_gen indexes back, and default fillfactor.
--
-- Recreates the twenty btree (snapshot_gen) indexes with their original
-- names and resets fillfactor on the twenty-one snapshot tables (the up also
-- set it on pc_story_mission, which never had the index). Convergent.
-- lock_timeout for the same reason as the up.

BEGIN;

SET LOCAL lock_timeout = '10s';

CREATE INDEX IF NOT EXISTS idx_actor_snapshot_gen                 ON actor                 (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_actor_attribute_snapshot_gen       ON actor_attribute       (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_actor_dwell_credit_snapshot_gen    ON actor_dwell_credit    (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_actor_inventory_snapshot_gen       ON actor_inventory       (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_actor_known_place_snapshot_gen     ON actor_known_place     (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_actor_narrative_state_snapshot_gen ON actor_narrative_state (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_actor_need_snapshot_gen            ON actor_need            (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_actor_relationship_snapshot_gen    ON actor_relationship    (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_huddle_member_snapshot_gen         ON huddle_member         (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_labor_contract_snapshot_gen        ON labor_contract        (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_npc_acquaintance_snapshot_gen      ON npc_acquaintance      (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_object_refresh_snapshot_gen        ON object_refresh        (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_room_access_snapshot_gen           ON room_access           (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_scene_snapshot_gen                 ON scene                 (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_scene_huddle_snapshot_gen          ON scene_huddle          (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_scene_huddle_ref_snapshot_gen      ON scene_huddle_ref      (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_structure_snapshot_gen             ON structure             (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_structure_room_snapshot_gen        ON structure_room        (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_village_object_snapshot_gen        ON village_object        (snapshot_gen);
CREATE INDEX IF NOT EXISTS idx_visitor_snapshot_gen               ON visitor               (snapshot_gen);

ALTER TABLE actor                 RESET (fillfactor);
ALTER TABLE actor_attribute       RESET (fillfactor);
ALTER TABLE actor_dwell_credit    RESET (fillfactor);
ALTER TABLE actor_inventory       RESET (fillfactor);
ALTER TABLE actor_known_place     RESET (fillfactor);
ALTER TABLE actor_narrative_state RESET (fillfactor);
ALTER TABLE actor_need            RESET (fillfactor);
ALTER TABLE actor_relationship    RESET (fillfactor);
ALTER TABLE huddle_member         RESET (fillfactor);
ALTER TABLE labor_contract        RESET (fillfactor);
ALTER TABLE npc_acquaintance      RESET (fillfactor);
ALTER TABLE object_refresh        RESET (fillfactor);
ALTER TABLE pc_story_mission      RESET (fillfactor);
ALTER TABLE room_access           RESET (fillfactor);
ALTER TABLE scene                 RESET (fillfactor);
ALTER TABLE scene_huddle          RESET (fillfactor);
ALTER TABLE scene_huddle_ref      RESET (fillfactor);
ALTER TABLE structure             RESET (fillfactor);
ALTER TABLE structure_room        RESET (fillfactor);
ALTER TABLE village_object        RESET (fillfactor);
ALTER TABLE visitor               RESET (fillfactor);

COMMIT;
