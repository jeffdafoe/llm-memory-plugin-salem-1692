-- LLM-1581 down: no home has wood of its own any more, and the town keeps none for them. The
-- wood was never in a pack and nobody paid for the first of it, so it goes with the columns.
-- Apply with the engine stopped.

BEGIN;

DELETE FROM public.setting WHERE key IN ('home_wood_enabled', 'home_wood_minutes_per_bundle', 'home_fire_hours_per_day',
    'home_fire_winter_percent', 'home_fire_spring_percent', 'home_fire_summer_percent', 'home_fire_autumn_percent',
    'cold_home_per_minute_x100', 'town_share_purse', 'town_share_load');
-- What the town has bought for others and a cart still has goes with it.
UPDATE public.world_state SET carts = (SELECT jsonb_agg(c - 'share_wood' - 'house_wood' ORDER BY n) FROM jsonb_array_elements(carts) WITH ORDINALITY e (c, n))
 WHERE carts::text LIKE '%"share_wood"%' OR carts::text LIKE '%"house_wood"%';
ALTER TABLE public.world_state DROP COLUMN IF EXISTS town_share;
ALTER TABLE public.village_object DROP COLUMN IF EXISTS home_wood;

COMMIT;
