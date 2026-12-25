-- LLM-1584 down: the Tavern's old house (LLM-1224, LLM-1225) back where it stood, with the
-- props round it and the stone path. It puts back what the up moved (llm1584_moved,
-- llm1584_ground) and nothing else; a thing or a tile that was changed since stays as it
-- is. Something solid in the way fails it. The client must be the older one too: the art keeps its name.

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
    thing record;
    pile       CONSTANT uuid := '10df0b54-3250-534f-8ca2-beaf29b17db9';
    back uuid[] := '{}';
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

    -- Each thing that still stands where the up put it goes back; `back` is those.
    IF to_regclass('llm1584_moved') IS NOT NULL THEN
        WITH moved AS (
            UPDATE village_object o
               SET x = m.was_x, y = m.was_y,
                   loiter_offset_x = CASE WHEN m.pin AND (o.loiter_offset_x, o.loiter_offset_y) IS NOT DISTINCT FROM (1, 2) THEN -1 ELSE o.loiter_offset_x END
              FROM llm1584_moved m
             WHERE o.id = m.id AND abs(o.x - m.now_x) < 0.01 AND abs(o.y - m.now_y) < 0.01
            RETURNING o.id)
        SELECT COALESCE(array_agg(id), '{}') INTO back FROM moved;
        DROP TABLE llm1584_moved;
    END IF;
    IF tavern = ANY (back) THEN
        UPDATE village_object SET x = 1520 WHERE attached_to = tavern AND x = 1584 AND y = 656;
    END IF;

    -- Room for the old house and the tile before its door, wherever one stands; for the one
    -- that came back the road before it too, and for each prop that did its place and the
    -- tiles before it: people are put there below. The woodpile always reached one column
    -- into the old house (LLM-1529).
    FOR thing IN
        SELECT o.id, a.name, r.what
          FROM (SELECT t.id AS self, 'the old Tavern' AS what, floor(t.x / 32) - 3 AS x0, floor(t.x / 32) + 4 AS x1, floor(t.y / 32) - 7 AS y0, floor(t.y / 32) + 1 AS y1
                  FROM village_object t WHERE t.asset_id = tavern_art
                UNION ALL
                SELECT t.id, 'the old Tavern', floor(t.x / 32) + CASE WHEN t.id = ANY (back) THEN -3 ELSE 1 END,
                       floor(t.x / 32) + CASE WHEN t.id = ANY (back) THEN 4 ELSE 1 END, floor(t.y / 32) + 2, floor(t.y / 32) + 2
                  FROM village_object t WHERE t.asset_id = tavern_art
                UNION ALL
                SELECT p.id, pa.name, floor(p.x / 32) - pa.footprint_left, floor(p.x / 32) + pa.footprint_right,
                       floor(p.y / 32) - pa.footprint_top, floor(p.y / 32) + pa.footprint_bottom + 1
                  FROM village_object p JOIN asset pa ON pa.id = p.asset_id
                 WHERE p.id = ANY (back) AND p.id <> tavern AND pa.is_obstacle) r
          JOIN village_object o ON o.id <> r.self AND o.attached_to IS NULL
           AND (r.self, o.id) NOT IN ((tavern, pile), (pile, tavern))
          JOIN asset a ON a.id = o.asset_id AND a.is_obstacle
         WHERE floor(o.x / 32) - a.footprint_left <= r.x1 AND floor(o.x / 32) + a.footprint_right >= r.x0
           AND floor(o.y / 32) - a.footprint_top <= r.y1 AND floor(o.y / 32) + a.footprint_bottom >= r.y0
    LOOP
        RAISE EXCEPTION 'LLM-1584 down: % (%) stands where % comes', thing.name, thing.id, thing.what;
    END LOOP;

    -- People: each prop's first, so that who lands in the old house goes on to the road.
    UPDATE actor a SET current_y = floor(p.y / 32) + pa.footprint_bottom + 1
      FROM village_object p JOIN asset pa ON pa.id = p.asset_id
     WHERE p.id = ANY (back) AND p.id <> tavern AND pa.is_obstacle
       AND a.inside_structure_id IS NULL
       AND floor(a.current_x) BETWEEN floor(p.x / 32) - pa.footprint_left AND floor(p.x / 32) + pa.footprint_right
       AND floor(a.current_y) BETWEEN floor(p.y / 32) - pa.footprint_top AND floor(p.y / 32) + pa.footprint_bottom;
    IF tavern = ANY (back) THEN
        UPDATE actor SET current_x = 48, current_y = 21 WHERE inside_structure_id::text = tavern::text;
        UPDATE actor SET current_y = 22
         WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN 44 AND 51 AND floor(current_y) BETWEEN 13 AND 21;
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
