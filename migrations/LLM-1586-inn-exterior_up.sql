-- LLM-1586: the Inn has a new house: two storeys of red clapboard under grey shingles, with
-- two dormers, facing almost south and turned the other way from the Tavern (Jeff,
-- 2026-12-25).
--
-- THE CATALOG, on every database. The asset "Inn" and its two states keep their ids;
-- tools/structure-art/inn.py makes the art, and its --check compares the numbers here with it.
--   * Two frames of 376x336. The anchor is placed so that the door is on its tile.
--   * Footprint L4 R4 T7 B1. The art covers the column east of it by half or more too, but
--     the Workshop's west column is there. The door is at (1, 1), on the front row, so
--     people come and go from the south, as before.
--   * The storm debris lies before the bench, right of the step. The lit state's light is a
--     pair at the door's lantern and the west window; the client uses only its colour and
--     flicker (window_light.gd).
--
-- THE PLACE, only where the Inn stands where LLM-1241 put it, tile (71, 18):
--   * It moves one tile east, to (72, 18), off the river's bank. Its visitors wait at
--     (-1, 2) of that, left of the step. The row keeps its id.
--   * The Inn's woodpile (LLM-1529) and a crate stood where the house now is or right before
--     it. The pile moves behind the house, as the Tavern's did, the crate to the grass
--     east of the path to the Workshop. One that stands anywhere else was moved since, and
--     is left there. A village without one is fine.
--   * Whoever stands where something solid comes steps to the free ground in front of it.
-- What moved is kept in llm1586_moved, for the down. Another solid thing in the way of the
-- house, here or wherever else one stands, or where people step to, fails the migration.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent: a
-- rerun writes the catalog as authored and leaves the place alone.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_light, asset_slot, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    inn_art CONSTANT uuid := 'cc041321-f924-4204-ad41-0e6688cafb0e';
    inn     CONSTANT uuid := '019d98af-ac9b-7833-8e03-5a7015bb5b0c';
    pile    CONSTANT uuid := '668dedcc-25da-5c61-bbfd-c2d9a86ec639';
    here boolean;
    went uuid[] := '{}';
    thing record;
BEGIN
    IF (SELECT count(*) FROM asset_state WHERE asset_id = inn_art AND state IN ('default', 'lit')) <> 2 THEN
        RAISE EXCEPTION 'LLM-1586: no Inn asset with a day and a lit state (LLM-1241 makes it)';
    END IF;
    UPDATE asset
       SET anchor_x = (170.0 / 376.0)::double precision, anchor_y = (272.0 / 336.0)::double precision,
           footprint_left = 4, footprint_right = 4, footprint_top = 7, footprint_bottom = 1,
           door_offset_x = 1, door_offset_y = 1
     WHERE id = inn_art;
    UPDATE asset_state s SET src_x = v.x, src_y = v.y, src_w = v.w, src_h = v.h
      FROM (VALUES ('default', 0, 0, 376, 336), ('lit', 376, 0, 376, 336)) v (state, x, y, w, h)
     WHERE s.asset_id = inn_art AND s.state = v.state;
    UPDATE asset_state_light l SET offset_x = 0, offset_y = -6, pair_offset_x = 56
      FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = inn_art AND s.state = 'lit';
    UPDATE asset_slot SET offset_x = 84, offset_y = 50 WHERE asset_id = inn_art AND slot_name = 'debris';

    -- Only from where LLM-1241 left it: a rerun finds it moved, and a village that has it
    -- elsewhere, or not at all, is left as it is.
    here := EXISTS (SELECT 1 FROM village_object WHERE id = inn AND asset_id = inn_art AND x = 2288 AND y = 592);
    IF here AND to_regclass('llm1586_moved') IS NOT NULL THEN
        RAISE EXCEPTION 'LLM-1586: the Inn was moved once and stands on its old spot again: run the down first';
    END IF;
    IF here THEN
        -- What is moved, from where to where: the down puts back this and nothing else.
        CREATE TABLE llm1586_moved (id uuid PRIMARY KEY, was_x double precision NOT NULL, was_y double precision NOT NULL,
                                                  now_x double precision NOT NULL, now_y double precision NOT NULL, pin boolean NOT NULL);
        INSERT INTO llm1586_moved
        SELECT o.id, o.x, o.y, v.x, v.y, o.id = inn AND (o.loiter_offset_x, o.loiter_offset_y) IS NOT DISTINCT FROM (-3, 2)
          FROM (VALUES (inn, 2288, 592, 2320, 592),
                       (pile, 2411, 648, 2256, 304),
                       ('0ea285f1-02aa-40be-8892-63683687b13c', 2406, 603, 2680, 610))      -- the crate
               v (id, was_x, was_y, x, y)
          JOIN village_object o ON o.id = v.id AND abs(o.x - v.was_x) < 0.01 AND abs(o.y - v.was_y) < 0.01;
        UPDATE village_object o SET x = m.now_x, y = m.now_y, loiter_offset_x = CASE WHEN m.pin THEN -1 ELSE o.loiter_offset_x END
          FROM llm1586_moved m WHERE o.id = m.id;
        SELECT array_agg(id) INTO went FROM llm1586_moved;
        -- What hangs on the Inn (storm debris) lies at the Inn's own spot, always
        -- (sim.placeDebris): it goes where the Inn goes, here and in the down.
        UPDATE village_object SET x = 2320 WHERE attached_to = inn AND x = 2288 AND y = 592;
    END IF;

    -- Room for the house, wherever one stands: nothing else that is solid in its footprint
    -- or on the tile before its door. Where this moved it, nothing on the ground before it
    -- either, nor in the pile's new place and before it: people are put there below.
    FOR thing IN
        SELECT o.id, a.name, r.what
          FROM (SELECT t.id AS self, 'the new Inn' AS what, floor(t.x / 32) - 4 AS x0, floor(t.x / 32) + 4 AS x1, floor(t.y / 32) - 7 AS y0, floor(t.y / 32) + 1 AS y1
                  FROM village_object t WHERE t.asset_id = inn_art
                UNION ALL
                SELECT t.id, 'the new Inn', floor(t.x / 32) + CASE WHEN here AND t.id = inn THEN -4 ELSE 1 END,
                       floor(t.x / 32) + CASE WHEN here AND t.id = inn THEN 4 ELSE 1 END, floor(t.y / 32) + 2, floor(t.y / 32) + 2
                  FROM village_object t WHERE t.asset_id = inn_art
                UNION ALL
                SELECT p.id, pa.name, floor(p.x / 32) - pa.footprint_left, floor(p.x / 32) + pa.footprint_right,
                       floor(p.y / 32) - pa.footprint_top, floor(p.y / 32) + pa.footprint_bottom + 1
                  FROM village_object p JOIN asset pa ON pa.id = p.asset_id
                 WHERE pa.is_obstacle AND p.id = pile AND p.id = ANY (went)) r
          JOIN village_object o ON o.id <> r.self AND o.attached_to IS NULL
          JOIN asset a ON a.id = o.asset_id AND a.is_obstacle
         WHERE floor(o.x / 32) - a.footprint_left <= r.x1 AND floor(o.x / 32) + a.footprint_right >= r.x0
           AND floor(o.y / 32) - a.footprint_top <= r.y1 AND floor(o.y / 32) + a.footprint_bottom >= r.y0
    LOOP
        RAISE EXCEPTION 'LLM-1586: % (%) stands where % comes', thing.name, thing.id, thing.what;
    END LOOP;

    -- Whoever is inside an Inn, wherever it stands, is saved on its door's tile
    -- (sim/inside_door). An actor's saved tile counts from world (0, 0).
    UPDATE actor a SET current_x = floor(o.x / 32) + 1, current_y = floor(o.y / 32) + 1
      FROM village_object o WHERE o.asset_id = inn_art AND a.inside_structure_id::text = o.id::text;
    IF NOT here THEN
        RETURN;
    END IF;

    -- People outside: out of the house to the ground before it, out of the pile to the tile
    -- before it, all free of solid things by the check above.
    UPDATE actor SET current_y = 20
     WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN 68 AND 76 AND floor(current_y) BETWEEN 11 AND 19;
    UPDATE actor a SET current_y = floor(p.y / 32) + pa.footprint_bottom + 1
      FROM village_object p JOIN asset pa ON pa.id = p.asset_id
     WHERE p.id = pile AND p.id = ANY (went) AND pa.is_obstacle AND a.inside_structure_id IS NULL
       AND floor(a.current_x) BETWEEN floor(p.x / 32) - pa.footprint_left AND floor(p.x / 32) + pa.footprint_right
       AND floor(a.current_y) BETWEEN floor(p.y / 32) - pa.footprint_top AND floor(p.y / 32) + pa.footprint_bottom;
END $$;

COMMIT;
