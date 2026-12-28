-- LLM-1542 down: everybody is in the village again. Same engine-stopped caveat as the up.
--
-- First the purse and the pack go back to what he left at home, so nothing is lost. The
-- wear of single worn goods is dropped: they come back as new. A guest who had left is
-- deleted, or an older engine would put him into the village; what people remember of
-- him goes with him.

BEGIN;

DELETE FROM public.actor WHERE presence = 'left';

UPDATE public.actor SET coins = coins + away_coins WHERE presence = 'away';

INSERT INTO public.actor_inventory AS home (actor_id, item_kind, quantity, snapshot_gen)
SELECT actor_id, item_kind, LEAST(quantity, 32767), 0
  FROM public.actor_away_item
ON CONFLICT (actor_id, item_kind) DO UPDATE
   SET quantity = LEAST(home.quantity + EXCLUDED.quantity, 32767),
       bought_from = NULL,
       bought_at = NULL;

DROP TABLE public.actor_away_item;
ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_presence_since;
ALTER TABLE public.actor DROP COLUMN presence, DROP COLUMN away_since, DROP COLUMN away_coins;

COMMIT;
