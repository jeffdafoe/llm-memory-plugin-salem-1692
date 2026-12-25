-- LLM-1586 down: the Inn's old house (LLM-1241, LLM-1264) back where it stood, with its
-- woodpile and the crate. It puts back what the up moved (llm1586_moved) and nothing else; a
-- thing that was moved since stays where it is. Something solid in the way fails it. The
-- client must be the older one too: the art keeps its name.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    inn_art CONSTANT uuid := 'cc041321-f924-4204-ad41-0e6688cafb0e';
    inn     CONSTANT uuid := '019d98af-ac9b-7833-8e03-5a7015bb5b0c';
    back uuid[] := '{}';
    thing record;
BEGIN
    UPDATE asset
       SET anchor_x = (180.0 / 352.0)::double precision, anchor_y = (314.0 / 400.0)::double precision,
           footprint_left = 3, footprint_right = 3, footprint_top = 7, footprint_bottom = 1,
           door_offset_x = -1, door_offset_y = 1
     WHERE id = inn_art;
    UPDATE asset_state s SET src_x = v.x, src_y = v.y, src_w = v.w, src_h = v.h
      FROM (VALUES ('default', 0, 0, 352, 400), ('lit', 352, 0, 352, 400)) v (state, x, y, w, h)
     WHERE s.asset_id = inn_art AND s.state = v.state;
    UPDATE asset_state_light l SET offset_x = -6, offset_y = -30, pair_offset_x = 32
      FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = inn_art AND s.state = 'lit';
    UPDATE asset_slot SET offset_x = 36, offset_y = 50 WHERE asset_id = inn_art AND slot_name = 'debris';

    -- Each thing that still stands where the up put it goes back; `back` is those.
    IF to_regclass('llm1586_moved') IS NOT NULL THEN
        WITH moved AS (
            UPDATE village_object o
               SET x = m.was_x, y = m.was_y,
                   loiter_offset_x = CASE WHEN m.pin AND (o.loiter_offset_x, o.loiter_offset_y) IS NOT DISTINCT FROM (-1, 2) THEN -3 ELSE o.loiter_offset_x END
              FROM llm1586_moved m
             WHERE o.id = m.id AND abs(o.x - m.now_x) < 0.01 AND abs(o.y - m.now_y) < 0.01
            RETURNING o.id)
        SELECT COALESCE(array_agg(id), '{}') INTO back FROM moved;
        DROP TABLE llm1586_moved;
    END IF;
    IF inn = ANY (back) THEN
        UPDATE village_object SET x = 2288 WHERE attached_to = inn AND x = 2320 AND y = 592;
    END IF;

    -- Room for the old house and the tile before its door, wherever one stands; for the one
    -- that came back the ground before it too, and for the pile that did its place and the
    -- tiles before it: people are put there below.
    FOR thing IN
        SELECT o.id, a.name, r.what
          FROM (SELECT t.id AS self, 'the old Inn' AS what, floor(t.x / 32) - 3 AS x0, floor(t.x / 32) + 3 AS x1, floor(t.y / 32) - 7 AS y0, floor(t.y / 32) + 1 AS y1
                  FROM village_object t WHERE t.asset_id = inn_art
                UNION ALL
                SELECT t.id, 'the old Inn', floor(t.x / 32) + CASE WHEN t.id = ANY (back) THEN -3 ELSE -1 END,
                       floor(t.x / 32) + CASE WHEN t.id = ANY (back) THEN 2 ELSE -1 END, floor(t.y / 32) + 2, floor(t.y / 32) + 2
                  FROM village_object t WHERE t.asset_id = inn_art
                UNION ALL
                SELECT p.id, pa.name, floor(p.x / 32) - pa.footprint_left, floor(p.x / 32) + pa.footprint_right,
                       floor(p.y / 32) - pa.footprint_top, floor(p.y / 32) + pa.footprint_bottom + 1
                  FROM village_object p JOIN asset pa ON pa.id = p.asset_id
                 WHERE p.id = ANY (back) AND p.id <> inn AND pa.is_obstacle) r
          JOIN village_object o ON o.id <> r.self AND o.attached_to IS NULL
          JOIN asset a ON a.id = o.asset_id AND a.is_obstacle
         WHERE floor(o.x / 32) - a.footprint_left <= r.x1 AND floor(o.x / 32) + a.footprint_right >= r.x0
           AND floor(o.y / 32) - a.footprint_top <= r.y1 AND floor(o.y / 32) + a.footprint_bottom >= r.y0
    LOOP
        RAISE EXCEPTION 'LLM-1586 down: % (%) stands where % comes', thing.name, thing.id, thing.what;
    END LOOP;

    -- Whoever is inside an Inn, wherever it stands, is saved on its door's tile.
    UPDATE actor a SET current_x = floor(o.x / 32) - 1, current_y = floor(o.y / 32) + 1
      FROM village_object o WHERE o.asset_id = inn_art AND a.inside_structure_id::text = o.id::text;
    -- People outside: out of the old house first (the column the pile's west end is under goes one
    -- further west), then out of the pile to the road before it.
    IF inn = ANY (back) THEN
        UPDATE actor SET current_x = LEAST(floor(current_x), 73), current_y = 20
         WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN 68 AND 74 AND floor(current_y) BETWEEN 11 AND 19;
    END IF;
    UPDATE actor a SET current_y = floor(p.y / 32) + pa.footprint_bottom + 1
      FROM village_object p JOIN asset pa ON pa.id = p.asset_id
     WHERE p.id = ANY (back) AND p.id <> inn AND pa.is_obstacle AND a.inside_structure_id IS NULL
       AND floor(a.current_x) BETWEEN floor(p.x / 32) - pa.footprint_left AND floor(p.x / 32) + pa.footprint_right
       AND floor(a.current_y) BETWEEN floor(p.y / 32) - pa.footprint_top AND floor(p.y / 32) + pa.footprint_bottom;
END $$;

COMMIT;
