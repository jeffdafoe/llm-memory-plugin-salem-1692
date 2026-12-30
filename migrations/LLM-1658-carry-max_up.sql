-- LLM-1658: each item says how much of it a person can carry.
--
-- item_kind.carry_max: the most of this good that one person has with him while he is away from
-- his own shop, 0 for no limit (sim/cart_load.go). It takes the place of the fixed rule for
-- wood of LLM-1578, whose two numbers stay: 5 bundles of firewood and 2 boards.
--
-- THE NUMBERS are at or above the most that ever changed hands at once in the 2,796 sales from
-- 2026-11-30 to 2026-12-30, so that no ordinary deal is refused. They stop a man with 400
-- baskets of corn. An operator changes one with the umbilical's /item/set.
--
-- Without a limit: what is eaten where it is served, services, and anything that is not named
-- here.
--
-- REFERENCE DATA, read at boot. A limit that somebody has set already stays.

BEGIN;

ALTER TABLE public.item_kind ADD COLUMN IF NOT EXISTS carry_max integer NOT NULL DEFAULT 0;
ALTER TABLE public.item_kind DROP CONSTRAINT IF EXISTS item_kind_carry_max_not_negative;
ALTER TABLE public.item_kind ADD CONSTRAINT item_kind_carry_max_not_negative CHECK (carry_max >= 0);

UPDATE public.item_kind k SET carry_max = v.most
  FROM (VALUES
    -- heavy
    ('firewood', 5), ('board', 2), ('log', 12), ('cider_keg', 1), ('iron', 12), ('bog_ore', 10),
    -- by the sack, the basket and the flask
    ('corn', 20), ('cornmeal', 20), ('wheat', 20), ('flour', 20), ('water', 20), ('milk', 15), ('salt', 15),
    ('apples', 20), ('carrots', 20), ('blueberries', 20), ('raspberries', 20), ('sage', 12), ('greenweed', 12),
    -- food and drink to take along
    ('meat', 20), ('cheese', 15), ('bread', 12), ('journeycake', 12), ('ale', 12), ('cider', 12), ('coca_tea', 12),
    -- tools
    ('shovel', 10), ('axe', 5), ('hammer', 5), ('skillet', 5), ('whetstone', 10), ('horseshoe', 10), ('horn_lantern', 5), ('tent', 2),
    -- small things
    ('nail', 30), ('thread', 25), ('parchment', 25), ('tallow_candle', 15), ('quill_and_ink', 5), ('spectacles', 5),
    ('whalebone_charm', 10), ('silver_locket', 10), ('duck_pendant', 5), ('witch_bottle', 5),
    ('indigo', 10), ('logwood', 10), ('madder', 10), ('weld', 10),
    -- clothes
    ('boots', 5), ('cuffed_boots', 5), ('gloves', 5), ('scarf', 5), ('headscarf', 5), ('knee_socks', 5), ('stockings', 5), ('suspenders', 5),
    ('linen_shirt', 5), ('vest', 5), ('cloak', 5), ('mantle', 5), ('mantled_cloak', 5), ('long_dress', 5), ('frilly_dress', 5), ('frilly_skirt', 5),
    ('straw_hat', 5), ('felt_hat', 5), ('brimmed_hat', 5)
  ) v (name, most)
 WHERE k.name = v.name AND k.carry_max = 0;

COMMIT;
