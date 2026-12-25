-- LLM-1584 down: the Tavern's old house (LLM-1224, LLM-1225) back where it stood, with the
-- props round it and the stone path. A thing or a tile that was changed since stays as it
-- is. The client must be the older one too: the art keeps its name.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_light, asset_slot, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    tavern_art CONSTANT uuid := 'c0931ece-b4ae-4e51-9ba8-a095b7687300';
    tavern     CONSTANT uuid := '019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9';
    land bytea;
    wide integer;
    high integer;
    spot integer;
    tile record;
BEGIN
    UPDATE asset
       SET anchor_x = (182.0 / 352.0)::double precision, anchor_y = (310.0 / 400.0)::double precision,
           footprint_left = 3, footprint_right = 4, footprint_top = 7, footprint_bottom = 1,
           door_offset_x = 1, door_offset_y = 1
     WHERE id = tavern_art;
    UPDATE asset_state s SET src_x = v.x, src_y = v.y, src_w = v.w, src_h = v.h
      FROM (VALUES ('default', 0, 0, 352, 400), ('lit', 352, 0, 352, 400)) v (state, x, y, w, h)
     WHERE s.asset_id = tavern_art AND s.state = v.state;
    UPDATE asset_state_light l SET offset_x = -30, offset_y = -40, pair_offset_x = 40
      FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = tavern_art AND s.state = 'lit';
    UPDATE asset_slot SET offset_x = -8, offset_y = 52 WHERE asset_id = tavern_art AND slot_name = 'debris';

    IF EXISTS (SELECT 1 FROM village_object WHERE id = tavern AND asset_id = tavern_art AND x = 1584 AND y = 656) THEN
        UPDATE village_object SET x = 1520 WHERE id = tavern OR (attached_to = tavern AND x = 1584 AND y = 656);
        UPDATE village_object SET loiter_offset_x = -1 WHERE id = tavern AND (loiter_offset_x, loiter_offset_y) = (1, 2);
        UPDATE village_object o SET x = v.x, y = v.y
          FROM (VALUES ('019da70b-75c7-75e2-8511-c88c30fb7853'::uuid, 1712, 656, 1936, 656),
                       ('620d0bf0-006a-4099-b136-a10b49eb2cb6', 1716, 462, 1876, 430),
                       ('10df0b54-3250-534f-8ca2-beaf29b17db9', 1682, 530, 1680, 336)) v (id, x, y, new_x, new_y)
         WHERE o.id = v.id AND abs(o.x - v.new_x) < 0.01 AND abs(o.y - v.new_y) < 0.01;
        -- Out of the old house, the board and the pile, to the ground before each.
        UPDATE actor SET current_y = 22
         WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN 44 AND 51 AND floor(current_y) BETWEEN 13 AND 21;
        UPDATE actor a SET current_y = floor(o.y / 32) + 1
          FROM village_object o
         WHERE o.id IN ('019da70b-75c7-75e2-8511-c88c30fb7853', '10df0b54-3250-534f-8ca2-beaf29b17db9')
           AND a.inside_structure_id IS NULL AND floor(a.current_x) BETWEEN floor(o.x / 32) - 1 AND floor(o.x / 32) + 1
           AND floor(a.current_y) BETWEEN floor(o.y / 32) - 1 AND floor(o.y / 32);
    END IF;

    IF to_regclass('llm1584_ground') IS NOT NULL THEN
        SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
        IF FOUND THEN
            IF (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
                RAISE EXCEPTION 'LLM-1584 down: the land is % by %, not one this knows', wide, high;
            END IF;
            FOR tile IN SELECT * FROM llm1584_ground LOOP
                spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
                IF get_byte(land, spot) = tile.now THEN
                    land := set_byte(land, spot, tile.was);
                END IF;
            END LOOP;
            UPDATE village_terrain SET data = land, updated_by = 'LLM-1584 down', updated_at = now() WHERE id = 1;
        END IF;
        DROP TABLE llm1584_ground;
    END IF;
END $$;

COMMIT;
