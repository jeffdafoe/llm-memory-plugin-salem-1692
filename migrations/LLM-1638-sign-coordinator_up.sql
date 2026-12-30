-- LLM-1638: under which coordinator our sign to another village was set.
--
-- A sign leads to the id of a village, and every member of a coordinator knows the ids of the
-- others. Behind another coordinator somebody else could come with that id, so an old sign does not
-- count there until the owner has said yes. '' is "there was none, or it is not known": such a sign
-- counts only while the village has no coordinator, and then there is no road anyway.
--
-- The signs that are there were set under the coordinator that the village has now: the engine before
-- this one let nobody join another one while there were signs.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order).

BEGIN;

ALTER TABLE public.known_village ADD COLUMN IF NOT EXISTS coordinator text NOT NULL DEFAULT '';

UPDATE public.known_village SET coordinator = s.value
FROM public.setting s WHERE s.key = 'coordinator_address' AND s.value <> '' AND known_village.coordinator = '';

COMMIT;
