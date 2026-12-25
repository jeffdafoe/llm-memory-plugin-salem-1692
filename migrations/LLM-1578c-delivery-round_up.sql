-- LLM-1578: the ox cart stands in the sawmill's yard, and those who buy wood keep more of
-- it (decided by Jeff, 2026-12-25).
--
-- THE CART belongs to the sawyer and has its place between the mill and the road, facing
-- west: the team on tiles (-30, -11) to (-29, -10), the cart behind it. LLM-1528 left that
-- ground free for it. "home" makes it a yard's cart (engine/sim/cart_round.go): it goes out
-- at 4 in the afternoon with the loads that are paid for. A cart with an owner in the
-- village is also what turns the limit on carrying wood on (engine/sim/cart_load.go).
--
-- THE STOCKS, so that a refill is a cartload: 12 firewood at the Bloomery, the Inn and the
-- Tavern, 16 at the General Store, 8 boards at the wright's. Only a line that is there
-- already is raised, and none is lowered.
--
-- Nothing at all where the sawmill has no sawyer. ENGINE-OWNED data, read at boot;
-- deploy.sh runs stop -> migrate -> start. Convergent: a rerun puts no second cart
-- anywhere, and leaves one that is out or was moved as it is. llm1578_changed keeps what
-- this did, so that the down undoes that and nothing else.

BEGIN;

LOCK TABLE actor_attribute, world_state IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    mill CONSTANT uuid := '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
    sawyer text;
    bad integer;
BEGIN
    SELECT a.id::text INTO sawyer FROM actor a JOIN village_object o ON o.owner_actor_id = a.id::text JOIN asset s ON s.id = o.asset_id
     WHERE o.id = mill AND s.name = 'Sawmill' AND a.work_structure_id::text = mill::text;
    IF sawyer IS NULL THEN
        RETURN;
    END IF;

    -- A stock line as it was and as it is now; and the cart, when it came from here.
    CREATE TABLE IF NOT EXISTS llm1578_changed (actor_id text NOT NULL, slug text NOT NULL, item text NOT NULL, was integer, now integer, PRIMARY KEY (actor_id, slug, item));
    CREATE TEMP TABLE llm1578_line ON COMMIT DROP AS
    SELECT t.actor_id::text AS actor_id, t.slug, v.item, v.most, (e ->> 'max')::integer AS was
      FROM (VALUES ('f8cfa3c4-29f4-495e-aa4e-9a91005acde8', 'firewood', 12),       -- the Bloomery
                   ('019d98af-ac9b-7833-8e03-5a7015bb5b0c', 'firewood', 12),       -- the Inn
                   ('019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9', 'firewood', 12),       -- the Tavern
                   ('019d79ef-d9df-7f74-b155-4b413d04c1bd', 'firewood', 16),       -- the General Store
                   ('019e0e3c-56fb-71a2-96b3-0f0740b6077b', 'board', 8)) v (place, item, most)     -- the wright's
      JOIN village_object o ON o.id::text = v.place
      JOIN actor_attribute t ON t.actor_id::text = o.owner_actor_id
      CROSS JOIN LATERAL jsonb_array_elements(CASE jsonb_typeof(t.params -> 'restock') WHEN 'array' THEN t.params -> 'restock' ELSE '[]' END) e
     WHERE e ->> 'item' = v.item AND e ->> 'source' = 'buy' AND (e ->> 'max')::integer < v.most;
    INSERT INTO llm1578_changed SELECT actor_id, slug, item, was, most FROM llm1578_line ON CONFLICT DO NOTHING;
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', (
               SELECT jsonb_agg(CASE WHEN l.most IS NULL THEN e.line ELSE e.line || jsonb_build_object('max', l.most) END ORDER BY e.n)
                 FROM jsonb_array_elements(t.params -> 'restock') WITH ORDINALITY e (line, n)
                 LEFT JOIN llm1578_line l ON l.actor_id = t.actor_id::text AND l.slug = t.slug AND l.item = e.line ->> 'item' AND e.line ->> 'source' = 'buy'))
     WHERE EXISTS (SELECT 1 FROM llm1578_line l WHERE l.actor_id = t.actor_id::text AND l.slug = t.slug);

    IF EXISTS (SELECT 1 FROM world_state, jsonb_array_elements(COALESCE(carts, '[]')) c WHERE c ->> 'id' = 'ox-cart' AND c -> 'home' IS NOT NULL) THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM world_state, jsonb_array_elements(COALESCE(carts, '[]')) c WHERE c ->> 'id' = 'ox-cart') THEN
        RAISE EXCEPTION 'LLM-1578: an operator''s ox cart that belongs to no yard is in the village; take it away first (POST /cart/remove)';
    END IF;
    -- The ground under the team and the cart, and before it to the road.
    SELECT count(*) INTO bad FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL AND a.is_obstacle
       AND floor(o.x / 32) - a.footprint_left <= -26 AND floor(o.x / 32) + a.footprint_right >= -30
       AND floor(o.y / 32) - a.footprint_top <= -9 AND floor(o.y / 32) + a.footprint_bottom >= -11;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1578: % thing(s) stand where the ox cart belongs', bad;
    END IF;
    UPDATE world_state SET carts = COALESCE(carts, '[]') || jsonb_build_array(jsonb_build_object(
        'id', 'ox-cart', 'kind', 'ox', 'owner', sawyer, 'x', -30, 'y', -11, 'facing', 'west',
        'home', jsonb_build_object('x', -30, 'y', -11, 'facing', 'west')));
    INSERT INTO llm1578_changed VALUES ('', '', 'ox-cart', NULL, NULL) ON CONFLICT DO NOTHING;
END $$;

COMMIT;
