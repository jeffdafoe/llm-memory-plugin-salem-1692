-- LLM-1201: a running meal remembers which food it is across an engine restart.
--
-- actor_dwell_credit saved that someone was partway through a meal, but not of
-- what, so after a restart the clients had no dish to draw. '' for a credit that
-- is not food (a rest under a tree, a drink at a well) and for rows saved before
-- this.
--
-- ENGINE-OWNED table; deploy.sh runs stop -> migrate -> start.

BEGIN;

ALTER TABLE actor_dwell_credit
    ADD COLUMN IF NOT EXISTS item_kind character varying(32) NOT NULL DEFAULT '';

COMMIT;
