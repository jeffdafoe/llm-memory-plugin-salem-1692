-- LLM-1261 slice 1: the distributor stocks iron, and the iron chain's price
-- anchors move up to what the village actually pays.
--
-- Why now, ahead of the bloomery: bar iron has been import-only since LLM-442,
-- and the factor sells it to Josiah. But Josiah never had an `iron` restock
-- entry (LLM-442 only seeded six bars into his inventory), so no "## Restocking"
-- line ever told him to buy it and "## What your wares fetch" never priced it.
-- Imports fell from about 29 bars a week (Sep 7 - Oct 26) to about 13 (since
-- Nov 2) and the forge ran dry in late November. The entry gives him a standing
-- line for iron now, and it is the channel the bloomery will sell through later.
--
-- CAP 20. Ezekiel draws 25-30 bars a week when he can get them; twenty on the
-- shelf covers most of a week without tying up the distributor's purse.
--
-- PRICE ANCHORS (item_recipe wholesale / retail). The iron anchor of 2 / 3 was a
-- placeholder: live, Josiah sells to Ezekiel at about 6 a bar and buys from the
-- factor at about 4 (agent_action_log, 28 days to 2026-12-06). The goods made
-- from iron sat below their own input: Ezekiel sold whetstones at about 5.4
-- while paying about 6 for the bar.
--
--     iron               2 / 3   ->  5 / 7
--     whetstone          2 / 4   ->  7 / 9    (1 iron each)
--     horseshoe          2 / 3   ->  4 / 6    (2 per iron)
--     equipment_service  6 / 10  ->  6 / 15   (moves WITH the whetstone)
--
-- The smith buys his bar at the distributor's retail (7), so each good's
-- WHOLESALE covers it: a whetstone at 7, two horseshoes at 8.
--
-- The whetstone and the service are ONE CHANGE. The wright's ask is built from
-- the catalog margin, service retail less the stone's retail
-- (perception/equipment_service.go, wrightServiceAsk): 10 - 4 = 6 as designed,
-- and 15 - 9 = 6 after. Moving one without the other would change his margin,
-- so the pair is applied only when BOTH rows still hold their old values; if
-- either has drifted (an operator reprice through umbilical recipe/set), both
-- are left alone and a NOTICE says why. Iron and horseshoe stand alone and are
-- guarded the same way. A row that is missing entirely is an error: every one
-- of them is created by an earlier migration (LLM-442, LLM-648, LLM-845).
--
-- item_recipe is an engine-owned reference table read at boot, so the deploy's
-- post-migration restart picks the new anchors up.
--
-- actor_attribute is CHECKPOINT-WRITTEN. The deploy runs migrations with the
-- engine stopped, so the restock merge applies cleanly and the next boot derives
-- the new RestockPolicy. Same per-kind merge as LLM-592: an existing iron entry
-- (an operator's) is never rewritten.

BEGIN;

DO $$
DECLARE
    distributor_id uuid;
    stone_w int; stone_r int;
    svc_w   int; svc_r   int;
    r record;
BEGIN
    -- Every anchor row must exist; a missing one means the catalog is not what
    -- this migration was written against.
    IF (SELECT count(*) FROM item_recipe
         WHERE output_item IN ('iron', 'whetstone', 'horseshoe', 'equipment_service')) <> 4 THEN
        RAISE EXCEPTION 'LLM-1261: expected item_recipe rows for iron, whetstone, horseshoe and equipment_service';
    END IF;

    -- Standalone anchors: applied, already at target, or skipped for drift.
    FOR r IN SELECT * FROM (VALUES ('iron', 2, 3, 5, 7), ('horseshoe', 2, 3, 4, 6))
                 AS t(item, old_w, old_r, new_w, new_r)
    LOOP
        UPDATE item_recipe SET wholesale_price = r.new_w, retail_price = r.new_r, updated_at = now()
         WHERE output_item = r.item AND wholesale_price = r.old_w AND retail_price = r.old_r;
        IF FOUND THEN
            RAISE NOTICE 'LLM-1261: % anchor % / % -> % / %', r.item, r.old_w, r.old_r, r.new_w, r.new_r;
        ELSIF EXISTS (SELECT 1 FROM item_recipe WHERE output_item = r.item
                         AND wholesale_price = r.new_w AND retail_price = r.new_r) THEN
            RAISE NOTICE 'LLM-1261: % anchor already at % / %', r.item, r.new_w, r.new_r;
        ELSE
            RAISE NOTICE 'LLM-1261: % anchor has drifted from % / %; left alone', r.item, r.old_w, r.old_r;
        END IF;
    END LOOP;

    -- The whetstone / service pair moves together or not at all. Both rows are
    -- locked before the check so nothing can reprice one between the check and
    -- the update.
    SELECT wholesale_price, retail_price INTO stone_w, stone_r FROM item_recipe WHERE output_item = 'whetstone' FOR UPDATE;
    SELECT wholesale_price, retail_price INTO svc_w,   svc_r   FROM item_recipe WHERE output_item = 'equipment_service' FOR UPDATE;
    IF stone_w = 2 AND stone_r = 4 AND svc_w = 6 AND svc_r = 10 THEN
        UPDATE item_recipe SET wholesale_price = 7, retail_price = 9, updated_at = now()
         WHERE output_item = 'whetstone';
        UPDATE item_recipe SET retail_price = 15, updated_at = now()
         WHERE output_item = 'equipment_service';
        RAISE NOTICE 'LLM-1261: whetstone 2 / 4 -> 7 / 9 and equipment_service retail 10 -> 15 (wright margin stays 6)';
    ELSIF stone_w = 7 AND stone_r = 9 AND svc_w = 6 AND svc_r = 15 THEN
        RAISE NOTICE 'LLM-1261: whetstone / equipment_service pair already at target';
    ELSE
        RAISE NOTICE 'LLM-1261: whetstone % / % with equipment_service % / % has drifted from 2 / 4 with 6 / 10; both left alone',
            stone_w, stone_r, svc_w, svc_r;
    END IF;

    -- Josiah's iron line. Pinned to his actor id rather than "whoever keeps the
    -- distributor-tagged object", so a second tagged object or a change of keeper
    -- can never send the line (or its rollback) to someone else.
    distributor_id := '019dcac2-e78a-715e-91b7-101f339b0891';
    IF NOT EXISTS (SELECT 1 FROM actor WHERE id = distributor_id) THEN
        -- Fresh schema-only database (the integration harness) - nothing to do.
        RETURN;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM actor_attribute
                    WHERE actor_id = distributor_id AND slug = 'merchant') THEN
        RAISE EXCEPTION 'LLM-1261: the distributor has no merchant actor_attribute row to hold the iron line';
    END IF;

    UPDATE actor_attribute aa
       SET params = jsonb_set(
               aa.params,
               '{restock}',
               COALESCE(aa.params->'restock', '[]'::jsonb)
                   || jsonb_build_array(jsonb_build_object('item', 'iron', 'source', 'buy', 'max', 20)))
     WHERE aa.actor_id = distributor_id
       AND aa.slug = 'merchant'
       AND NOT (COALESCE(aa.params->'restock', '[]'::jsonb)
                @> jsonb_build_array(jsonb_build_object('item', 'iron')));

    IF NOT EXISTS (SELECT 1 FROM actor_attribute aa
                    WHERE aa.actor_id = distributor_id
                      AND aa.slug = 'merchant'
                      AND aa.params->'restock' @> jsonb_build_array(jsonb_build_object('item', 'iron'))) THEN
        RAISE EXCEPTION 'LLM-1261: the distributor iron line is still missing after the merge';
    END IF;
END $$;

COMMIT;
