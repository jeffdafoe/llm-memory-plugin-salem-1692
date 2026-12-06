-- LLM-1258 down: the Mill back in the Yellow Tower, where it stood, with its
-- old visitors' pin (0, 2); the torch back where it stood; the race's tiles
-- back to the ground they were. The Mill asset goes; if anything other than
-- the Mill placement stands in it (placed in the editor since), this fails
-- rather than leave that placement without art. So does a Mill moved or
-- re-pinned since the up, rather than lose that edit. The torch goes back
-- only from where the up put it, and a race tile only while it is still the
-- shallow water the up made it: one edited since is left as it is. A
-- terrain grid not 200 x 180 fails it rather than restore the wrong tiles.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    mill_art CONSTANT uuid := '1d3b6a52-6f0e-4c58-9a4e-5b8c1e7f2a61';
    old_art  CONSTANT uuid := '50d047fe-6e0e-4969-85a1-ea8158a3f2d8';
    mill     CONSTANT uuid := 'b6f5fdfb-ca48-492d-978e-55239b8e53a1';
    torch    CONSTANT uuid := '81807497-c868-4edd-a692-35d0f3b355e7';
    shallow  CONSTANT integer := 5;
    tiles    integer[][] := ARRAY[
        [8348, 3],  -- tile (148, 41)
        [8548, 2],  -- tile (148, 42)
        [8747, 2],  -- tile (147, 43)
        [8748, 3],  -- tile (148, 43)
        [8947, 2],  -- tile (147, 44)
        [8948, 3],  -- tile (148, 44)
        [9147, 3],  -- tile (147, 45)
        [9148, 2],  -- tile (148, 45)
        [9347, 3],  -- tile (147, 46)
        [9348, 2],  -- tile (148, 46)
        [9547, 3],  -- tile (147, 47)
        [9548, 3],  -- tile (148, 47)
        [9549, 3],  -- tile (149, 47)
        [9747, 3],  -- tile (147, 48)
        [9748, 3],  -- tile (148, 48)
        [9749, 3],  -- tile (149, 48)
        [9750, 3],  -- tile (150, 48)
        [9943, 3],  -- tile (143, 49)
        [9944, 3],  -- tile (144, 49)
        [9945, 3],  -- tile (145, 49)
        [9946, 3],  -- tile (146, 49)
        [9947, 2],  -- tile (147, 49)
        [9948, 3],  -- tile (148, 49)
        [9949, 3],  -- tile (149, 49)
        [9950, 3],  -- tile (150, 49)
        [10142, 2],  -- tile (142, 50)
        [10143, 3],  -- tile (143, 50)
        [10144, 3],  -- tile (144, 50)
        [10145, 3],  -- tile (145, 50)
        [10146, 3],  -- tile (146, 50)
        [10147, 3],  -- tile (147, 50)
        [10148, 3],  -- tile (148, 50)
        [10149, 3]  -- tile (149, 50)
    ];
    grid bytea;
    gw integer;
    gh integer;
    i integer;
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = mill_art AND id <> mill) THEN
        RAISE EXCEPTION 'LLM-1258 down: another placement stands in the Mill art';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE id = mill AND asset_id = mill_art) THEN
        IF NOT EXISTS (SELECT 1 FROM asset WHERE id = old_art) THEN
            RAISE EXCEPTION 'LLM-1258 down: the Yellow Tower asset is gone; the Mill would have no art';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mill
                        AND (x, y, loiter_offset_x, loiter_offset_y) IS NOT DISTINCT FROM (2928::double precision, -2064::double precision, 3, 2)) THEN
            RAISE EXCEPTION 'LLM-1258 down: the Mill was moved or re-pinned since the up; put it back at (2928, -2064) with pin (3, 2) first';
        END IF;
        -- The old art has only its default state.
        UPDATE village_object
           SET asset_id = old_art, x = 2968.2734375, y = -2048.52978515625, loiter_offset_x = 0, loiter_offset_y = 2,
               current_state = 'default'
         WHERE id = mill;
        UPDATE village_object SET x = 2839.93994140625, y = -2036.3212890625 WHERE id = torch AND x = 2928 AND y = -2000;
        SELECT width, height, data INTO gw, gh, grid FROM village_terrain WHERE id = 1 FOR UPDATE;
        IF grid IS NOT NULL THEN
            IF (gw, gh, length(grid)) IS DISTINCT FROM (200, 180, 200 * 180) THEN
                RAISE EXCEPTION 'LLM-1258 down: the terrain grid is % x % (% bytes), not the 200 x 180 the race was dug in', gw, gh, length(grid);
            END IF;
            FOR i IN 1 .. array_length(tiles, 1) LOOP
                IF get_byte(grid, tiles[i][1]) = shallow THEN
                    grid := set_byte(grid, tiles[i][1], tiles[i][2]);
                END IF;
            END LOOP;
            UPDATE village_terrain SET data = grid, updated_by = 'LLM-1258 down', updated_at = now() WHERE id = 1 AND data IS DISTINCT FROM grid;
        END IF;
    END IF;

    DELETE FROM asset_slot WHERE asset_id = mill_art;
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = mill_art;
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = mill_art;
    DELETE FROM asset_state WHERE asset_id = mill_art;
    DELETE FROM asset WHERE id = mill_art;
END $$;

COMMIT;
