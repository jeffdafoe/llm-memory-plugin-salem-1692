-- LLM-1557: a burying ground where the Church stands.
--
-- Jeff (2026-12-24): the Church goes. In 1692 the meeting house was the church,
-- and the village has its own painted Meeting House. An old burying ground takes
-- its place: slate gravestones, a low dry-stone wall, a dead tree, uncut grass.
-- The Church was the Tiny Swords Blue Monastery, bought art.
--
-- THE CATALOG, on every database: 28 assets of our own art, their sheets in
-- client/assets/burying-ground/, made by tools/landscape-art/burying_ground.py
-- (its --check compares this file's rows with the art). Each is one object to
-- place in the editor. A look that a piece has no state for falls back to its
-- default (sim/season_art.go).
--
-- THE PLACE, only where the Church stands: 49 placements, each with a fixed id,
-- so that a text can be tied to one gravestone later (LLM-1563). The yard is 16
-- by 11 tiles, world tiles (127, 11) to (142, 21), its gate on the end of the
-- east road. It has no door and no keeper. The stone at the west side of the gate
-- carries the name: a structure row makes "Burying Ground" common knowledge, as
-- the Church was, and its pin (2, -2) is the clear ground inside the gate, where
-- people who walk there stand. The policy is closed: nobody "enters" a stone.
--
-- What goes, recorded for the down in llm1557_removed: the Church (placement and
-- structure row), its asset, and the two Thick Grass plants on the site.
--
-- THE GROUND: rough grass (terrain 7, new in this version of the engine and the
-- client) inside the wall, a trodden way in, and grass over the last tile of the
-- old cobbled path to the Church and over one stray road tile. The old ground is
-- kept in llm1557_ground. Tiles are counted from world (0, 0), and the grid's own
-- place for that is worked out from its size, since LLM-1526 grows the map in the
-- west and the north: 220x180 has it at tile (60, 112), 260x204 at (100, 136).
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start. The
-- engine before this one refuses land with a tile 7, so going back to it needs
-- the down first. Convergent: a rerun writes the catalog back as authored and
-- leaves the place alone.

BEGIN;

LOCK TABLE asset, asset_state, asset_state_tag, asset_state_light, asset_slot, asset_refresh_default, structure, village_object, village_terrain IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    church     CONSTANT uuid := '019d98bb-e3b6-7d22-98cc-631f177a5387';
    church_art CONSTANT uuid := '60fc91d5-d0be-4411-b26a-26a336764139';
    gate       CONSTANT uuid := 'a04cf6ee-e695-5b68-8de2-ad2c771f1b14';
    land bytea;
    wide integer;
    high integer;
    spot integer;
    object_gen bigint;
    structure_gen bigint;
    bad integer;
    tile record;
BEGIN
    CREATE TEMP TABLE llm1557_asset (id uuid PRIMARY KEY, name text UNIQUE, category text, obstacle boolean,
                                     foot_l integer, foot_r integer, foot_t integer, foot_b integer) ON COMMIT DROP;
    INSERT INTO llm1557_asset VALUES
        ('a150469d-6414-5b13-b542-8ac276f9c6e5', 'Headstone 1', 'burying-ground', true, 0, 0, 0, 0),
        ('ac0630a9-3018-5eee-bd74-886feca0897a', 'Headstone 2', 'burying-ground', true, 0, 0, 0, 0),
        ('3ae3fa07-6786-5aee-a7c5-7282b4544856', 'Headstone 3', 'burying-ground', true, 0, 0, 0, 0),
        ('183471e5-ed7a-5650-97d1-ecfc3c980b74', 'Headstone 4', 'burying-ground', true, 0, 0, 0, 0),
        ('97f41596-dddb-5c50-a131-65e1f9cdeb14', 'Headstone 5', 'burying-ground', true, 0, 0, 0, 0),
        ('38050350-ae7f-5859-9f1c-0e207fa8ef32', 'Headstone 6', 'burying-ground', true, 0, 0, 0, 0),
        ('2e9972f6-3505-5278-80dd-5f402f722ca6', 'Headstone 7', 'burying-ground', true, 0, 0, 0, 0),
        ('fda2d477-c1f5-570a-8cea-94a96dd42857', 'Headstone 8', 'burying-ground', true, 0, 0, 0, 0),
        ('b00923f9-0d0b-5f03-992e-e4eb810f8cf9', 'Headstone 9', 'burying-ground', true, 0, 0, 0, 0),
        ('77760865-7603-5a24-a650-939e852f8e61', 'Headstone 10', 'burying-ground', true, 0, 0, 0, 0),
        ('98f1f477-fb8d-5445-819e-731977238257', 'Grave Fieldstone 1', 'burying-ground', true, 0, 0, 0, 0),
        ('6448dca0-9664-5bef-ba3a-a306d195f043', 'Grave Fieldstone 2', 'burying-ground', true, 0, 0, 0, 0),
        ('97cc91b0-86c8-5597-98e9-02c6e5486373', 'Grave Rail', 'burying-ground', true, 1, 0, 0, 0),
        ('4bf2e6a4-7920-5eb6-9bb1-0418e30e9867', 'Wall End Stone 1', 'burying-ground', true, 0, 0, 0, 0),
        ('d146ff8e-d8c7-562b-8e75-143f864ab5ad', 'Wall End Stone 2', 'burying-ground', true, 0, 0, 0, 0),
        ('a13825db-5490-5408-af3d-d9d7036ad8a7', 'Stone Wall 1', 'burying-ground', true, 1, 1, 0, 0),
        ('d43a6524-10f9-5071-8154-8cb8aab09e3e', 'Stone Wall 2', 'burying-ground', true, 1, 1, 0, 0),
        ('f0349702-87a2-5379-ae1b-67cffb7539bc', 'Stone Wall (Low)', 'burying-ground', true, 1, 1, 0, 0),
        ('28524111-309c-5499-908e-945bffd774a8', 'Stone Wall (Fallen)', 'burying-ground', true, 1, 2, 0, 0),
        ('d7621c60-5d53-55b9-9546-3e5af6716d7d', 'Stone Wall Side 1', 'burying-ground', true, 0, 0, 1, 1),
        ('f56c9817-b705-59e3-b4b2-fed02a170fa1', 'Stone Wall Side 2', 'burying-ground', true, 0, 0, 1, 1),
        ('79a7ec4e-6b8d-5b17-a1f5-6ec85ea1090c', 'Dead Tree', 'burying-ground', true, 1, 1, 0, 0),
        ('e912a05f-ee9e-5457-ace7-7a768865328b', 'Meadow Grass 1', 'nature', false, 0, 0, 0, 0),
        ('292e8a31-0d08-5762-94e7-3b44290ce951', 'Meadow Grass 2', 'nature', false, 0, 0, 0, 0),
        ('644a3c09-0eeb-5a53-a01b-87c1f23e0914', 'Meadow Grass 3', 'nature', false, 0, 0, 0, 0),
        ('14721ac8-d35f-5c20-8dec-09a8432ddb60', 'Meadow Grass 4', 'nature', false, 0, 0, 0, 0),
        ('4ada23a3-59fd-56c1-883f-89f469356b52', 'Meadow Grass 5', 'nature', false, 0, 0, 0, 0),
        ('58b5e814-cd4e-5d33-a1f9-3ca2ef789bf1', 'Meadow Grass 6', 'nature', false, 0, 0, 0, 0);

    -- One row a state: the piece, its state, its sheet, where the frame is on it,
    -- its size, the pixel that stands on the placement's spot, frames and rate.
    CREATE TEMP TABLE llm1557_state (name text, state text, sheet text, x integer, y integer, w integer, h integer,
                                     anchor_px integer, anchor_py integer, frames integer, fps integer, PRIMARY KEY (name, state)) ON COMMIT DROP;
    INSERT INTO llm1557_state VALUES
        ('Headstone 1', 'default', 'headstones', 0, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 1', 'autumn', 'headstones', 0, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 1', 'winter-clean', 'headstones', 0, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 1', 'winter-snowy', 'headstones', 0, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 2', 'default', 'headstones', 80, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 2', 'autumn', 'headstones', 80, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 2', 'winter-clean', 'headstones', 80, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 2', 'winter-snowy', 'headstones', 80, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 3', 'default', 'headstones', 160, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 3', 'autumn', 'headstones', 160, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 3', 'winter-clean', 'headstones', 160, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 3', 'winter-snowy', 'headstones', 160, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 4', 'default', 'headstones', 240, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 4', 'autumn', 'headstones', 240, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 4', 'winter-clean', 'headstones', 240, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 4', 'winter-snowy', 'headstones', 240, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 5', 'default', 'headstones', 320, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 5', 'autumn', 'headstones', 320, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 5', 'winter-clean', 'headstones', 320, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 5', 'winter-snowy', 'headstones', 320, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 6', 'default', 'headstones', 400, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 6', 'autumn', 'headstones', 400, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 6', 'winter-clean', 'headstones', 400, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 6', 'winter-snowy', 'headstones', 400, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 7', 'default', 'headstones', 480, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 7', 'autumn', 'headstones', 480, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 7', 'winter-clean', 'headstones', 480, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 7', 'winter-snowy', 'headstones', 480, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 8', 'default', 'headstones', 560, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 8', 'autumn', 'headstones', 560, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 8', 'winter-clean', 'headstones', 560, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 8', 'winter-snowy', 'headstones', 560, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 9', 'default', 'headstones', 640, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 9', 'autumn', 'headstones', 640, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 9', 'winter-clean', 'headstones', 640, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 9', 'winter-snowy', 'headstones', 640, 192, 80, 64, 34, 54, 1, 0),
        ('Headstone 10', 'default', 'headstones', 720, 0, 80, 64, 34, 54, 1, 0),
        ('Headstone 10', 'autumn', 'headstones', 720, 64, 80, 64, 34, 54, 1, 0),
        ('Headstone 10', 'winter-clean', 'headstones', 720, 128, 80, 64, 34, 54, 1, 0),
        ('Headstone 10', 'winter-snowy', 'headstones', 720, 192, 80, 64, 34, 54, 1, 0),
        ('Grave Fieldstone 1', 'default', 'headstones', 800, 0, 80, 64, 34, 54, 1, 0),
        ('Grave Fieldstone 1', 'autumn', 'headstones', 800, 64, 80, 64, 34, 54, 1, 0),
        ('Grave Fieldstone 1', 'winter-clean', 'headstones', 800, 128, 80, 64, 34, 54, 1, 0),
        ('Grave Fieldstone 1', 'winter-snowy', 'headstones', 800, 192, 80, 64, 34, 54, 1, 0),
        ('Grave Fieldstone 2', 'default', 'headstones', 880, 0, 80, 64, 34, 54, 1, 0),
        ('Grave Fieldstone 2', 'autumn', 'headstones', 880, 64, 80, 64, 34, 54, 1, 0),
        ('Grave Fieldstone 2', 'winter-clean', 'headstones', 880, 128, 80, 64, 34, 54, 1, 0),
        ('Grave Fieldstone 2', 'winter-snowy', 'headstones', 880, 192, 80, 64, 34, 54, 1, 0),
        ('Grave Rail', 'default', 'headstones', 960, 0, 80, 64, 34, 54, 1, 0),
        ('Grave Rail', 'autumn', 'headstones', 960, 64, 80, 64, 34, 54, 1, 0),
        ('Grave Rail', 'winter-clean', 'headstones', 960, 128, 80, 64, 34, 54, 1, 0),
        ('Grave Rail', 'winter-snowy', 'headstones', 960, 192, 80, 64, 34, 54, 1, 0),
        ('Wall End Stone 1', 'default', 'headstones', 1040, 0, 80, 64, 34, 54, 1, 0),
        ('Wall End Stone 1', 'autumn', 'headstones', 1040, 64, 80, 64, 34, 54, 1, 0),
        ('Wall End Stone 1', 'winter-clean', 'headstones', 1040, 128, 80, 64, 34, 54, 1, 0),
        ('Wall End Stone 1', 'winter-snowy', 'headstones', 1040, 192, 80, 64, 34, 54, 1, 0),
        ('Wall End Stone 2', 'default', 'headstones', 1120, 0, 80, 64, 34, 54, 1, 0),
        ('Wall End Stone 2', 'autumn', 'headstones', 1120, 64, 80, 64, 34, 54, 1, 0),
        ('Wall End Stone 2', 'winter-clean', 'headstones', 1120, 128, 80, 64, 34, 54, 1, 0),
        ('Wall End Stone 2', 'winter-snowy', 'headstones', 1120, 192, 80, 64, 34, 54, 1, 0),
        ('Stone Wall 1', 'default', 'stone-wall', 0, 0, 144, 56, 56, 36, 1, 0),
        ('Stone Wall 1', 'winter-snowy', 'stone-wall', 0, 56, 144, 56, 56, 36, 1, 0),
        ('Stone Wall 2', 'default', 'stone-wall', 144, 0, 144, 56, 56, 36, 1, 0),
        ('Stone Wall 2', 'winter-snowy', 'stone-wall', 144, 56, 144, 56, 56, 36, 1, 0),
        ('Stone Wall (Low)', 'default', 'stone-wall', 288, 0, 144, 56, 56, 36, 1, 0),
        ('Stone Wall (Low)', 'winter-snowy', 'stone-wall', 288, 56, 144, 56, 56, 36, 1, 0),
        ('Stone Wall (Fallen)', 'default', 'stone-wall', 432, 0, 144, 56, 56, 36, 1, 0),
        ('Stone Wall (Fallen)', 'winter-snowy', 'stone-wall', 432, 56, 144, 56, 56, 36, 1, 0),
        ('Stone Wall Side 1', 'default', 'stone-wall-side', 0, 0, 40, 144, 16, 80, 1, 0),
        ('Stone Wall Side 1', 'winter-snowy', 'stone-wall-side', 40, 0, 40, 144, 16, 80, 1, 0),
        ('Stone Wall Side 2', 'default', 'stone-wall-side', 80, 0, 40, 144, 16, 80, 1, 0),
        ('Stone Wall Side 2', 'winter-snowy', 'stone-wall-side', 120, 0, 40, 144, 16, 80, 1, 0),
        ('Dead Tree', 'default', 'dead-tree', 0, 0, 264, 300, 118, 268, 1, 0),
        ('Dead Tree', 'winter-snowy', 'dead-tree', 264, 0, 264, 300, 118, 268, 1, 0),
        ('Meadow Grass 1', 'default', 'meadow-grass', 0, 0, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 1', 'autumn', 'meadow-grass', 0, 48, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 1', 'winter-clean', 'meadow-grass', 0, 96, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 1', 'winter-snowy', 'meadow-grass', 0, 144, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 2', 'default', 'meadow-grass', 0, 192, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 2', 'autumn', 'meadow-grass', 0, 240, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 2', 'winter-clean', 'meadow-grass', 0, 288, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 2', 'winter-snowy', 'meadow-grass', 0, 336, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 3', 'default', 'meadow-grass', 0, 384, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 3', 'autumn', 'meadow-grass', 0, 432, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 3', 'winter-clean', 'meadow-grass', 0, 480, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 3', 'winter-snowy', 'meadow-grass', 0, 528, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 4', 'default', 'meadow-grass', 0, 576, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 4', 'autumn', 'meadow-grass', 0, 624, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 4', 'winter-clean', 'meadow-grass', 0, 672, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 4', 'winter-snowy', 'meadow-grass', 0, 720, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 5', 'default', 'meadow-grass', 0, 768, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 5', 'autumn', 'meadow-grass', 0, 816, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 5', 'winter-clean', 'meadow-grass', 0, 864, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 5', 'winter-snowy', 'meadow-grass', 0, 912, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 6', 'default', 'meadow-grass', 0, 960, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 6', 'autumn', 'meadow-grass', 0, 1008, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 6', 'winter-clean', 'meadow-grass', 0, 1056, 64, 48, 32, 42, 36, 6),
        ('Meadow Grass 6', 'winter-snowy', 'meadow-grass', 0, 1104, 64, 48, 32, 42, 36, 6);

    INSERT INTO asset (id, name, category, default_state, anchor_x, anchor_y, layer, pack_id, interior, fits_slot,
                       source_file, rotation_algo, transition_spread_seconds, is_obstacle, is_passage, z_index,
                       footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y,
                       visible_when_inside, stand_offset_x, stand_offset_y, occupied_min_count, occupied_night_only, render_scale)
    SELECT a.id, a.name, a.category, 'default', s.anchor_px::double precision / s.w, s.anchor_py::double precision / s.h, 'objects', NULL, false, NULL,
           NULL, 'random_per_object', 0, a.obstacle, false, 10,
           a.foot_l, a.foot_r, a.foot_t, a.foot_b, NULL, NULL,
           false, NULL, NULL, 1, false, 1
      FROM llm1557_asset a JOIN llm1557_state s ON s.name = a.name AND s.state = 'default'
    ON CONFLICT (id) DO UPDATE
       SET name = EXCLUDED.name, category = EXCLUDED.category, default_state = EXCLUDED.default_state,
           anchor_x = EXCLUDED.anchor_x, anchor_y = EXCLUDED.anchor_y, is_obstacle = EXCLUDED.is_obstacle,
           footprint_left = EXCLUDED.footprint_left, footprint_right = EXCLUDED.footprint_right,
           footprint_top = EXCLUDED.footprint_top, footprint_bottom = EXCLUDED.footprint_bottom,
           render_scale = EXCLUDED.render_scale;
    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT a.id, s.state, 'res://assets/burying-ground/' || s.sheet || '.png', s.x, s.y, s.w, s.h, s.frames, s.fps
      FROM llm1557_state s JOIN llm1557_asset a ON a.name = s.name
     ORDER BY a.name, s.state
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;
    DELETE FROM asset_state_tag t USING asset_state s, llm1557_asset a WHERE s.id = t.state_id AND s.asset_id = a.id;
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT s.id, 'season-' || s.state FROM asset_state s JOIN llm1557_asset a ON a.id = s.asset_id WHERE s.state <> 'default';

    SELECT count(*) INTO bad FROM asset_state s JOIN llm1557_asset a ON a.id = s.asset_id;
    IF (SELECT count(*) FROM llm1557_asset) <> 28 OR bad <> 98 THEN
        RAISE EXCEPTION 'LLM-1557: % states on the new assets, want 98 on 28', bad;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = church) THEN
        RETURN;     -- a village without the Church, or a rerun: the catalog is all
    END IF;

    -- The Church as it was when this was written, with nothing tied to it.
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = church AND asset_id = church_art
                    AND floor(x / 32) = 134 AND floor(y / 32) = 14) THEN
        RAISE EXCEPTION 'LLM-1557: the Church is not where it stood, or not in the Blue Monastery';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE asset_id = church_art AND id <> church)
       OR EXISTS (SELECT 1 FROM asset_refresh_default WHERE asset_id = church_art)
       OR EXISTS (SELECT 1 FROM asset_slot WHERE asset_id = church_art)
       OR (SELECT count(*) FROM asset_state WHERE asset_id = church_art) <> 1
       OR EXISTS (SELECT 1 FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = church_art)
       OR EXISTS (SELECT 1 FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = church_art) THEN
        RAISE EXCEPTION 'LLM-1557: the Blue Monastery has more on it than one state and one placement';
    END IF;
    IF EXISTS (SELECT 1 FROM village_object WHERE attached_to = church)
       OR EXISTS (SELECT 1 FROM structure_room WHERE structure_id::text = church::text)
       OR EXISTS (SELECT 1 FROM actor WHERE church::text IN (home_structure_id::text, work_structure_id::text, inside_structure_id::text)) THEN
        RAISE EXCEPTION 'LLM-1557: something is attached to the Church, or someone lives, works or is in it';
    END IF;

    -- The two plants, if they are still there, are still plants on the site.
    IF EXISTS (SELECT 1 FROM village_object o JOIN (VALUES ('019d98bd-98f7-7f16-a38f-e1ac806d18df'::uuid, 130, 16), ('019d98bd-d54e-7cd2-acc3-acd75b1a55da'::uuid, 134, 17)) p (id, x, y) ON p.id = o.id
                WHERE o.asset_id IS DISTINCT FROM '9ea9d7d9-f0d9-4ba1-8262-3a12642abad4' OR floor(o.x / 32) <> p.x OR floor(o.y / 32) <> p.y) THEN
        RAISE EXCEPTION 'LLM-1557: a Thick Grass on the site was moved, or is something else now';
    END IF;

    CREATE TEMP TABLE llm1557_place (id uuid PRIMARY KEY, name text, x double precision, y double precision) ON COMMIT DROP;
    INSERT INTO llm1557_place VALUES
        ('9ee80317-9064-5951-8179-e29707f1704c', 'Stone Wall 2', 4112, 378),
        ('dfb88cce-e84c-58e0-bcc1-adc2f45ac1f9', 'Stone Wall 1', 4208, 378),
        ('247830b2-3b91-5d11-9a1c-46ed6993a3d9', 'Stone Wall (Fallen)', 4304, 378),
        ('b0c1aa45-fa44-5687-b66a-e22e3cc9b3fd', 'Stone Wall 2', 4432, 378),
        ('933a4299-3ea9-5c84-a662-d35ab11e17a1', 'Stone Wall 1', 4528, 378),
        ('b1e526f1-ae97-563f-96ac-e6e8100beacf', 'Stone Wall 1', 4112, 686),
        ('d94fc277-da43-551c-8918-216e70c95173', 'Stone Wall 2', 4208, 686),
        ('75d3fb8f-dd28-5519-a841-ce70e52795f5', 'Stone Wall (Low)', 4432, 686),
        ('736041ae-69d0-5b63-a828-8ca1dadeaf9d', 'Stone Wall 1', 4528, 686),
        ('f9ed74e4-a42a-50ca-aa7f-1fe8cb9366a5', 'Stone Wall Side 1', 4072, 432),
        ('51a5838b-94a7-5501-bdeb-16d590ea46f4', 'Stone Wall Side 2', 4568, 432),
        ('6b69642f-26f1-559b-b1ed-34d4c2cf94b1', 'Stone Wall Side 2', 4072, 528),
        ('939d9af6-2c36-55f7-8745-5f0eaf8b2731', 'Stone Wall Side 1', 4568, 528),
        ('19f69645-4444-5320-853b-2ea3c767b3e0', 'Stone Wall Side 1', 4072, 624),
        ('88b4c3fa-7d57-59de-aeb4-4321e5cf9334', 'Stone Wall Side 2', 4568, 624),
        ('a04cf6ee-e695-5b68-8de2-ad2c771f1b14', 'Wall End Stone 1', 4271, 689),
        ('7f3c0db9-e31a-52fb-91f3-fec557c59f52', 'Wall End Stone 2', 4368, 689),
        ('0cfabe95-374d-549a-808e-a9fe9ef73122', 'Dead Tree', 4176, 494),
        ('dc12fc3b-7cd2-5de3-b174-2311001b44a1', 'Headstone 1', 4272.0, 465.6),
        ('95a53f79-cad2-567c-b640-08a5f85d1912', 'Headstone 2', 4334.4, 460.8),
        ('ad38b0bb-b707-5b15-a998-beefc5ba7ed8', 'Headstone 9', 4371.2, 472.0),
        ('35703eef-8ffb-5e3c-ad3f-0333f8e2466e', 'Headstone 5', 4433.6, 464.0),
        ('ce74dd17-d9cf-5cab-bad7-2e80a56c1c61', 'Headstone 6', 4521.6, 467.2),
        ('dded07ec-5635-5443-a1c3-3c5990eb4918', 'Headstone 7', 4116.8, 563.2),
        ('b1466f60-7df1-57ce-90f5-c252ebe25afd', 'Headstone 3', 4179.2, 558.4),
        ('7da5e2c9-aee4-52b8-869d-def3cda6e077', 'Headstone 10', 4240.0, 566.4),
        ('928054f0-d416-5cf5-8d07-4e510f350038', 'Headstone 4', 4400.0, 560.0),
        ('7376bd74-36b3-5221-b779-ded86516c607', 'Grave Fieldstone 1', 4460.8, 566.4),
        ('450de215-1597-50b1-b169-3aef8e245c0d', 'Headstone 8', 4523.2, 558.4),
        ('0e6ee418-7277-5609-99ee-b02161fe971d', 'Grave Rail', 4128.0, 651.2),
        ('028d9ee7-6694-5ec9-b353-2a55aa272176', 'Grave Fieldstone 2', 4209.6, 630.4),
        ('f2b74e1a-ce2b-5fb8-b7dc-30a5b85d024e', 'Headstone 10', 4467.2, 646.4),
        ('efd7c740-adc1-52e5-bf16-e88233aa8d91', 'Meadow Grass 1', 4118.4, 419.2),
        ('c97117c6-86da-5a16-947d-472faad6320a', 'Meadow Grass 4', 4230.4, 416.0),
        ('38756eac-3290-55a6-b396-ed420191e6fd', 'Meadow Grass 2', 4480.0, 416.0),
        ('a882f4a3-0265-580b-a4c3-0fc098bb1119', 'Meadow Grass 5', 4396.8, 508.8),
        ('784ee6ab-e936-5929-a49f-fc35f8d7c4a7', 'Meadow Grass 6', 4544.0, 518.4),
        ('b627b34d-59c1-510b-b33a-b7e0541b9341', 'Meadow Grass 3', 4284.8, 515.2),
        ('7340fc2a-002a-5eb6-959c-c1f36d1cf882', 'Meadow Grass 4', 4147.2, 595.2),
        ('ff4d75c3-8a7c-54a7-bf3e-2bb36a96503f', 'Meadow Grass 1', 4422.4, 611.2),
        ('f903a91a-9099-5a15-8b71-73b3816497e4', 'Meadow Grass 2', 4515.2, 608.0),
        ('95a193d3-b7f4-542a-b32c-07c2d59d277a', 'Meadow Grass 6', 4105.6, 614.4),
        ('5e0fcf95-2b65-50c7-8055-3b6e0c096281', 'Meadow Grass 5', 4243.2, 665.6),
        ('a2442d3f-a628-512d-b688-9f37f702956a', 'Meadow Grass 4', 4521.6, 668.8),
        ('fa51af3b-b8aa-5b2a-b508-8e68bb4cd96c', 'Meadow Grass 3', 4403.2, 668.8),
        ('5b882b56-7795-5b02-b038-cb0e3f910adc', 'Meadow Grass 2', 4038.4, 582.4),
        ('6529b849-8bf2-5efb-8f0d-7644ee3f82b2', 'Meadow Grass 5', 4595.2, 480.0),
        ('f1418d09-82b2-510c-93e6-567ff0191d1e', 'Meadow Grass 1', 4601.6, 659.2),
        ('5483f13d-13dc-5160-a238-867f1b2631f5', 'Meadow Grass 4', 4198.4, 713.6);

    SELECT max(snapshot_gen) INTO object_gen FROM village_object;
    SELECT COALESCE(max(snapshot_gen), 0) INTO structure_gen FROM structure;

    CREATE TABLE llm1557_removed (what text NOT NULL, row_data jsonb NOT NULL);
    INSERT INTO llm1557_removed SELECT 'village_object', to_jsonb(o) FROM village_object o
     WHERE o.id IN (church, '019d98bd-98f7-7f16-a38f-e1ac806d18df', '019d98bd-d54e-7cd2-acc3-acd75b1a55da');
    INSERT INTO llm1557_removed SELECT 'structure', to_jsonb(s) FROM structure s WHERE s.id::text = church::text;
    INSERT INTO llm1557_removed SELECT 'asset', to_jsonb(a) FROM asset a WHERE a.id = church_art;
    INSERT INTO llm1557_removed SELECT 'asset_state', to_jsonb(s) FROM asset_state s WHERE s.asset_id = church_art;
    DELETE FROM structure WHERE id::text = church::text;
    DELETE FROM village_object WHERE id IN (church, '019d98bd-98f7-7f16-a38f-e1ac806d18df', '019d98bd-d54e-7cd2-acc3-acd75b1a55da');
    DELETE FROM asset_state WHERE asset_id = church_art;
    DELETE FROM asset WHERE id = church_art;

    -- The site must be clear now: a tent or a thing put there since would end up
    -- inside a wall.
    SELECT count(*) INTO bad FROM village_object
     WHERE attached_to IS NULL AND floor(x / 32) BETWEEN 127 AND 142 AND floor(y / 32) BETWEEN 11 AND 21;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1557: % other thing(s) stand on the site', bad;
    END IF;

    -- An unnamed thing has an empty name, never NULL: the engine will not start on
    -- one. snapshot_gen rides the newest, so the first checkpoint keeps the rows.
    INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, loiter_offset_x, loiter_offset_y, entry_policy, snapshot_gen)
    SELECT p.id, p.x, p.y, 'home', 'default', CASE WHEN p.id = gate THEN 'Burying Ground' ELSE '' END, a.id,
           CASE WHEN p.id = gate THEN 2 END, CASE WHEN p.id = gate THEN -2 END, 'closed', object_gen
      FROM llm1557_place p JOIN llm1557_asset a ON a.name = p.name;
    GET DIAGNOSTICS bad = ROW_COUNT;
    IF bad <> 49 THEN
        RAISE EXCEPTION 'LLM-1557: placed % things, want 49', bad;
    END IF;
    INSERT INTO structure (id, display_name, tags, leads_to_realm, snapshot_gen)
    VALUES (gate, 'Burying Ground', '{}', '', structure_gen);

    -- The ground.
    SELECT width, height, data INTO wide, high, land FROM village_terrain WHERE id = 1;
    IF NOT FOUND OR (wide, high) NOT IN ((220, 180), (260, 204)) OR length(land) <> wide * high THEN
        RAISE EXCEPTION 'LLM-1557: the land is % by %, not one this knows', wide, high;
    END IF;
    CREATE TABLE llm1557_ground (x integer NOT NULL, y integer NOT NULL, was integer NOT NULL, now integer NOT NULL, PRIMARY KEY (x, y));
    FOR tile IN
        SELECT x, y, 7 AS column3 FROM generate_series(127, 141) x, generate_series(11, 20) y
         WHERE (x, y) NOT IN ((134, 20), (133, 20), (134, 19), (134, 18))
        UNION ALL SELECT * FROM (VALUES (134, 20, 1), (133, 20, 1), (134, 19, 1), (134, 18, 1), (134, 21, 1), (133, 21, 1), (132, 21, 3), (137, 22, 3)) v
    LOOP
        spot := (tile.y + high - 68) * wide + tile.x + wide - 160;
        IF get_byte(land, spot) NOT IN (1, 2, 3, 4) THEN
            RAISE EXCEPTION 'LLM-1557: tile (%, %) is %, not dry land', tile.x, tile.y, get_byte(land, spot);
        END IF;
        INSERT INTO llm1557_ground VALUES (tile.x, tile.y, get_byte(land, spot), tile.column3);
        land := set_byte(land, spot, tile.column3);
    END LOOP;
    IF (SELECT count(*) FROM llm1557_ground) <> 154 THEN
        RAISE EXCEPTION 'LLM-1557: not 154 tiles of ground';
    END IF;
    UPDATE village_terrain SET data = land, updated_by = 'LLM-1557', updated_at = now() WHERE id = 1;
END $$;

COMMIT;
