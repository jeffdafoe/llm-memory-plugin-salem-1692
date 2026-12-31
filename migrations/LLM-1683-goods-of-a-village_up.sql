-- LLM-1683: a good can belong to a village.
--
-- Bread is bread in every village that a road leads to, because the game brings it. Two sorts of
-- goods are not the same everywhere: one that an owner has added to his own village, and one that
-- each village has its own of, such as a map.
--
--   of_village      this village has its own one of it. item/set writes it for a kind that it
--                   makes, a migration for one that each village has. A kind that comes with the
--                   game is shared: false. Kinds from before this that are not in the list below
--                   were made by the owner. (In our own village there are none.)
--   origin          a good of another village that somebody has brought: the id of that village,
--   origin_key      and what the good is called in the catalog there. The two together say which
--                   good it is. `name` is only our own short name for it (eel_pie~3f9a1c20b7d4),
--                   and nothing may be read out of it.
--   origin_village  the name of that village. The labels here are without it, and the engine
--                   adds it: "Eel pie of Beverly". It can also be "the other Beverly": a village
--                   that is set up again has its old name and another id.
--   told_by         the village that has described it to us, which can be a third one. One
--                   village can make us learn so many goods and no more, and this is what counts.
--
-- An engine from before this ignores the columns, and has a learned good as one of its own.

BEGIN;

DO $$
BEGIN
    -- Once: a good that comes with a later version of the game is not in this list.
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_schema = 'public' AND table_name = 'item_kind' AND column_name = 'of_village') THEN
        ALTER TABLE public.item_kind ADD COLUMN of_village boolean NOT NULL DEFAULT false;
        UPDATE public.item_kind SET of_village = true WHERE name NOT IN (
            'ale', 'apples', 'axe', 'blueberries', 'board', 'bog_ore', 'boots', 'bread', 'breeches',
            'brimmed_hat', 'business_repair', 'carrots', 'cheese', 'cider', 'cider_keg', 'cloak', 'coat',
            'coca_tea', 'corn', 'cornmeal', 'cuffed_boots', 'duck_pendant', 'equipment_service',
            'felt_hat', 'firewood', 'flour', 'fried_meat', 'frilly_dress', 'frilly_skirt', 'gloves',
            'gown', 'greenweed', 'hammer', 'hasty_pudding', 'headscarf', 'horn_lantern', 'horseshoe',
            'indigo', 'iron', 'iron_ward', 'journeycake', 'knee_socks', 'linen_shirt', 'log', 'logwood',
            'long_dress', 'madder', 'mantle', 'mantled_cloak', 'meat', 'mending', 'milk', 'nail',
            'nights_stay', 'parchment', 'porridge', 'quill_and_ink', 'raspberries', 'sage', 'salt',
            'scarf', 'shift', 'shovel', 'silver_locket', 'skillet', 'spectacles', 'stew', 'stockings',
            'straw_hat', 'suspenders', 'tallow_candle', 'tent', 'thread', 'vest', 'water', 'weld',
            'whalebone_charm', 'wheat', 'whetstone', 'witch_bottle');
    END IF;
END $$;

ALTER TABLE public.item_kind
    ADD COLUMN IF NOT EXISTS origin         uuid,
    ADD COLUMN IF NOT EXISTS origin_key     varchar(32),
    ADD COLUMN IF NOT EXISTS origin_village varchar(64),
    ADD COLUMN IF NOT EXISTS told_by        uuid;

ALTER TABLE public.item_kind DROP CONSTRAINT IF EXISTS item_kind_origin_whole;
ALTER TABLE public.item_kind ADD CONSTRAINT item_kind_origin_whole
    CHECK (num_nonnulls(origin, origin_key, origin_village, told_by) IN (0, 4)
       AND (origin IS NULL OR NOT of_village AND strpos(name, '~') > 0)); -- item/set refuses such a name

CREATE UNIQUE INDEX IF NOT EXISTS item_kind_origin ON public.item_kind (origin, origin_key) WHERE origin IS NOT NULL;

COMMIT;
