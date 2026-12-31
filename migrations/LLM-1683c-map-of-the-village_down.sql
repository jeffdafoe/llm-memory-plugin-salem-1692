-- LLM-1646 down. The maps go out of every pack and shelf, with the line, the price and the kind.
-- Maps of other villages (learned entries) stay. While an order, a deal or the ledger names our
-- map, the foreign key stops this and nothing is changed: that has to be looked at by hand.

BEGIN;

UPDATE public.actor_attribute aa
   SET params = jsonb_set(aa.params, '{restock}',
           COALESCE((SELECT jsonb_agg(entry ORDER BY ord)
                       FROM jsonb_array_elements(aa.params->'restock') WITH ORDINALITY AS t(entry, ord)
                      WHERE entry->>'item' <> 'map'), '[]'::jsonb))
 WHERE aa.params->'restock' @> '[{"item": "map"}]'::jsonb;

DELETE FROM public.thing WHERE kind = 'map';
DELETE FROM public.item_recipe WHERE output_item = 'map';
DELETE FROM public.item_kind WHERE name = 'map';

COMMIT;
