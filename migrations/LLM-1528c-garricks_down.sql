-- LLM-1528, part 3, down: the Garricks and their cottage go, the path is grass again, the
-- mill and its stacks stand without a keeper, and the wright keeps no boards. It refuses
-- once either has done anything in the village: their sales and talk are then part of
-- other people's records, and only a person can decide what becomes of those. The two
-- accounts stay.

BEGIN;

LOCK TABLE actor, actor_attribute, actor_inventory, actor_need, npc_acquaintance, npc_sprite, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    two     CONSTANT uuid[] := ARRAY['d06386ee-6d70-5481-ade9-628ac6de8bde', 'f13377a2-0ff4-59f4-bf61-a4fefeadc8ce']::uuid[];
    cottage CONSTANT uuid := '2315e78e-45f6-5156-a9fc-b5bf0891e015';
    land bytea;
    wide integer;
    high integer;
    spot integer;
    tile record;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM actor WHERE id = ANY (two)) THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM agent_action_log WHERE actor_id::text = ANY (two::text[]))
       OR EXISTS (SELECT 1 FROM pay_ledger WHERE buyer_id::text = ANY (two::text[]) OR seller_id::text = ANY (two::text[])) THEN
        RAISE EXCEPTION 'LLM-1528 down: the Garricks have begun to live here';
    END IF;
    IF EXISTS (SELECT 1 FROM actor WHERE id <> ALL (two) AND cottage::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
        RAISE EXCEPTION 'LLM-1528 down: somebody else lives in the cottage or is there';
    END IF;
    UPDATE village_object SET tags = '{}' WHERE owner_actor_id = two[1]::text AND id = '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
    UPDATE village_object SET owner_actor_id = NULL WHERE owner_actor_id = ANY (two::text[]);
    DELETE FROM npc_acquaintance WHERE actor_id = ANY (two);
    DELETE FROM actor_inventory WHERE actor_id = ANY (two);
    DELETE FROM actor_need WHERE actor_id = ANY (two);
    DELETE FROM actor_attribute WHERE actor_id = ANY (two);
    DELETE FROM actor WHERE id = ANY (two);
    DELETE FROM npc_sprite WHERE id IN ('ec2c3c1d-41e0-5bda-adb8-b9f4ffc0df93', '40d23ca8-134d-5a61-81be-e0ae534170a1');
    DELETE FROM structure WHERE id::text = cottage::text;
    DELETE FROM village_object WHERE id = cottage;
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', COALESCE((SELECT jsonb_agg(line ORDER BY n) FROM jsonb_array_elements(t.params -> 'restock') WITH ORDINALITY e (line, n) WHERE line <> '{"max": 6, "item": "board", "source": "buy"}'), '[]'))
      FROM llm1528_removed r
     WHERE r.what = 'boards' AND t.actor_id::text = r.row_data ->> 'id' AND t.slug = r.row_data ->> 'slug'
       AND t.params -> 'restock' @> '[{"max": 6, "item": "board", "source": "buy"}]';
    -- Whoever stepped out of the way and still stands there goes back.
    UPDATE actor a SET current_x = (r.row_data ->> 'x')::double precision, current_y = (r.row_data ->> 'y')::double precision
      FROM llm1528_removed r
     WHERE r.what = 'moved' AND a.id::text = r.row_data ->> 'id' AND a.inside_structure_id IS NULL AND a.current_x = -45 AND a.current_y = -9;
    DELETE FROM llm1528_removed WHERE what IN ('boards', 'moved');
    -- The path, where it is still as it was laid.
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    FOR tile IN SELECT * FROM llm1528_ground WHERE (y = -11 AND x = -45) OR (y = -10 AND x BETWEEN -46 AND -41) OR (y = -9 AND x BETWEEN -45 AND -41) LOOP
        spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
        IF get_byte(land, spot) = tile.now THEN
            land := set_byte(land, spot, tile.was);
        END IF;
        DELETE FROM llm1528_ground WHERE x = tile.x AND y = tile.y;
    END LOOP;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1528c down', updated_at = now() WHERE id = 1;
END $$;

COMMIT;
