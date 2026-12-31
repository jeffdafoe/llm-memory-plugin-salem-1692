-- LLM-1581: the town's woodpile (LLM-1580) gets a name, "Town Woodpile", and a place to stand
-- before it, so that people can go there.
--
-- The homes get no woodpile of their own: a small one is in the picture of each house (Jeff,
-- 2026-12-31).
--
-- A village without that pile keeps as it is. ENGINE-OWNED. Apply with the engine STOPPED (stop
-- -> migrate -> start). A rerun changes nothing.

BEGIN;

LOCK TABLE village_object IN SHARE ROW EXCLUSIVE MODE;

-- The town's pile, and the tile before its middle to stand on, if that is still free: somebody
-- may have built there. Without it the engine takes the place that every such thing has.
DO $$
DECLARE
    town CONSTANT uuid := '15800000-0000-4000-8000-0000000000a1';
    bad integer;
BEGIN
    SELECT count(*) INTO bad
      FROM village_object p JOIN village_object o ON o.id <> p.id AND o.attached_to IS NULL JOIN asset a ON a.id = o.asset_id
     WHERE p.id = town AND a.is_obstacle
       AND floor(p.x / 32) BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
       AND floor(p.y / 32) + 1 BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom;
    IF bad > 0 THEN
        RAISE NOTICE 'LLM-1581: % thing(s) stand before the town''s woodpile; it gets no place of its own to stand', bad;
    END IF;
    UPDATE village_object
       SET display_name = 'Town Woodpile', loiter_offset_x = CASE WHEN bad = 0 THEN 0 END, loiter_offset_y = CASE WHEN bad = 0 THEN 1 END
     WHERE id = town AND display_name = '';
END $$;

COMMIT;
