-- LLM-1580: a fire in the Meeting House, with wood that the town buys (sim/town_wood.go).
--
-- world_state.town_wood: the bundles on the town's pile. Those that a cart still has are in
-- world_state.carts. Any village has the column.
--
-- The rest only where the Meeting House stands as we have built it (LLM-1303) and the
-- lumberyard's woodpiles are in the catalog (LLM-1529), so not in a new village:
--   * the Meeting House gets the tag 'hearth';
--   * a woodpile stands in the grass right of the path, tile (22, -42), with the tag
--     'town-wood', which makes it show the town's wood and nobody's. It has no name, so it
--     is no place to the villagers, and gives no wood. The ox cart has a free way past it.
-- The pile begins bare. The town buys in winter when the ox cart next goes on its round.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard deploy
-- order). A rerun changes nothing.

BEGIN;

ALTER TABLE public.world_state ADD COLUMN IF NOT EXISTS town_wood integer NOT NULL DEFAULT 0;
ALTER TABLE public.world_state DROP CONSTRAINT IF EXISTS world_state_town_wood_check;
ALTER TABLE public.world_state ADD CONSTRAINT world_state_town_wood_check CHECK (town_wood >= 0);

LOCK TABLE village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house  CONSTANT uuid := '019d9dd0-27db-728f-843a-5c9276b340d1';
    built  CONSTANT uuid := 'ff72e4d7-9e03-4405-81ab-1304fbd4549e';
    pile   CONSTANT uuid := '15800000-0000-4000-8000-0000000000a1';
    basket CONSTANT uuid := '428e05f7-6b48-5930-907c-16a688a4b55c';
    bad integer;
    came integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = house AND asset_id = built) OR NOT EXISTS (SELECT 1 FROM asset WHERE id = basket) THEN
        RETURN;
    END IF;
    UPDATE village_object SET tags = array_append(tags, 'hearth') WHERE id = house AND NOT 'hearth' = ANY (tags);

    -- Not in the way of anything solid, the tile before it included, and not where people
    -- wait.
    SELECT count(*) INTO bad
      FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.id <> pile AND o.attached_to IS NULL AND NOT EXISTS (SELECT 1 FROM village_object WHERE id = pile)
       AND ((a.is_obstacle AND floor(o.x / 32) - a.footprint_left <= 23 AND floor(o.x / 32) + a.footprint_right >= 21
                           AND floor(o.y / 32) - a.footprint_top <= -42 AND floor(o.y / 32) + a.footprint_bottom >= -43)
            OR (a.is_obstacle AND 22 BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
                              AND -41 BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom)
            OR (o.loiter_offset_x IS NOT NULL AND floor(o.x / 32) + o.loiter_offset_x BETWEEN 21 AND 23
                           AND floor(o.y / 32) + o.loiter_offset_y BETWEEN -43 AND -42));
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1580: % thing(s) stand where the town''s woodpile comes', bad;
    END IF;
    -- snapshot_gen is that of the last checkpoint, so the next one keeps the row.
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, tags, snapshot_gen)
    VALUES (pile, 22 * 32 + 16, -42 * 32 + 16, 'home', 'empty', '', basket, NULL, 'closed', ARRAY['town-wood'], (SELECT last_value FROM village_object_snapshot_gen_seq))
    ON CONFLICT (id) DO NOTHING;
    GET DIAGNOSTICS came = ROW_COUNT;
    -- Whoever stands there steps out before it.
    UPDATE actor SET current_x = 22, current_y = -41
     WHERE came > 0 AND inside_structure_id IS NULL AND floor(current_x) BETWEEN 21 AND 23 AND floor(current_y) BETWEEN -43 AND -42;
END $$;

COMMIT;
