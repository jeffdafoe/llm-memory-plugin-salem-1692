-- LLM-1526, step 1: saved places are counted from the village's fixed point.
--
-- WHY. The engine counts tiles from the map's north-west corner, and it saved villagers,
-- walks, scenes and visitors with those numbers. When the map grows to the west or the
-- north, that corner moves, and every saved number would mean another spot. Buildings and
-- trees never had this problem: they are measured from world (0,0). From now on the saved
-- places are counted from there too (sim.VillageTile), so the map can grow on any side and
-- no saved row changes.
--
-- WHAT. World (0,0) is tile (60, 112) of today's map, so 60 comes off every saved x and 112
-- off every saved y. Nobody moves: the engine adds the same numbers when it loads
-- (sim.PadX, sim.PadY). West and north of world (0,0) a saved number is negative.
--
--   actor.current_x / current_y
--   actor.move_destination      only a walk to a spot; the others name a building or a thing
--   scene.origin_position_x / _y, scene.bound_anchor_x / _y (null for a building's scene)
--   visitor.position_x / _y
--
-- 60 and 112 are written out here on purpose: they are what the old numbers were made with,
-- whatever the map's size is when this runs.
--
-- ONCE ONLY. A second run would shift everybody again. The comment on actor.current_x says
-- which way the numbers are counted; it is set in the same transaction and checked first.
--
-- ENGINE-OWNED TABLES. Apply with the engine STOPPED (stop -> migrate -> start, the
-- standard deploy order). The engine and this file belong together: the engine before
-- LLM-1526 would read these numbers 60 and 112 tiles off, so going back to it needs the
-- _down file first.

BEGIN;

-- Two runs at once: the second waits here, and then sees what the first one did.
LOCK TABLE public.actor IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
BEGIN
    IF col_description('public.actor'::regclass,
                       (SELECT attnum FROM pg_attribute WHERE attrelid = 'public.actor'::regclass AND attname = 'current_x'))
       LIKE 'Village tile%' THEN
        RAISE NOTICE 'LLM-1526: the saved places are counted from world (0,0) already';
        RETURN;
    END IF;

    -- A walk to a spot has whole numbers for x and y, or the engine drops it at the load.
    CREATE TEMP TABLE llm1526_walk ON COMMIT DROP AS
    SELECT id, move_destination AS was FROM actor
     WHERE move_destination ->> 'kind' = 'position'
       AND jsonb_typeof(move_destination -> 'x') = 'number' AND jsonb_typeof(move_destination -> 'y') = 'number';

    UPDATE actor SET current_x = current_x - 60, current_y = current_y - 112;
    UPDATE actor a
       SET move_destination = a.move_destination
           || jsonb_build_object('x', (a.move_destination ->> 'x')::numeric - 60, 'y', (a.move_destination ->> 'y')::numeric - 112)
      FROM llm1526_walk w WHERE w.id = a.id;
    UPDATE scene
       SET origin_position_x = origin_position_x - 60, origin_position_y = origin_position_y - 112,
           bound_anchor_x = bound_anchor_x - 60, bound_anchor_y = bound_anchor_y - 112;
    UPDATE visitor SET position_x = position_x - 60, position_y = position_y - 112;

    SELECT count(*) INTO bad FROM actor a JOIN llm1526_walk w ON w.id = a.id
     WHERE (a.move_destination ->> 'x')::numeric <> (w.was ->> 'x')::numeric - 60
        OR (a.move_destination ->> 'y')::numeric <> (w.was ->> 'y')::numeric - 112
        OR a.move_destination - 'x' - 'y' <> w.was - 'x' - 'y';
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1526: % walks were not converted', bad;
    END IF;

    COMMENT ON COLUMN actor.current_x IS 'Village tile (sim.VillageTile): counted from world (0,0), negative to the west. LLM-1526.';
    COMMENT ON COLUMN actor.current_y IS 'Village tile (sim.VillageTile): counted from world (0,0), negative to the north. LLM-1526.';
    COMMENT ON COLUMN actor.move_destination IS 'Where a walk goes; x and y are a village tile (sim.VillageTile). LLM-1526.';
    COMMENT ON COLUMN scene.origin_position_x IS 'Village tile (sim.VillageTile). LLM-1526.';
    COMMENT ON COLUMN scene.origin_position_y IS 'Village tile (sim.VillageTile). LLM-1526.';
    COMMENT ON COLUMN scene.bound_anchor_x IS 'Village tile (sim.VillageTile). LLM-1526.';
    COMMENT ON COLUMN scene.bound_anchor_y IS 'Village tile (sim.VillageTile). LLM-1526.';
    COMMENT ON COLUMN visitor.position_x IS 'Village tile (sim.VillageTile). LLM-1526.';
    COMMENT ON COLUMN visitor.position_y IS 'Village tile (sim.VillageTile). LLM-1526.';
END $$;

COMMIT;
