-- LLM-1656: gives the goods on the shelves back to their owners, and drops the column.
-- Apply with the engine stopped. What an owner knew of a good (wear, whom he bought it of)
-- stays with those that he has in his pack; what was on the shelf comes back as new.

BEGIN;

INSERT INTO public.actor_inventory (actor_id, item_kind, quantity, snapshot_gen)
SELECT (o.store->>'owner')::uuid, g.key, sum((g.value->>'qty')::int), (SELECT COALESCE(max(snapshot_gen), 0) FROM public.actor_inventory)
  FROM public.village_object o, jsonb_each(o.store->'goods') g
 WHERE o.store IS NOT NULL AND (g.value->>'qty')::int > 0
   AND EXISTS (SELECT 1 FROM public.actor a WHERE a.id::text = o.store->>'owner')
 GROUP BY 1, 2
ON CONFLICT (actor_id, item_kind) DO UPDATE SET quantity = actor_inventory.quantity + EXCLUDED.quantity;

UPDATE public.village_object SET tags = array_remove(tags, 'store') WHERE 'store' = ANY (tags);
ALTER TABLE public.village_object DROP COLUMN IF EXISTS store;

COMMIT;
