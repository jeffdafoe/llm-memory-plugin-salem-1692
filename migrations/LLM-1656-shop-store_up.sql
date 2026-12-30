-- LLM-1656: a shop's goods stay in the shop when its keeper leaves.
--
-- village_object.store: what lies on the shelf of a business while its owner is out, as
-- {"owner": <actor id>, "goods": {<item kind>: {"qty": n, ...}}} (sim/store.go, ObjectStore).
-- NULL when nothing does, and that is so whenever he is at his post: then his goods are in
-- actor_inventory. The checkpoint writes both in one transaction.
--
-- No shop keeps a shelf until it has the tag 'store', so this changes nothing by itself.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard deploy
-- order).

BEGIN;

ALTER TABLE public.village_object ADD COLUMN IF NOT EXISTS store jsonb;

COMMIT;
