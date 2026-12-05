-- LLM-1205: Lewis Walker plays the fiddle in the Tavern at night.
--
-- `fiddler` is a presence-only attribute (engine/sim/fiddle.go). actor_attribute is
-- CHECKPOINT-WRITTEN: deploy.sh's stop -> migrate -> start applies this with the
-- engine stopped.

BEGIN;

INSERT INTO public.attribute_definition (slug, display_name, description, scope)
VALUES (
    'fiddler',
    'Fiddler',
    'Plays the fiddle in the Tavern at night while somebody there can hear it (LLM-1205).',
    'actor'
)
ON CONFLICT (slug) DO NOTHING;

-- The guard lets a schema-only database, which has no villagers, run this.
INSERT INTO actor_attribute (actor_id, slug, params)
SELECT '019da6d4-24d2-7461-88b0-72b2b288bd5c', 'fiddler', '{}'::jsonb  -- Lewis Walker
WHERE EXISTS (SELECT 1 FROM actor WHERE id = '019da6d4-24d2-7461-88b0-72b2b288bd5c')
ON CONFLICT (actor_id, slug) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM actor)
       AND NOT EXISTS (SELECT 1 FROM actor_attribute
                        WHERE actor_id = '019da6d4-24d2-7461-88b0-72b2b288bd5c' AND slug = 'fiddler') THEN
        RAISE EXCEPTION 'LLM-1205: Lewis Walker is not a fiddler';
    END IF;
END $$;

COMMIT;
