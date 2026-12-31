-- LLM-1581 down: no home has wood of its own any more, and that wood is gone: it was never in a
-- pack. What the town has bought or keeps for others is the town's, so it goes to the wood for the
-- fire in the Meeting House: the pile's to the pile, a cart's to what of the town's lies on it.
-- Apply with the engine stopped.

BEGIN;

DELETE FROM public.setting WHERE key IN ('home_wood_enabled', 'home_wood_minutes_per_bundle', 'home_fire_hours_per_day', 'home_fire_hours_empty_days',
    'home_fire_winter_percent', 'home_fire_spring_percent', 'home_fire_summer_percent', 'home_fire_autumn_percent',
    'cold_home_per_minute_x100', 'town_share_purse', 'town_share_load');
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'world_state' AND column_name = 'town_share') THEN
        UPDATE public.world_state SET town_wood = town_wood + COALESCE((town_share ->> 'set_aside')::integer, 0);
    END IF;
END $$;
UPDATE public.world_state
   SET carts = (SELECT jsonb_agg(CASE WHEN more.n > 0 THEN jsonb_set(c - 'share_wood' - 'house_wood', '{town_wood}', to_jsonb(COALESCE((c ->> 'town_wood')::integer, 0) + more.n))
                                      ELSE c - 'share_wood' - 'house_wood' END ORDER BY i)
                  FROM jsonb_array_elements(carts) WITH ORDINALITY e (c, i)
                 CROSS JOIN LATERAL (SELECT COALESCE((c ->> 'share_wood')::integer, 0)
                                          + COALESCE((SELECT sum(v::integer) FROM jsonb_each_text(c -> 'house_wood') h (k, v)), 0)::integer AS n) more)
 WHERE carts::text LIKE '%"share_wood"%' OR carts::text LIKE '%"house_wood"%';
ALTER TABLE public.world_state DROP COLUMN IF EXISTS town_share;
ALTER TABLE public.village_object DROP COLUMN IF EXISTS home_wood;

COMMIT;
