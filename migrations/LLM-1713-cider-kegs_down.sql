-- LLM-1713 down: the packhorse that the up put there goes, wherever it is, and the three keepers
-- buy mugs again. A line that somebody has changed since stays. A keg that is paid for waits,
-- and is paid back when its two days are over. Run it with an engine that still knows the kind
-- "pack", or after the engine is stopped.

BEGIN;

LOCK TABLE actor, actor_attribute, world_state IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF to_regclass('public.llm1713_changed') IS NULL THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM llm1713_changed WHERE what = 'packhorse')
       AND EXISTS (SELECT 1 FROM world_state WHERE carts @> '[{"id": "packhorse", "home": {"x": 82, "y": 5, "facing": "west"}}]') THEN
        UPDATE actor SET move_destination = NULL WHERE move_destination ->> 'kind' = 'cart' AND move_destination ->> 'cart_id' = 'packhorse';
        UPDATE world_state SET carts = (SELECT jsonb_agg(c) FROM jsonb_array_elements(carts) c WHERE c ->> 'id' <> 'packhorse');
    END IF;
    -- Only where both lines are still exactly what the up wrote, and each is there once.
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', (
               SELECT jsonb_agg(CASE WHEN e = s.mug THEN s.was ELSE e END ORDER BY n)
                 FROM jsonb_array_elements(t.params -> 'restock') WITH ORDINALITY v (e, n)
                WHERE e <> s.keg))
      FROM llm1713_changed s
     WHERE s.what = t.actor_id || ' ' || t.slug AND jsonb_typeof(t.params -> 'restock') = 'array'
       AND (SELECT count(*) FROM jsonb_array_elements(t.params -> 'restock') e WHERE e = s.mug) = 1
       AND (SELECT count(*) FROM jsonb_array_elements(t.params -> 'restock') e WHERE e = s.keg) = 1;
    DROP TABLE llm1713_changed;
END $$;

COMMIT;
