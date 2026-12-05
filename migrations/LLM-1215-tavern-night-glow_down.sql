-- LLM-1215 down: the Tavern lights at night only with two or more people
-- inside. It starts dark; the next arrival, departure or dusk sets it right.

BEGIN;

DO $$
DECLARE
    tavern_art constant uuid := 'b967fd3a-05ca-46e1-a84b-ea8226b72b6b';
BEGIN
    DELETE FROM asset_state_tag t
     USING asset_state s
     WHERE s.id = t.state_id
       AND s.asset_id = tavern_art
       AND t.tag IN ('day-active', 'night-active');

    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, CASE s.state WHEN 'lit' THEN 'occupied' ELSE 'unoccupied' END
      FROM asset_state s
     WHERE s.asset_id = tavern_art
       AND s.state IN ('default', 'lit')
    ON CONFLICT DO NOTHING;

    UPDATE asset
       SET occupied_min_count = 2, occupied_night_only = true
     WHERE id = tavern_art;

    UPDATE village_object
       SET current_state = 'default'
     WHERE asset_id = tavern_art
       AND current_state = 'lit';
END $$;

COMMIT;
