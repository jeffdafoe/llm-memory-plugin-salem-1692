-- LLM-1542 down: everybody is in the village again. Same engine-stopped caveat as the up.
--
-- First the purse and the pack go back to what he left at home, so no coin and no good is
-- lost. What is not kept: the wear of single worn goods, which come back as new, and who
-- the goods were bought of. A guest who had left is deleted, or an older engine would put
-- him into the village; what people remember of him goes with him.
--
-- actor_inventory.quantity is a smallint. If somebody has more of a good than it holds,
-- the down stops with his id, and nothing is changed.

BEGIN;

DO $$
DECLARE
    too_many text;
BEGIN
    SELECT string_agg(p.actor_id || ' ' || p.item_kind, ', ') INTO too_many
      FROM public.actor_away_item p
      LEFT JOIN public.actor_inventory home USING (actor_id, item_kind)
     WHERE p.quantity::bigint + COALESCE(home.quantity, 0) > 32767;
    IF too_many IS NOT NULL THEN
        RAISE EXCEPTION 'LLM-1542 down: more than actor_inventory can hold: %', too_many;
    END IF;
END $$;

DELETE FROM public.actor WHERE presence = 'left';

UPDATE public.actor SET coins = coins + away_coins WHERE presence = 'away';

INSERT INTO public.actor_inventory AS home (actor_id, item_kind, quantity, snapshot_gen)
SELECT actor_id, item_kind, quantity, 0
  FROM public.actor_away_item
ON CONFLICT (actor_id, item_kind) DO UPDATE
   SET quantity = home.quantity + EXCLUDED.quantity,
       bought_from = NULL,
       bought_at = NULL;

DROP TABLE public.actor_away_item;
ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_presence_since;
ALTER TABLE public.actor DROP COLUMN presence, DROP COLUMN away_since, DROP COLUMN away_coins;

COMMIT;
