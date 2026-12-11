-- LLM-1295: drop the three Blue House assets the village no longer uses.
--
-- Jeff (2026-12-11): remove the unused Blue House assets from the catalog.
-- Nothing stands in them any more: the Inn left the Blue House (Medium) for its
-- own building (LLM-1241), the Thorne Residence left the Blue House (Small) for
-- House South (Small) (LLM-1276), and the Ward Residence left the Blue House
-- (Tiny) for House North (Small) (LLM-1292). No code names them;
-- engine/sim/roomlayout/layouts.json drops the Blue House (Tiny) name from
-- House North (Small)'s room plan in the same change.
--
-- Each has one 'default' state and no tags or lights; the Blue House (Medium)
-- also has a 'debris' slot. village_object, asset_state and asset_slot have no
-- foreign key to asset, so a placement of a dropped asset would be left
-- pointing at nothing: the migration fails if there is one, or a refresh
-- default, or any row the down could not put back exactly (the down restores
-- them as the live catalog had them on 2026-12-11). A fresh database has no
-- Tiny Swords catalog, and a rerun finds the rows gone: both delete nothing
-- (and with no asset left, a state or slot still carrying one of these ids
-- fails it rather than be deleted unseen). What it deletes it records in
-- llm1295_dropped_asset, in the same transaction, so the down restores only
-- what this took and nothing on a database where it took nothing. With the
-- down run first, the older downs that need these assets (LLM-1241's,
-- LLM-1276's, LLM-1292's) run as before. layouts.json keeps the Blue House
-- (Tiny) name on House North (Small)'s plan for the same reason.
--
-- ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs stop ->
-- migrate -> start.

BEGIN;

CREATE TEMP TABLE llm1295_asset (id uuid PRIMARY KEY, name text NOT NULL, footprint integer[] NOT NULL, door integer[] NOT NULL,
                                 sheet text NOT NULL, source_file text NOT NULL) ON COMMIT DROP;
INSERT INTO llm1295_asset VALUES
    ('f02d52a7-ac65-4db6-a52a-fec5cdd6385e', 'Blue House (Medium)', '{4,3,6,0}', '{-2,-1}', '/tilesets/tiny-swords/buildings/blue/House2.png', 'blue/House2.png'),
    ('83afc7c9-b201-495a-b9fe-239bdcd5b817', 'Blue House (Small)', '{3,3,9,0}', '{0,-1}', '/tilesets/tiny-swords/buildings/blue/House1.png', 'blue/House1.png'),
    ('320aa093-17d4-4ef6-92cd-388de49243cc', 'Blue House (Tiny)', '{3,3,8,0}', '{0,-8}', '/tilesets/tiny-swords/buildings/blue/House3.png', 'blue/House3.png');

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, village_object IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    bad integer;
    here integer;
BEGIN
    SELECT count(*) INTO bad FROM village_object WHERE asset_id IN (SELECT id FROM llm1295_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1295: % placement(s) of a Blue House this drops', bad;
    END IF;
    SELECT count(*) INTO bad FROM asset_refresh_default WHERE asset_id IN (SELECT id FROM llm1295_asset);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1295: % refresh default(s) on a Blue House this drops', bad;
    END IF;

    SELECT count(*) INTO here FROM asset WHERE id IN (SELECT id FROM llm1295_asset);
    IF here NOT IN (0, 3) THEN
        RAISE EXCEPTION 'LLM-1295: only % of the three Blue Houses are here', here;
    END IF;
    IF here = 0 THEN
        -- Nothing to drop. A state or slot left with one of these ids would
        -- point at nothing; refuse rather than delete it unseen.
        IF EXISTS (SELECT 1 FROM asset_state WHERE asset_id IN (SELECT id FROM llm1295_asset))
           OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id IN (SELECT id FROM llm1295_asset)) THEN
            RAISE EXCEPTION 'LLM-1295: a state or slot of a Blue House with no asset row';
        END IF;
        RETURN;
    END IF;
    -- Every row as the down puts it back: the asset rows column by column,
    -- one 'default' state each with no tags or lights, and only the Medium's
    -- debris slot.
    SELECT count(*) INTO bad
      FROM asset a JOIN llm1295_asset d ON d.id = a.id
     WHERE (a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.layer, a.created_at, a.pack_id, a.interior, a.fits_slot,
            a.source_file, a.rotation_algo, a.transition_spread_seconds, a.is_obstacle, a.is_passage, a.z_index,
            ARRAY[a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom], ARRAY[a.door_offset_x, a.door_offset_y],
            a.visible_when_inside, a.stand_offset_x, a.stand_offset_y, a.occupied_min_count, a.occupied_night_only, a.render_scale)
           IS DISTINCT FROM
           (d.name, 'structure', 'default', 0.5::double precision, 0.9::double precision, 'objects', '2026-04-15 23:58:10'::timestamp, 'tiny-swords', false, NULL,
            d.source_file, 'random_per_object', 0, true, false, 10,
            d.footprint, d.door,
            false, NULL::integer, NULL::integer, 1, false, 2);
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1295: % Blue House asset row(s) the down could not restore', bad;
    END IF;
    SELECT count(*) INTO bad
      FROM asset_state s JOIN llm1295_asset d ON d.id = s.asset_id
     WHERE (s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.created_at, s.frame_count, s.frame_rate)
           IS DISTINCT FROM ('default', d.sheet, 0, 0, 128, 192, '2026-04-15 23:58:10'::timestamp, 1, 0::double precision)
        OR EXISTS (SELECT 1 FROM asset_state_tag t WHERE t.state_id = s.id)
        OR EXISTS (SELECT 1 FROM asset_state_light l WHERE l.state_id = s.id);
    -- Exactly one state per asset, and it the one checked above.
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id IN (SELECT id FROM llm1295_asset)) <> 3
       OR (SELECT count(DISTINCT asset_id) FROM asset_state WHERE asset_id IN (SELECT id FROM llm1295_asset)) <> 3 THEN
        RAISE EXCEPTION 'LLM-1295: a Blue House state the down could not restore';
    END IF;
    SELECT count(*) INTO bad
      FROM asset_slot
     WHERE asset_id IN (SELECT id FROM llm1295_asset)
       AND (asset_id, slot_name, offset_x, offset_y)
           IS DISTINCT FROM ('f02d52a7-ac65-4db6-a52a-fec5cdd6385e'::uuid, 'debris', -60, 0);
    IF bad > 0 OR NOT EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = 'f02d52a7-ac65-4db6-a52a-fec5cdd6385e' AND slot_name = 'debris') THEN
        RAISE EXCEPTION 'LLM-1295: Blue House slots the down could not restore (it restores exactly the Medium''s debris slot)';
    END IF;

    -- What this drops, for the down.
    CREATE TABLE llm1295_dropped_asset (asset_id uuid PRIMARY KEY);
    INSERT INTO llm1295_dropped_asset SELECT id FROM llm1295_asset;
    DELETE FROM asset_slot WHERE asset_id IN (SELECT id FROM llm1295_asset);
    DELETE FROM asset_state WHERE asset_id IN (SELECT id FROM llm1295_asset);
    DELETE FROM asset WHERE id IN (SELECT id FROM llm1295_asset);
END $$;

COMMIT;
