-- LLM-1205 rollback: nobody plays the fiddle. Apply with the engine stopped.

BEGIN;

-- Every grant first: actor_attribute.slug references the definition.
DELETE FROM actor_attribute WHERE slug = 'fiddler';
DELETE FROM public.attribute_definition WHERE slug = 'fiddler';

COMMIT;
