-- LLM-1580 down: the woodpile goes, the Meeting House is no hearth any more, and the town
-- has no wood. What it had, on the pile and on carts, goes back into the pack of the ox
-- cart's owner, who keeps the coins too: the older engine has no other place for it.
-- Apply with the engine stopped.

BEGIN;

DELETE FROM public.village_object WHERE id = '15800000-0000-4000-8000-0000000000a1';
UPDATE public.village_object SET tags = array_remove(tags, 'hearth'), hearth_lit_until = NULL
 WHERE id = '019d9dd0-27db-728f-843a-5c9276b340d1' AND 'hearth' = ANY (tags);
DELETE FROM public.setting WHERE key IN ('town_wood_low', 'town_wood_full');
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.world_state WHERE town_wood > 0 OR carts::text LIKE '%"town_wood"%')
       AND NOT EXISTS (SELECT 1 FROM public.world_state s, jsonb_array_elements(s.carts) c JOIN public.actor a ON a.id::text = c ->> 'owner' WHERE c ->> 'kind' = 'ox') THEN
        RAISE EXCEPTION 'LLM-1580 down: the town has firewood, and there is no owner of an ox cart to give it to';
    END IF;
END $$;
INSERT INTO public.actor_inventory (actor_id, item_kind, quantity, snapshot_gen)
SELECT owner.id, 'firewood', s.town_wood + COALESCE((SELECT sum((c ->> 'town_wood')::int) FROM jsonb_array_elements(s.carts) c), 0), (SELECT COALESCE(max(snapshot_gen), 0) FROM public.actor_inventory)
  FROM public.world_state s
 CROSS JOIN LATERAL (SELECT a.id FROM jsonb_array_elements(s.carts) c JOIN public.actor a ON a.id::text = c ->> 'owner' WHERE c ->> 'kind' = 'ox' ORDER BY c ->> 'id' LIMIT 1) owner
 WHERE s.town_wood > 0 OR s.carts::text LIKE '%"town_wood"%'
ON CONFLICT (actor_id, item_kind) DO UPDATE SET quantity = actor_inventory.quantity + EXCLUDED.quantity;
UPDATE public.world_state SET carts = (SELECT jsonb_agg(c - 'town_wood' ORDER BY n) FROM jsonb_array_elements(carts) WITH ORDINALITY e (c, n))
 WHERE carts::text LIKE '%"town_wood"%';
ALTER TABLE public.world_state DROP COLUMN IF EXISTS town_wood;

COMMIT;
