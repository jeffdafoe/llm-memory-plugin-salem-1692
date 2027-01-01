-- LLM-1713: the cider mill gets a packhorse, and those who sell cider buy it by the keg (decided
-- by Jeff, 2027-01-01).
--
-- THE HORSE belongs to the mill's keeper and stands between his grinder and his cottage, on
-- tiles (82, 5) to (83, 6), facing west. "home" makes it go on rounds (engine/sim/cart_round.go,
-- carrier.go): by daylight, as soon as a keg is paid for, two at a time.
--
-- THE KEEPERS: Hannah Boggs, John Ellis and Josiah Thorne had a line to buy mugs (LLM-1561b).
-- It becomes a line to draw them, up to 25, so that a keg's twenty fit when five are left, and
-- one to buy a keg, one at a time. Only a line that is still there is changed, and nobody who
-- has a line for kegs already. Without the horse a keg would be carried, so both come together
-- or not at all.
--
-- Nothing at all where the mill has no keeper. ENGINE-OWNED data, read at boot; deploy.sh runs
-- stop -> migrate -> start. Convergent: a rerun puts no second horse anywhere, and leaves one
-- that is out or was moved as it is. llm1713_changed keeps the lines as they were and as this
-- wrote them, for the down.

BEGIN;

LOCK TABLE actor, actor_attribute, village_object, world_state IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    mill CONSTANT uuid := '019d98b1-5e4d-73fa-9fd3-21b119c37965';
    keeper text;
    bad integer;
    line record;
    mug CONSTANT jsonb := '{"item": "cider", "source": "produce", "max": 25}';
    keg CONSTANT jsonb := '{"item": "cider_keg", "source": "buy", "max": 1}';
BEGIN
    SELECT a.id::text INTO keeper FROM actor a JOIN village_object o ON o.owner_actor_id::text = a.id::text JOIN asset s ON s.id = o.asset_id
     WHERE o.id = mill AND s.name = 'Cider Mill' AND a.work_structure_id::text = mill::text;
    IF keeper IS NULL THEN
        RETURN;
    END IF;

    CREATE TABLE IF NOT EXISTS llm1713_changed (what text PRIMARY KEY, was jsonb, mug jsonb, keg jsonb);

    IF EXISTS (SELECT 1 FROM world_state, jsonb_array_elements(COALESCE(carts, '[]')) c
                WHERE c ->> 'id' = 'packhorse' AND (c -> 'home' IS NULL OR c ->> 'kind' <> 'pack' OR c ->> 'owner' IS DISTINCT FROM keeper)) THEN
        RAISE EXCEPTION 'LLM-1713: another packhorse is in the village, not the mill''s; take it away first (POST /cart/remove)';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM world_state, jsonb_array_elements(COALESCE(carts, '[]')) c WHERE c ->> 'id' = 'packhorse') THEN
        SELECT count(*) INTO bad FROM village_object o JOIN asset a ON a.id = o.asset_id
         WHERE o.attached_to IS NULL AND a.is_obstacle
           AND floor(o.x / 32) - a.footprint_left <= 83 AND floor(o.x / 32) + a.footprint_right >= 82
           AND floor(o.y / 32) - a.footprint_top <= 6 AND floor(o.y / 32) + a.footprint_bottom >= 5;
        IF bad > 0 THEN
            RAISE EXCEPTION 'LLM-1713: % thing(s) stand where the packhorse belongs', bad;
        END IF;
        UPDATE world_state SET carts = COALESCE(carts, '[]') || jsonb_build_array(jsonb_build_object(
            'id', 'packhorse', 'kind', 'pack', 'owner', keeper, 'x', 82, 'y', 5, 'facing', 'west',
            'home', jsonb_build_object('x', 82, 'y', 5, 'facing', 'west')));
        INSERT INTO llm1713_changed (what) VALUES ('packhorse') ON CONFLICT DO NOTHING;
    END IF;

    FOR line IN
        SELECT t.actor_id, t.slug, e.was, e.n
          FROM (VALUES ('70419d0c-3668-428c-8bd8-633993c3aa60', 'innkeeper'),       -- Hannah Boggs, the Inn
                       ('019da6b2-7074-7b19-ab19-89b6fc3a29a1', 'tavernkeeper'),    -- John Ellis, the Tavern
                       ('019dcac2-e78a-715e-91b7-101f339b0891', 'merchant')) v (actor, slug)     -- Josiah Thorne, the General Store
          JOIN actor_attribute t ON t.actor_id::text = v.actor AND t.slug = v.slug AND jsonb_typeof(t.params -> 'restock') = 'array'
         CROSS JOIN LATERAL (SELECT was, n FROM jsonb_array_elements(t.params -> 'restock') WITH ORDINALITY x (was, n)
                              WHERE was ->> 'item' = 'cider' AND was ->> 'source' = 'buy' ORDER BY n LIMIT 1) e
         WHERE NOT t.params -> 'restock' @> '[{"item": "cider_keg"}]' AND NOT t.params -> 'restock' @> '[{"item": "cider", "source": "produce"}]'
    LOOP
        UPDATE actor_attribute
           SET params = jsonb_set(params, '{restock}', jsonb_set(params -> 'restock', ARRAY[(line.n - 1)::text], mug) || jsonb_build_array(keg))
         WHERE actor_id = line.actor_id AND slug = line.slug;
        INSERT INTO llm1713_changed VALUES (line.actor_id || ' ' || line.slug, line.was, mug, keg)
        ON CONFLICT (what) DO UPDATE SET was = EXCLUDED.was, mug = EXCLUDED.mug, keg = EXCLUDED.keg;
    END LOOP;
END $$;

COMMIT;
