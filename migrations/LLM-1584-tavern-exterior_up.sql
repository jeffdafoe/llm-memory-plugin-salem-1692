-- LLM-1584: the Tavern has a new house: fieldstone below, ochre plaster and oak above, a
-- gabled porch of two storeys over the door, facing almost south (Jeff, 2026-12-25).
--
-- THE CATALOG, on every database. The asset "Tavern" and its two states keep their ids;
-- tools/structure-art/tavern.py makes the art, and its --check compares the numbers here
-- with it. The house is 420 px wide, where the old one was 292, so that a villager fits
-- its door:
--   * Two frames of 464x392, the anchor in the middle of its ground plan.
--   * Footprint L6 R6 T8 B1, the tiles that the art covers by half or more. The door is at
--     (3, 1), on the front row, so people come and go from the south, as before.
--   * The storm debris lies before the woodpile, left of the steps. The lit state's light
--     is a pair at the door's lantern and the taproom's window; the client uses only its
--     colour and flicker (window_light.gd).
--
-- THE PLACE, only where the Tavern stands where LLM-1224 put it, tile (47, 20):
--   * It moves two tiles east, to (49, 20), off the road on its west side. Its visitors
--     wait at (1, 2) of that, on the road, left of the steps. The row keeps its id.
--   * The stone path up to the cider mill ran where its east end now stands. From row 12
--     to the road it moves two tiles east, to columns 56 and 57. The old ground is kept in
--     llm1584_ground. Tiles are counted from world (0, 0), and their place in the grid is
--     worked out from its size: 220x180 has (0, 0) at tile (60, 112), 260x204 at (100, 136).
--   * The notice board, a crate and the Tavern's woodpile (LLM-1529) stood where the house
--     or the path now is. The board and the crate move across the path, to the bank, the
--     woodpile behind the house. A tile beside something solid costs a walker more
--     (OverhangSurcharge), so they stand clear of the path's east column: with something
--     on both its sides nobody would take it. One that stands anywhere else was moved
--     since, and is left there. A village without one is fine.
--   * Whoever stands where something solid comes steps to the free ground in front of it.
-- Another solid thing in the way fails the migration.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent: a
-- rerun writes the catalog as authored and leaves the place alone.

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
    old integer;
    n integer;
    tile record;
    thing record;
BEGIN
    IF (SELECT count(*) FROM asset_state WHERE asset_id = tavern_art AND state IN ('default', 'lit')) <> 2 THEN
        RAISE EXCEPTION 'LLM-1584: no Tavern asset with a day and a lit state (LLM-1224 makes it)';
    END IF;
    UPDATE asset
       SET anchor_x = (220.0 / 464.0)::double precision, anchor_y = (329.0 / 392.0)::double precision,
           footprint_left = 6, footprint_right = 6, footprint_top = 8, footprint_bottom = 1,
           door_offset_x = 3, door_offset_y = 1
     WHERE id = tavern_art;
    UPDATE asset_state s SET src_x = v.x, src_y = v.y, src_w = v.w, src_h = v.h
      FROM (VALUES ('default', 0, 0, 464, 392), ('lit', 464, 0, 464, 392)) v (state, x, y, w, h)
     WHERE s.asset_id = tavern_art AND s.state = v.state;
    UPDATE asset_state_light l SET offset_x = 50, offset_y = -24, pair_offset_x = 72
      FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = tavern_art AND s.state = 'lit';
    UPDATE asset_slot SET offset_x = 36, offset_y = 56 WHERE asset_id = tavern_art AND slot_name = 'debris';

    -- Only from where LLM-1224 and LLM-1225 left it: a rerun finds it moved, and a village
    -- that has it elsewhere, or not at all, keeps its own ground.
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = tavern AND asset_id = tavern_art AND x = 1520 AND y = 656) THEN
        RETURN;
    END IF;

    UPDATE village_object SET x = 1584 WHERE id = tavern OR (attached_to = tavern AND x = 1520 AND y = 656);
    UPDATE village_object SET loiter_offset_x = 1 WHERE id = tavern AND (loiter_offset_x, loiter_offset_y) = (-1, 2);

    UPDATE village_object o SET x = v.new_x, y = v.new_y
      FROM (VALUES ('019da70b-75c7-75e2-8511-c88c30fb7853'::uuid, 1712, 656, 1936, 656),       -- the notice board
                   ('620d0bf0-006a-4099-b136-a10b49eb2cb6', 1716, 462, 1876, 430),             -- the crate
                   ('10df0b54-3250-534f-8ca2-beaf29b17db9', 1682, 530, 1680, 336))             -- the woodpile
           v (id, x, y, new_x, new_y)
     WHERE o.id = v.id AND abs(o.x - v.x) < 0.01 AND abs(o.y - v.y) < 0.01;

    -- Nothing else that is solid stands in the house, in its door or on the tile before it.
    FOR thing IN
        SELECT o.id, a.name FROM village_object o JOIN asset a ON a.id = o.asset_id
         WHERE o.id <> tavern AND o.attached_to IS NULL AND a.is_obstacle
           AND ((floor(o.x / 32) - a.footprint_left <= 55 AND floor(o.x / 32) + a.footprint_right >= 43
                 AND floor(o.y / 32) - a.footprint_top <= 21 AND floor(o.y / 32) + a.footprint_bottom >= 12)
                OR (52 BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
                    AND 22 BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom))
    LOOP
        RAISE EXCEPTION 'LLM-1584: % (%) stands where the new Tavern comes', thing.name, thing.id;
    END LOOP;

    -- The path. The stones under the house and beside it go back to grass, those in the road
    -- to earth; the new ones lie on grass or earth.
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF FOUND THEN
        IF (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
            RAISE EXCEPTION 'LLM-1584: the land is % by %, not one this knows', wide, high;
        END IF;
        CREATE TABLE IF NOT EXISTS llm1584_ground (x integer, y integer, was integer NOT NULL, now integer NOT NULL, PRIMARY KEY (x, y));
        FOR tile IN
            SELECT c.x, r.y, CASE WHEN c.x IN (56, 57) OR (c.x = 55 AND r.y = 21) THEN 4 WHEN r.y = 21 THEN 1 ELSE 2 END AS kind
              FROM generate_series(53, 57) c (x), generate_series(12, 21) r (y)
        LOOP
            spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
            old := get_byte(land, spot);
            CONTINUE WHEN old = tile.kind OR (tile.kind <> 4 AND old <> 4);
            IF old NOT IN (1, 2, 3, 4) THEN
                RAISE EXCEPTION 'LLM-1584: tile (%, %) is %, not earth, grass or stone', tile.x, tile.y, old;
            END IF;
            INSERT INTO llm1584_ground VALUES (tile.x, tile.y, old, tile.kind) ON CONFLICT DO NOTHING;
            land := set_byte(land, spot, tile.kind);
        END LOOP;
        UPDATE village_terrain SET data = land, updated_by = 'LLM-1584', updated_at = now() WHERE id = 1;
    END IF;

    -- People: out of the house to the road before it, out of the board and the pile to the
    -- tile before each. An actor's saved tile counts from world (0, 0).
    UPDATE actor SET current_y = 22
     WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN 43 AND 55 AND floor(current_y) BETWEEN 12 AND 21;
    UPDATE actor a SET current_y = floor(o.y / 32) + 1
      FROM village_object o
     WHERE o.id IN ('019da70b-75c7-75e2-8511-c88c30fb7853', '10df0b54-3250-534f-8ca2-beaf29b17db9')
       AND a.inside_structure_id IS NULL AND floor(a.current_x) BETWEEN floor(o.x / 32) - 1 AND floor(o.x / 32) + 1
       AND floor(a.current_y) BETWEEN floor(o.y / 32) - 1 AND floor(o.y / 32);

    SELECT count(*) INTO n FROM village_object WHERE id = tavern AND (asset_id, x, y) = (tavern_art, 1584, 656);
    IF n <> 1 THEN
        RAISE EXCEPTION 'LLM-1584: the Tavern did not move';
    END IF;
END $$;

COMMIT;
