-- LLM-1623: the watch hut at the head of Moses James's fields, behind the corner of his corn crib.
-- It leaves room for a fence round the wheat and the carrots. A player
-- climbs up in it to keep watch over the corn (engine/sim/watch_hut.go).
--
-- The art is ours: tools/structure-art/watch_hut.py packs client/assets/structures/watch-hut.png,
-- four frames of 184x220: by day, with its lantern lit, and for each of the two its front alone,
-- which the client draws over somebody up there and which is no state of the hut. It has no snow
-- art of its own, so the client lays snow on its roof.
--
-- It is an obstacle, three tiles wide and two deep. Whoever goes to it stands at the foot of the
-- ladder. The placement's tag watch-hut is what makes it one. It has no name, so no villager
-- takes it for a place.
--
-- A village without the crib gets the asset only. A rerun leaves a hut that stands as it is.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start.

BEGIN;

LOCK TABLE actor, asset, asset_state, asset_state_tag, asset_state_light, village_object IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, z_index, is_obstacle,
                   footprint_left, footprint_right, footprint_top, footprint_bottom, render_scale)
VALUES ('16230000-0000-4000-8000-000000000007', 'Watch Hut', 'watch-huts', 'default', 83.0 / 184, 190.0 / 220, 'objects', 10, true, 1, 1, 1, 0, 1)
ON CONFLICT (id) DO UPDATE
   SET category = EXCLUDED.category, default_state = EXCLUDED.default_state, anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y,
       is_obstacle = EXCLUDED.is_obstacle, footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
       footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom, render_scale = EXCLUDED.render_scale;

INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
VALUES ('16230000-0000-4000-8000-000000000007', 'default', 'res://assets/structures/watch-hut.png', 0, 0, 184, 220, 1, 0),
       ('16230000-0000-4000-8000-000000000007', 'lit', 'res://assets/structures/watch-hut.png', 184, 0, 184, 220, 1, 0)
ON CONFLICT (asset_id, state) DO UPDATE
   SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w, src_h = EXCLUDED.src_h,
       frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

INSERT INTO asset_state_tag (state_id, tag)
SELECT id, CASE state WHEN 'lit' THEN 'night-active' ELSE 'day-active' END
  FROM asset_state WHERE asset_id = '16230000-0000-4000-8000-000000000007'
ON CONFLICT DO NOTHING;

INSERT INTO asset_state_light (state_id, color, radius, energy, offset_x, offset_y, flicker_amplitude, flicker_period_ms)
SELECT id, '#FFAA55', 88, 1, -36, -119, 0.05, 400
  FROM asset_state WHERE asset_id = '16230000-0000-4000-8000-000000000007' AND state = 'lit'
ON CONFLICT (state_id) DO NOTHING;

DO $$
DECLARE
    crib CONSTANT uuid := '16230000-0000-4000-8000-0000000000c1';
    hut  CONSTANT uuid := '16230000-0000-4000-8000-0000000000d1';
    n integer;
BEGIN
    -- Only beside the crib where LLM-1623b put it.
    IF EXISTS (SELECT 1 FROM village_object WHERE id = hut)
       OR NOT EXISTS (SELECT 1 FROM village_object WHERE id = crib AND x = -58 * 32 + 16 AND y = -46 * 32 + 16) THEN
        RETURN;
    END IF;
    -- Its tiles are (-54, -49) to (-52, -48), and the ladder's foot is on (-52, -47).
    SELECT count(*) INTO n FROM village_object o JOIN asset a ON a.id = o.asset_id
     WHERE o.attached_to IS NULL
       AND floor(o.x / 32) - a.footprint_left <= -52 AND floor(o.x / 32) + a.footprint_right >= -54
       AND floor(o.y / 32) - a.footprint_top <= -47 AND floor(o.y / 32) + a.footprint_bottom >= -49;
    IF n > 0 THEN
        RAISE EXCEPTION 'LLM-1623: % other thing(s) stand where the watch hut goes', n;
    END IF;
    -- snapshot_gen rides the newest, so the first checkpoint keeps the row.
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, loiter_offset_x, loiter_offset_y, tags, snapshot_gen)
    SELECT hut, -53 * 32 + 16, -48 * 32 + 16, 'home', 'default', '', '16230000-0000-4000-8000-000000000007', owner_actor_id, 'closed', 1, 1,
           '{watch-hut}', (SELECT max(snapshot_gen) FROM village_object)
      FROM village_object WHERE id = crib;
    -- Whoever stands where it goes steps before it.
    UPDATE actor SET current_y = -47 WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN -54 AND -52 AND floor(current_y) BETWEEN -49 AND -48;
END $$;

COMMIT;
