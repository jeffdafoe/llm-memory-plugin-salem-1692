-- LLM-1261 slice 1 down: drop the distributor's iron line and put the iron
-- chain's price anchors back.
--
-- Mirrors the up: each standalone anchor is restored only where it still holds
-- this migration's value, and the whetstone / equipment_service pair is restored
-- only when BOTH rows still hold the up's values, so the wright's margin never
-- changes by half. A later live reprice is kept, with a NOTICE.
--
-- PROVENANCE LIMIT, the LLM-592 down rule: the iron entry is matched by its
-- EXACT value (item, source and cap together), so an operator who tuned the cap
-- keeps it; and a price row is matched by value. Neither match establishes
-- provenance. An identical iron entry that predated the up is removed, and a
-- price pair that already stood at the up's target before the up is reverted
-- to the old placeholder. Both are accepted: the targets were not live values
-- anywhere before this migration (argued in full in
-- LLM-592-distributor-clothing-restock_down.sql).
--
-- actor_attribute is checkpoint-written; apply with the engine stopped.

BEGIN;

DO $$
DECLARE
    distributor_id uuid;
    stone_w int; stone_r int;
    svc_w   int; svc_r   int;
    r record;
BEGIN
    FOR r IN SELECT * FROM (VALUES ('iron', 5, 7, 2, 3), ('horseshoe', 4, 6, 2, 3))
                 AS t(item, cur_w, cur_r, old_w, old_r)
    LOOP
        UPDATE item_recipe SET wholesale_price = r.old_w, retail_price = r.old_r, updated_at = now()
         WHERE output_item = r.item AND wholesale_price = r.cur_w AND retail_price = r.cur_r;
        IF NOT FOUND THEN
            RAISE NOTICE 'LLM-1261 down: % anchor is not at % / %; left alone', r.item, r.cur_w, r.cur_r;
        END IF;
    END LOOP;

    SELECT wholesale_price, retail_price INTO stone_w, stone_r FROM item_recipe WHERE output_item = 'whetstone' FOR UPDATE;
    SELECT wholesale_price, retail_price INTO svc_w,   svc_r   FROM item_recipe WHERE output_item = 'equipment_service' FOR UPDATE;
    IF stone_w = 7 AND stone_r = 9 AND svc_w = 6 AND svc_r = 15 THEN
        UPDATE item_recipe SET wholesale_price = 2, retail_price = 4, updated_at = now()
         WHERE output_item = 'whetstone';
        UPDATE item_recipe SET retail_price = 10, updated_at = now()
         WHERE output_item = 'equipment_service';
    ELSE
        RAISE NOTICE 'LLM-1261 down: whetstone % / % with equipment_service % / % is not the up''s 7 / 9 with 6 / 15; both left alone',
            stone_w, stone_r, svc_w, svc_r;
    END IF;

    -- Josiah, by actor id: the same pin as the up.
    distributor_id := '019dcac2-e78a-715e-91b7-101f339b0891';
    IF NOT EXISTS (SELECT 1 FROM actor WHERE id = distributor_id) THEN
        RETURN;
    END IF;

    -- Touch the merchant row only when it holds the exact entry the up added.
    UPDATE actor_attribute aa
       SET params = jsonb_set(
               aa.params,
               '{restock}',
               COALESCE(
                   (SELECT jsonb_agg(entry ORDER BY ord)
                      FROM jsonb_array_elements(aa.params->'restock')
                           WITH ORDINALITY AS t(entry, ord)
                     WHERE entry <> jsonb_build_object('item', 'iron', 'source', 'buy', 'max', 20)),
                   '[]'::jsonb))
     WHERE aa.actor_id = distributor_id
       AND aa.slug = 'merchant'
       AND EXISTS (SELECT 1 FROM jsonb_array_elements(aa.params->'restock') e
                    WHERE e = jsonb_build_object('item', 'iron', 'source', 'buy', 'max', 20));
    IF FOUND THEN
        RAISE NOTICE 'LLM-1261 down: Josiah''s merchant restock updated (iron line removed)';
    ELSE
        RAISE NOTICE 'LLM-1261 down: Josiah''s merchant restock has no matching iron line; left alone';
    END IF;
END $$;

COMMIT;
