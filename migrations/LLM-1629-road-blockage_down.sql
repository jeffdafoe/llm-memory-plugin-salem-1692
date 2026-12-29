-- Takes back LLM-1629. Apply with the engine STOPPED, and go back to the engine before it: this
-- one places the things again only if they are in the catalog, so it runs without them too.
-- What lies on a road goes, and the road is free.

BEGIN;

DELETE FROM village_object WHERE asset_id IN (SELECT id FROM asset WHERE category = 'road-blockage');
DELETE FROM asset_state_tag WHERE state_id IN (SELECT s.id FROM asset_state s JOIN asset a ON a.id = s.asset_id WHERE a.category = 'road-blockage');
DELETE FROM asset_state WHERE asset_id IN (SELECT id FROM asset WHERE category = 'road-blockage');
DELETE FROM asset WHERE category = 'road-blockage';

COMMIT;
