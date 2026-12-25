-- LLM-1528, part 3: Jotham Garrick, who keeps the sawmill, his son Enos, who fells the
-- trees for it, and their cottage.
--
-- WHO. Both work from 7 to 6 and the mill is the workplace of both, but it is Jotham's
-- (52): he saws boards, splits firewood and sells them, and buys the logs. Enos (27) fells
-- in the western wood (LLM-1527; 'forage_range' sends him to the nearest full-grown tree)
-- and sells the logs at the mill, to his father like to anybody. Each has an agent of
-- his own (zbbs-jotham-garrick, zbbs-enos-garrick) with the character text in it, that
-- Jeff approved on 2026-12-25. THOSE TWO ACCOUNTS MUST EXIST BEFORE THIS IS DEPLOYED, or the
-- two stand there dumb: shared/notes/codebase/salem/agent-credentials.
--
-- HOW MUCH. About 36 logs a week go through the saw, six trees. Enos goes to fell when he
-- has fewer than 12 logs, a quarter of his 48. The yard starts with the stacks full.
--
-- WHERE. A House South (Small), as the Foxes and the Marshes have, at the west end of the
-- yard, tile (-46, -12), with a trodden path of 12 tiles from its door to the yard. The
-- tiles join llm1528_ground, so part 1's down knows them too. The mill and the three stacks
-- get their owner (the stacks show what he has), and the mill its tags. It is no
-- 'wholesaler': everybody may buy there.
--
-- LEWIS WALKER, the wright, keeps up to 6 boards from now on, as he keeps nails.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. It runs once:
-- a rerun, and a village without the sawmill, are left alone.

BEGIN;

LOCK TABLE actor, actor_attribute, actor_inventory, actor_need, asset, item_recipe, npc_acquaintance, npc_sprite, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    jotham  CONSTANT uuid := 'd06386ee-6d70-5481-ade9-628ac6de8bde';
    enos    CONSTANT uuid := 'f13377a2-0ff4-59f4-bf61-a4fefeadc8ce';
    cottage CONSTANT uuid := '2315e78e-45f6-5156-a9fc-b5bf0891e015';
    mill    CONSTANT uuid := '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
    stacks  CONSTANT uuid[] := ARRAY['7d0e4b52-1528-5b22-9c01-5a3711d00001', '7d0e4b52-1528-5b22-9c01-5a3711d00002', '7d0e4b52-1528-5b22-9c01-5a3711d00003']::uuid[];
    land bytea;
    wide integer;
    high integer;
    spot integer;
    old integer;
    gen bigint;
    n integer;
    tile record;
BEGIN
    IF EXISTS (SELECT 1 FROM actor WHERE id = jotham)
       OR NOT EXISTS (SELECT 1 FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE o.id = mill AND a.name = 'Sawmill') THEN
        RETURN;
    END IF;
    IF (SELECT count(*) FROM village_object WHERE id = ANY (stacks)) <> 3
       OR EXISTS (SELECT 1 FROM village_object WHERE (id = mill OR id = ANY (stacks)) AND (COALESCE(owner_actor_id, '') <> '' OR cardinality(tags) > 0))
       OR EXISTS (SELECT 1 FROM actor WHERE work_structure_id::text = mill::text) THEN
        RAISE EXCEPTION 'LLM-1528: the sawmill or a stack has another keeper or a tag already, or a stack is gone';
    END IF;
    IF (SELECT count(*) FROM item_recipe WHERE output_item IN ('log', 'board', 'firewood')) <> 3 THEN
        RAISE EXCEPTION 'LLM-1528: the lumber goods (LLM-1528b) come first';
    END IF;
    IF EXISTS (SELECT 1 FROM actor WHERE display_name IN ('Jotham Garrick', 'Enos Garrick')) THEN
        RAISE EXCEPTION 'LLM-1528: somebody has one of the two names';
    END IF;
    -- The house's footprint, the path and where visitors wait.
    SELECT count(*) INTO n FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL AND o.id <> ALL (stacks)
       AND floor(o.x / 32) - a.footprint_left <= -41 AND floor(o.x / 32) + a.footprint_right >= -48
       AND floor(o.y / 32) - a.footprint_top <= -9 AND floor(o.y / 32) + a.footprint_bottom >= -16;
    IF n > 0 THEN
        RAISE EXCEPTION 'LLM-1528: % other thing(s) stand where the cottage comes', n;
    END IF;

    -- The cottage. snapshot_gen rides the newest of each table, so the first checkpoint
    -- keeps the rows.
    SELECT max(snapshot_gen) INTO gen FROM village_object;
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, loiter_offset_x, loiter_offset_y, snapshot_gen)
    SELECT cottage, -46 * 32 + 16, -12 * 32 + 16, 'home', a.default_state, 'Garrick Residence', a.id, jotham::text, 'owner-only', 0, 2, gen
      FROM asset a WHERE a.name = 'House South (Small)';
    GET DIAGNOSTICS n = ROW_COUNT;
    IF n <> 1 THEN
        RAISE EXCEPTION 'LLM-1528: % assets are called House South (Small), want 1', n;
    END IF;
    INSERT INTO structure (id, display_name, snapshot_gen) VALUES (cottage::text, 'Garrick Residence', (SELECT COALESCE(max(snapshot_gen), 0) FROM structure));

    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) <> (260, 204) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1528: the land is % by %, not one this knows', wide, high;
    END IF;
    FOR tile IN SELECT r.y, x FROM (VALUES (-11, -45, -45), (-10, -46, -41), (-9, -45, -41)) r (y, first, last), generate_series(r.first, r.last) x LOOP
        spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
        old := get_byte(land, spot);
        IF old NOT IN (1, 2, 3) THEN
            RAISE EXCEPTION 'LLM-1528: tile (%, %) before the cottage is %, not bare earth or grass', tile.x, tile.y, old;
        END IF;
        INSERT INTO llm1528_ground VALUES (tile.x, tile.y, old, 1);
        land := set_byte(land, spot, 1);
    END LOOP;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1528c', updated_at = now() WHERE id = 1;
    -- Whoever stands where the house comes steps out before it.
    INSERT INTO llm1528_removed
    SELECT 'moved', jsonb_build_object('id', id, 'x', current_x, 'y', current_y) FROM actor
     WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN -48 AND -44 AND floor(current_y) BETWEEN -16 AND -11;
    UPDATE actor SET current_x = -45, current_y = -9 WHERE id::text IN (SELECT row_data ->> 'id' FROM llm1528_removed WHERE what = 'moved');

    -- The two. Their looks are rows of their own, with the id the engine gives a villager's
    -- outfit (sim.OutfitSpriteID).
    INSERT INTO npc_sprite (id, name, sheet, frame_width, frame_height, rig, anchor_y, render_scale, layers) VALUES
        ('ec2c3c1d-41e0-5bda-adb8-b9f4ffc0df93', 'Jotham Garrick', 'res://assets/characters/layers/body.png', 128, 128, 'salem_base', 0.6875, 1,
         '[{"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 3}}, {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}}, {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 37}}, {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 26}}, {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 29}}, {"sheet": "res://assets/characters/layers/beard.png", "ramps": {"hair": 3}}, {"sheet": "res://assets/characters/layers/hair_cropped.png", "ramps": {"hair": 3}}]'),
        ('40d23ca8-134d-5a61-81be-e0ae534170a1', 'Enos Garrick', 'res://assets/characters/layers/body.png', 128, 128, 'salem_base', 0.6875, 1,
         '[{"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 5}}, {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 23}}, {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 36}}, {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}}, {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 4}}, {"sheet": "res://assets/characters/layers/hair_bushy.png", "ramps": {"hair": 37}}]');
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM actor;
    INSERT INTO actor (id, display_name, role, sprite_id, llm_memory_agent, current_x, current_y, inside_structure_id, home_structure_id, work_structure_id,
                       schedule_start_minute, schedule_end_minute, coins, snapshot_gen) VALUES
        (jotham, 'Jotham Garrick', 'sawyer', 'ec2c3c1d-41e0-5bda-adb8-b9f4ffc0df93', 'zbbs-jotham-garrick', -45, -11, cottage::text, cottage::text, mill::text, 420, 1080, 60, gen),
        (enos, 'Enos Garrick', 'woodcutter', '40d23ca8-134d-5a61-81be-e0ae534170a1', 'zbbs-enos-garrick', -45, -11, cottage::text, cottage::text, mill::text, 420, 1080, 15, gen);
    INSERT INTO actor_attribute (actor_id, slug, params) VALUES
        (jotham, 'merchant', '{"restock": [{"max": 20, "item": "board", "source": "produce"}, {"max": 42, "item": "firewood", "source": "produce"}, {"max": 24, "item": "log", "source": "buy"}]}'),
        (jotham, 'businessowner', '{"flavor": "flamboyant"}'),
        (enos, 'merchant', '{"restock": [{"max": 48, "item": "log", "source": "forage"}]}'),
        (enos, 'forage_range', '{}');
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM actor_need;
    INSERT INTO actor_need (actor_id, key, value, snapshot_gen)
    SELECT a, k, 0, gen FROM unnest(ARRAY[jotham, enos]) a, unnest(ARRAY['hunger', 'thirst', 'tiredness', 'cold']) k;
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM actor_inventory;
    INSERT INTO actor_inventory (actor_id, item_kind, quantity, snapshot_gen) VALUES
        (jotham, 'board', 16, gen), (jotham, 'firewood', 30, gen), (jotham, 'log', 12, gen), (jotham, 'linen_shirt', 1, gen), (jotham, 'cloak', 1, gen),
        (enos, 'log', 6, gen), (enos, 'linen_shirt', 1, gen), (enos, 'cloak', 1, gen);
    -- They know each other; the village is new to them.
    SELECT COALESCE(max(snapshot_gen), 0) INTO gen FROM npc_acquaintance;
    INSERT INTO npc_acquaintance (actor_id, other_name, snapshot_gen) VALUES (jotham, 'Enos Garrick', gen), (enos, 'Jotham Garrick', gen);

    UPDATE village_object SET owner_actor_id = jotham::text WHERE id = mill OR id = ANY (stacks);
    UPDATE village_object SET tags = ARRAY['business', 'sawmill'] WHERE id = mill;

    -- The wright: whoever works at the place tagged 'wright' and keeps nails.
    INSERT INTO llm1528_removed
    SELECT 'boards', jsonb_build_object('id', t.actor_id, 'slug', t.slug)
      FROM actor_attribute t JOIN actor a ON t.actor_id = a.id JOIN village_object o ON o.id::text = a.work_structure_id::text
     WHERE t.actor_id = a.id AND 'wright' = ANY (o.tags)
       AND t.params -> 'restock' @> '[{"item": "nail", "source": "buy"}]' AND NOT t.params -> 'restock' @> '[{"item": "board"}]';
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', t.params -> 'restock' || '[{"max": 6, "item": "board", "source": "buy"}]')
      FROM llm1528_removed r WHERE r.what = 'boards' AND t.actor_id::text = r.row_data ->> 'id' AND t.slug = r.row_data ->> 'slug';
END $$;

COMMIT;
