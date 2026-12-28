-- LLM-1545: signs at the road ends lead to other villages.
--
-- village_object.leads_to: the ids of the villages that a signpost leads to, in the order
-- of its owner. Empty for everything else, and for a signpost that is only decoration.
--
-- known_village: the other villages that this one knows, by id. The coordinator sends the
-- list with each connection; it is kept here so that a sign has its name while there is no
-- connection. road_open is what the sign says. It follows the road five minutes behind, so
-- it is saved: a restart of the engine is not to change a sign. road_changed_at is when the
-- signs began to say so, NULL if they never said anything else.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order). An older engine leaves both alone, and the signs are ordinary posts there.

BEGIN;

ALTER TABLE public.village_object ADD COLUMN IF NOT EXISTS leads_to uuid[] NOT NULL DEFAULT '{}'::uuid[];
ALTER TABLE public.village_object DROP CONSTRAINT IF EXISTS village_object_leads_to_no_nulls;
ALTER TABLE public.village_object ADD CONSTRAINT village_object_leads_to_no_nulls
    CHECK (array_position(leads_to, NULL::uuid) IS NULL);

CREATE TABLE IF NOT EXISTS public.known_village (
    village_id uuid PRIMARY KEY,
    name varchar(40) NOT NULL,
    road_open boolean NOT NULL,
    road_changed_at timestamptz
);

COMMIT;
