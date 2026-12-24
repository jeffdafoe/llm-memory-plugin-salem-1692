-- LLM-1526 down: saved places are counted from the map's corner again, for the engine
-- before it. World (0,0) is tile (60, 112) there. Does nothing when they already are.

BEGIN;

-- Two runs at once: the second waits here, and then sees what the first one did.
LOCK TABLE public.actor IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF col_description('public.actor'::regclass,
                       (SELECT attnum FROM pg_attribute WHERE attrelid = 'public.actor'::regclass AND attname = 'current_x'))
       LIKE 'Village tile%' THEN
        UPDATE actor SET current_x = current_x + 60, current_y = current_y + 112;
        UPDATE actor
           SET move_destination = move_destination
               || jsonb_build_object('x', (move_destination ->> 'x')::numeric + 60, 'y', (move_destination ->> 'y')::numeric + 112)
         WHERE move_destination ->> 'kind' = 'position'
           AND jsonb_typeof(move_destination -> 'x') = 'number' AND jsonb_typeof(move_destination -> 'y') = 'number';
        UPDATE scene
           SET origin_position_x = origin_position_x + 60, origin_position_y = origin_position_y + 112,
               bound_anchor_x = bound_anchor_x + 60, bound_anchor_y = bound_anchor_y + 112;
        UPDATE visitor SET position_x = position_x + 60, position_y = position_y + 112;

        COMMENT ON COLUMN actor.current_x IS NULL;
        COMMENT ON COLUMN actor.current_y IS NULL;
        COMMENT ON COLUMN actor.move_destination IS NULL;
        COMMENT ON COLUMN scene.origin_position_x IS NULL;
        COMMENT ON COLUMN scene.origin_position_y IS NULL;
        COMMENT ON COLUMN scene.bound_anchor_x IS NULL;
        COMMENT ON COLUMN scene.bound_anchor_y IS NULL;
        COMMENT ON COLUMN visitor.position_x IS NULL;
        COMMENT ON COLUMN visitor.position_y IS NULL;
    END IF;
END $$;

COMMIT;
