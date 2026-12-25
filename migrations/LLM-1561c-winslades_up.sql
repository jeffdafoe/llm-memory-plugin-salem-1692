-- LLM-1561, part 4: Reuben Winslade, who keeps the cider mill, his daughter Jerusha, and
-- their cottage.
--
-- WHO. Reuben (55) works at the mill from 7 to 6: he buys apples, makes kegs and sells
-- by the mug and by the keg. Jerusha (24) hires out by the day, as the village's other
-- hands do. Each has an agent of their own (zbbs-reuben-winslade, zbbs-jerusha-winslade)
-- with the character text in it. THOSE TWO ACCOUNTS MUST EXIST BEFORE THIS IS DEPLOYED,
-- or the two stand there dumb: shared/notes/codebase/salem/agent-credentials.
--
-- WHAT THEY BRING. They came this winter with last autumn's cider: 30 kegs, a keg's worth
-- of mugs, and apples for four more kegs. Prudence Ward's trees bear again in April.
--
-- WHERE. A House West (Small), as the Colbys and the Warrens have, on the grass east of
-- the mill at tile (88, 5). Its door looks at the yard, with a step of bare earth between.
-- The mill and the apple heap get their owner, and the mill its tags. It is no
-- 'wholesaler': everybody may buy there, and he may drink his own cider.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. It runs once:
-- a rerun, and a village without the mill, are left alone.

BEGIN;

LOCK TABLE actor, actor_attribute, actor_inventory, actor_need, asset, npc_acquaintance, npc_sprite, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    reuben  CONSTANT uuid := '63906433-71d4-510c-a868-563d315b0776';
    jerusha CONSTANT uuid := '2bfeeb2e-7f0e-5fb6-8ba3-1de1b31a139b';
    cottage CONSTANT uuid := 'e0fcdc80-4595-5f05-928a-eb6235c4f662';
    mill    CONSTANT uuid := '019d98b1-5e4d-73fa-9fd3-21b119c37965';
    heap    CONSTANT uuid := '3e3d1586-d0e1-5840-bc8a-094b3f185355';
    land bytea;
    wide integer;
    high integer;
    spot integer;
    gen bigint;
    n integer;
BEGIN
    IF EXISTS (SELECT 1 FROM actor WHERE id = reuben)
       OR NOT EXISTS (SELECT 1 FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE o.id = mill AND a.name = 'Cider Mill') THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id IN (mill, heap) AND (COALESCE(owner_actor_id, '') <> '' OR cardinality(tags) > 0))
       OR EXISTS (SELECT 1 FROM actor WHERE work_structure_id::text = mill::text)
       OR NOT EXISTS (SELECT 1 FROM village_object WHERE id = heap) THEN
        RAISE EXCEPTION 'LLM-1561: the cider mill or its heap has another keeper or a tag already, or the heap is gone';
    END IF;
    IF EXISTS (SELECT 1 FROM actor WHERE display_name IN ('Reuben Winslade', 'Jerusha Winslade')) THEN
        RAISE EXCEPTION 'LLM-1561: somebody has one of the two names';
    END IF;
    -- The house's footprint, its door step and where visitors wait.
    SELECT count(*) INTO n FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL
       AND floor(o.x / 32) - a.footprint_left <= 90 AND floor(o.x / 32) + a.footprint_right >= 84
       AND floor(o.y / 32) - a.footprint_top <= 6 AND floor(o.y / 32) + a.footprint_bottom >= 1;
    IF n > 0 THEN
        RAISE EXCEPTION 'LLM-1561: % other thing(s) stand where the cottage comes', n;
    END IF;

    -- The cottage. snapshot_gen rides the newest of each table, so the first checkpoint
    -- keeps the rows.
    SELECT max(snapshot_gen) INTO gen FROM village_object;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, loiter_offset_x, loiter_offset_y, snapshot_gen)
    SELECT cottage, 88 * 32, 5 * 32, 'home', a.default_state, 'Winslade Residence', a.id, reuben::text, 'owner-only', -3, 1, gen
      FROM asset a WHERE a.id = '247ac978-d75a-44c9-8287-4aa6c0840d8d';
    IF NOT FOUND THEN
        RAISE EXCEPTION 'LLM-1561: there is no House West (Small)';
    END IF;
    INSERT INTO structure (id, display_name, snapshot_gen) VALUES (cottage::text, 'Winslade Residence', (SELECT COALESCE(max(snapshot_gen), 0) FROM structure));
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1561: the land is % by %, not one this knows', wide, high;
    END IF;
    FOR n IN 84..85 LOOP
        spot := (5 + high - 68) * wide + n + wide - 160;
        IF get_byte(land, spot) NOT IN (1, 2, 3) THEN
            RAISE EXCEPTION 'LLM-1561: tile (%, 5) before the cottage is not open ground', n;
        END IF;
        land := set_byte(land, spot, 1);
    END LOOP;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1561c', updated_at = now() WHERE id = 1;
    -- Whoever stands where the house comes steps out before it.
    UPDATE actor SET current_x = 84, current_y = 6
     WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN 86 AND 90 AND floor(current_y) BETWEEN 1 AND 6;

    -- The two. Their looks are rows of their own, with the id the engine gives a villager's
    -- outfit (sim.OutfitSpriteID).
    INSERT INTO npc_sprite (id, name, sheet, frame_width, frame_height, rig, anchor_y, render_scale, layers) VALUES
        ('0db28b3b-9696-523e-a720-1b9912d26d87', 'Reuben Winslade', 'res://assets/characters/layers/body.png', 128, 128, 'salem_base', 0.6875, 1,
         '[{"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 3}}, {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 1}}, {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 37}}, {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 32}}, {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 26}}, {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 23}}, {"sheet": "res://assets/characters/layers/beard_short.png", "ramps": {"hair": 2}}, {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 2}}]'),
        ('4e7bcf82-e7c5-5d0d-acd3-9e3e9f14bb3a', 'Jerusha Winslade', 'res://assets/characters/layers/body_curved.png', 128, 128, 'salem_base', 0.6875, 1,
         '[{"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 1}}, {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 36}}, {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}}, {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 2}}, {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 32}}, {"sheet": "res://assets/characters/layers/hair_bound.png", "ramps": {"hair": 36}}]');
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM actor;
    INSERT INTO actor (id, display_name, role, sprite_id, llm_memory_agent, current_x, current_y, inside_structure_id, home_structure_id, work_structure_id,
                       schedule_start_minute, schedule_end_minute, coins, snapshot_gen) VALUES
        (reuben, 'Reuben Winslade', 'cider maker', '0db28b3b-9696-523e-a720-1b9912d26d87', 'zbbs-reuben-winslade', 86, 5, cottage::text, cottage::text, mill::text, 420, 1080, 40, gen),
        (jerusha, 'Jerusha Winslade', NULL, '4e7bcf82-e7c5-5d0d-acd3-9e3e9f14bb3a', 'zbbs-jerusha-winslade', 86, 5, cottage::text, cottage::text, NULL, NULL, NULL, 15, gen);
    INSERT INTO actor_attribute (actor_id, slug, params) VALUES
        (reuben, 'merchant', '{"restock": [{"max": 30, "item": "cider", "source": "produce"}, {"max": 45, "item": "cider_keg", "source": "produce"}, {"max": 40, "item": "apples", "source": "buy"}]}'),
        (reuben, 'businessowner', '{"flavor": "reserved"}'),
        (jerusha, 'worker', '{}');
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM actor_need;
    INSERT INTO actor_need (actor_id, key, value, snapshot_gen)
    SELECT a, k, 0, gen FROM unnest(ARRAY[reuben, jerusha]) a, unnest(ARRAY['hunger', 'thirst', 'tiredness', 'cold']) k;
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM actor_inventory;
    INSERT INTO actor_inventory (actor_id, item_kind, quantity, snapshot_gen) VALUES
        (reuben, 'cider_keg', 30, gen), (reuben, 'cider', 20, gen), (reuben, 'apples', 40, gen), (reuben, 'linen_shirt', 1, gen), (reuben, 'cloak', 1, gen),
        (jerusha, 'stockings', 1, gen), (jerusha, 'cloak', 1, gen);
    -- They know each other; the village is new to them.
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM npc_acquaintance;
    INSERT INTO npc_acquaintance (actor_id, other_name, snapshot_gen) VALUES (reuben, 'Jerusha Winslade', gen), (jerusha, 'Reuben Winslade', gen);

    UPDATE village_object SET owner_actor_id = reuben::text WHERE id IN (mill, heap);
    UPDATE village_object SET tags = ARRAY['business', 'cider-mill'] WHERE id = mill;
END $$;

COMMIT;
