-- LLM-1261 down: the Bloomery, the Ironmaster's Cottage and the Bog Ore Pit
-- leave the catalog. If anything stands in one of them (placed since), this
-- fails rather than leave that placement without art; take the placement
-- out first. So does a rest default for one of them (asset_refresh_default,
-- which a later change gives the pit): its foreign key would cascade it away
-- unseen, so it must go with that change's own down first. A database
-- without the assets is left as it is.
--
-- ENGINE-OWNED data; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bloomery CONSTANT uuid := '235f7d16-af53-474f-a8ce-d5fd868caf2d';
    cottage  CONSTANT uuid := 'df8c4075-715e-4750-a9af-1fba98ee7390';
    pit      CONSTANT uuid := 'e36933ce-6874-42bf-8a8e-79be9432878a';
BEGIN
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id IN (bloomery, cottage, pit)) THEN
        RAISE EXCEPTION 'LLM-1261 down: a placement stands in the Bloomery, the Ironmaster''s Cottage or the Bog Ore Pit; remove it first';
    END IF;
    IF EXISTS (SELECT 1 FROM asset_refresh_default WHERE asset_id IN (bloomery, cottage, pit)) THEN
        RAISE EXCEPTION 'LLM-1261 down: a rest default (asset_refresh_default) belongs to the Bloomery, the Ironmaster''s Cottage or the Bog Ore Pit; take it out with its own change first';
    END IF;
    DELETE FROM asset_slot WHERE asset_id IN (bloomery, cottage, pit);
    DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id IN (bloomery, cottage, pit);
    DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id IN (bloomery, cottage, pit);
    DELETE FROM asset_state WHERE asset_id IN (bloomery, cottage, pit);
    DELETE FROM asset WHERE id IN (bloomery, cottage, pit);
END $$;

COMMIT;
