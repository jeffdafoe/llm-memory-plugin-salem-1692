-- LLM-1529: two of the woodpiles no longer refill by themselves, now that the sawmill
-- sells firewood (LLM-1528).
--
-- A pile that gives 10 bundles every day is wood to resell for nothing, and the sawyer
-- could not live beside it. Only two men ever took from the piles: Ezekiel Crane, the
-- smith, and Joseph Scott, the miller.
--
--   * The Wood Pile in the village and the Furnace Wood Pile lose their stock and stand
--     there as scenery. The furnace's was never taken from: Malcolm Reid buys his wood.
--   * Ezekiel no longer gathers firewood to sell. He keeps what he has, and burns none: a
--     home's fire takes no wood (sim/home_fire.go).
--   * JOSEPH KEEPS HIS TWO PILES (Jeff, 2026-12-25). Without their wood he would be about
--     30 coins a week short.
--
-- What a new pile gets when it is placed (asset_refresh_default) is left as it is: a
-- village without a sawmill has no other wood.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Only where the
-- sawmill has its sawyer; that is why it comes in the same deploy as LLM-1528c or after it.
-- A rerun finds nothing left to take.

BEGIN;

LOCK TABLE actor_attribute, object_refresh IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    piles   CONSTANT uuid[] := ARRAY['a3466561-f9e2-45b8-a4a0-61dd6fd0f6ba', 'e726445c-0495-451b-9b0d-180695681d59']::uuid[];
    mill    CONSTANT uuid := '019d98b1-a1f4-79f9-b81c-cd98e3571c40';
BEGIN
    IF NOT EXISTS (SELECT 1 FROM actor a JOIN village_object o ON o.owner_actor_id = a.id::text JOIN asset s ON s.id = o.asset_id
                    WHERE o.id = mill AND s.name = 'Sawmill' AND a.work_structure_id::text = mill::text) THEN
        RETURN;
    END IF;
    -- What was there first is kept: a rerun that takes away something put back by hand
    -- does not write over it.
    CREATE TABLE IF NOT EXISTS llm1529_removed (what text NOT NULL, key text NOT NULL, row_data jsonb NOT NULL, PRIMARY KEY (what, key));
    INSERT INTO llm1529_removed
    SELECT 'object_refresh', r.object_id::text, to_jsonb(r) FROM object_refresh r WHERE r.object_id = ANY (piles) AND r.gather_item = 'firewood'
     ORDER BY r.id
    ON CONFLICT DO NOTHING;
    DELETE FROM object_refresh WHERE object_id = ANY (piles) AND gather_item = 'firewood';

    -- Whoever owns the village's pile and gathers from it.
    INSERT INTO llm1529_removed
    SELECT 'actor_attribute', t.actor_id || ' ' || t.slug, to_jsonb(t)
      FROM actor_attribute t JOIN village_object o ON o.owner_actor_id = t.actor_id::text
     WHERE o.id = piles[1] AND t.params -> 'restock' @> '[{"item": "firewood", "source": "forage"}]'
    ON CONFLICT DO NOTHING;
    UPDATE actor_attribute t
       SET params = jsonb_set(t.params, '{restock}', COALESCE((SELECT jsonb_agg(line ORDER BY n) FROM jsonb_array_elements(t.params -> 'restock') WITH ORDINALITY e (line, n)
                                                                WHERE NOT line @> '{"item": "firewood", "source": "forage"}'), '[]'))
      FROM village_object o
     WHERE o.id = piles[1] AND o.owner_actor_id = t.actor_id::text AND t.params -> 'restock' @> '[{"item": "firewood", "source": "forage"}]';
END $$;

COMMIT;
