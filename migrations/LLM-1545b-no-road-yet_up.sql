-- LLM-1545: a sign can lead to a village to which there is no road yet.
--
-- no_road: the road has never been open, or it was taken away. That is not "impassable":
-- nobody talks of a road that is not there. road_open is false then. The name can be '' for
-- such a village, until the coordinator names it.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order).

BEGIN;

ALTER TABLE public.known_village ADD COLUMN IF NOT EXISTS no_road boolean NOT NULL DEFAULT false;

COMMIT;
