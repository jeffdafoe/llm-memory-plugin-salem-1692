-- LLM-1711: the Meeting House has a new house: dark weathered clapboard under a tall hip
-- roof with one big gable and an open belfry, in place of the one with the railed deck
-- (Jeff, 2027-01-01).
--
-- The asset "Meeting House" and its two states keep their ids;
-- tools/structure-art/meeting_house.py makes the art, and its --check compares the numbers
-- here with it.
--   * Two frames of 484x570. The anchor is placed so that the door stands on its tile.
--   * Footprint L6 R6 T10 B1 (it was L5 R5 T8 B1): the front is as wide as the room inside.
--     The belfry's rows above it stay walkable. The door's tile (-1, 1), the placement and
--     its visitors' pin stay as LLM-1303 has them.
--   * Another solid thing in the larger footprint or on the row before it fails the
--     migration. Whoever stands outside where the house now is steps to that row.
--   * The lit state's light is a pair at the two lower windows by the door; the client uses
--     only its colour and flicker (window_light.gd).
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. Convergent.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_light, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    house_art CONSTANT uuid := 'ff72e4d7-9e03-4405-81ab-1304fbd4549e';
    thing record;
BEGIN
    IF (SELECT count(*) FROM asset_state WHERE asset_id = house_art AND state IN ('default', 'lit')) <> 2 THEN
        RAISE EXCEPTION 'LLM-1711: no Meeting House asset with a day and a lit state (LLM-1303 makes it)';
    END IF;
    UPDATE asset
       SET anchor_x = (226.0 / 484.0)::double precision, anchor_y = (488.0 / 570.0)::double precision,
           footprint_left = 6, footprint_right = 6, footprint_top = 10, footprint_bottom = 1
     WHERE id = house_art;
    UPDATE asset_state s SET src_x = v.x, src_y = v.y, src_w = v.w, src_h = v.h
      FROM (VALUES ('default', 0, 0, 484, 570), ('lit', 484, 0, 484, 570)) v (state, x, y, w, h)
     WHERE s.asset_id = house_art AND s.state = v.state;
    UPDATE asset_state_light l SET offset_x = -27, pair_offset_x = 74
      FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = house_art AND s.state = 'lit';
    IF NOT FOUND THEN
        RAISE EXCEPTION 'LLM-1711: the lit Meeting House has no light (LLM-1303 makes it)';
    END IF;

    -- Room for the house, wherever one stands, and a free row before it.
    FOR thing IN
        SELECT o.id, a.name
          FROM village_object t
          JOIN village_object o ON o.id <> t.id AND o.attached_to IS NULL
          JOIN asset a ON a.id = o.asset_id AND a.is_obstacle
         WHERE t.asset_id = house_art
           AND floor(o.x / 32) - a.footprint_left <= floor(t.x / 32) + 6 AND floor(o.x / 32) + a.footprint_right >= floor(t.x / 32) - 6
           AND floor(o.y / 32) - a.footprint_top <= floor(t.y / 32) + 2 AND floor(o.y / 32) + a.footprint_bottom >= floor(t.y / 32) - 10
    LOOP
        RAISE EXCEPTION 'LLM-1711: % (%) stands where the larger Meeting House comes', thing.name, thing.id;
    END LOOP;

    -- An actor's saved tile counts from world (0, 0). Whoever is inside is saved on the
    -- door's tile, which stays; whoever stands on it outside is in nobody's way.
    UPDATE actor a SET current_y = floor(t.y / 32) + 2
      FROM village_object t
     WHERE t.asset_id = house_art AND a.inside_structure_id IS NULL
       AND floor(a.current_x) BETWEEN floor(t.x / 32) - 6 AND floor(t.x / 32) + 6
       AND floor(a.current_y) BETWEEN floor(t.y / 32) - 10 AND floor(t.y / 32) + 1
       AND NOT (floor(a.current_x) = floor(t.x / 32) - 1 AND floor(a.current_y) = floor(t.y / 32) + 1);
END $$;

COMMIT;
