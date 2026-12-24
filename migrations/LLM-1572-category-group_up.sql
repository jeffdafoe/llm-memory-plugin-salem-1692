-- LLM-1572: a top heading over categories in the editor's list of things to place.
--
-- Jeff (2026-12-24): the burying ground should not have a heading of its own next
-- to TREE and PROP. It and the camp go under SCENES: click SCENES to see the two
-- categories, click one to see its things.
--
-- asset.category_group names that top heading. NULL: the asset's category is itself
-- a top heading, as before. A new set of scenery needs only 'scenes' here, in the
-- migration that adds it. category stays what it was: the engine reads several by
-- name (sim/villagegen/plan.go has 'camp').
--
-- Read at engine boot and sent to the editor; the simulation does not use it. The
-- engine of this version selects the column, so this goes first; deploy.sh runs
-- stop -> migrate -> start. A rerun leaves a group that somebody set.

BEGIN;

ALTER TABLE asset ADD COLUMN IF NOT EXISTS category_group character varying(30)
    CONSTRAINT asset_category_group_slug CHECK (category_group ~ '^[a-z0-9]+(-[a-z0-9]+)*$');

UPDATE asset SET category_group = 'scenes'
 WHERE category IN ('burying-ground', 'camp') AND category_group IS NULL;

COMMIT;
