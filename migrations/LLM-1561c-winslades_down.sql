-- LLM-1561, part 4, down: the Winslades and their cottage go, and the mill stands without
-- a keeper again. It refuses once either has done anything in the village: their sales
-- and talk are then part of other people's records, and only a person can decide what
-- becomes of those. The two accounts stay, and so do the two tiles of bare earth before the
-- door.

BEGIN;

LOCK TABLE actor, actor_attribute, actor_inventory, actor_need, npc_acquaintance, npc_sprite, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    two     CONSTANT uuid[] := ARRAY['63906433-71d4-510c-a868-563d315b0776', '2bfeeb2e-7f0e-5fb6-8ba3-1de1b31a139b']::uuid[];
    cottage CONSTANT uuid := 'e0fcdc80-4595-5f05-928a-eb6235c4f662';
BEGIN
    IF EXISTS (SELECT 1 FROM agent_action_log WHERE actor_id::text = ANY (two::text[]))
       OR EXISTS (SELECT 1 FROM pay_ledger WHERE buyer_id::text = ANY (two::text[]) OR seller_id::text = ANY (two::text[])) THEN
        RAISE EXCEPTION 'LLM-1561 down: the Winslades have begun to live here';
    END IF;
    IF EXISTS (SELECT 1 FROM actor WHERE id <> ALL (two) AND cottage::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
        RAISE EXCEPTION 'LLM-1561 down: somebody else lives in the cottage or is there';
    END IF;
    UPDATE village_object SET tags = '{}' WHERE owner_actor_id = two[1]::text AND id = '019d98b1-5e4d-73fa-9fd3-21b119c37965';
    UPDATE village_object SET owner_actor_id = NULL WHERE owner_actor_id = ANY (two::text[]);
    DELETE FROM npc_acquaintance WHERE actor_id = ANY (two);
    DELETE FROM actor_inventory WHERE actor_id = ANY (two);
    DELETE FROM actor_need WHERE actor_id = ANY (two);
    DELETE FROM actor_attribute WHERE actor_id = ANY (two);
    DELETE FROM actor WHERE id = ANY (two);
    DELETE FROM npc_sprite WHERE id IN ('0db28b3b-9696-523e-a720-1b9912d26d87', '4e7bcf82-e7c5-5d0d-acd3-9e3e9f14bb3a');
    DELETE FROM structure WHERE id::text = cottage::text;
    DELETE FROM village_object WHERE id = cottage;
END $$;

COMMIT;
