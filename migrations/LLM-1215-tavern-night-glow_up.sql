-- LLM-1215: the Tavern glows every night, whoever is inside.
--
-- Its lit state was tagged occupied, with two people inside needed and night
-- only. Tagged night-active instead, it follows the day/night switch, as the
-- lamps do. Only the Tavern stands in this art. The occupancy knobs go back to
-- their defaults: without the occupied/unoccupied pair nothing reads them.
--
-- The switch fires at dusk and dawn only, so the Tavern's current state is set
-- here to match the phase the village is in.
--
-- The art is live-only (no migration creates it), so a fresh database gets no
-- change. ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate ->
-- start. Convergent.

BEGIN;

DO $$
DECLARE
    tavern_art constant uuid := 'b967fd3a-05ca-46e1-a84b-ea8226b72b6b';
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = tavern_art) THEN
        RETURN;
    END IF;
    IF (SELECT count(*) FROM asset_state WHERE asset_id = tavern_art AND state IN ('default', 'lit')) <> 2 THEN
        RAISE EXCEPTION 'LLM-1215: the Tavern art has no default and lit state';
    END IF;

    DELETE FROM asset_state_tag t
     USING asset_state s
     WHERE s.id = t.state_id
       AND s.asset_id = tavern_art
       AND t.tag IN ('occupied', 'unoccupied');

    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
      FROM asset_state s
     WHERE s.asset_id = tavern_art
       AND s.state IN ('default', 'lit')
    ON CONFLICT DO NOTHING;

    UPDATE asset
       SET occupied_min_count = 1, occupied_night_only = false
     WHERE id = tavern_art;

    UPDATE village_object o
       SET current_state = CASE w.phase WHEN 'night' THEN 'lit' ELSE 'default' END
      FROM world_state w
     WHERE o.asset_id = tavern_art
       AND o.current_state IN ('default', 'lit');
END $$;

COMMIT;
