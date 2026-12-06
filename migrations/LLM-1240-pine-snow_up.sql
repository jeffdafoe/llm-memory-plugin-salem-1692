-- LLM-1240: the Tiny Swords pines, Tree 1 and Tree 2, get snowy art.
--
-- Until now the pines had only their summer `default` state. LLM-834 left them
-- out of the season sheets because they are evergreen, and expected the snow on
-- top edges (client/scripts/snow_cover.gdshader) to cover them. It does not: on
-- a pine every tier of branches sits under the one above, so the shader finds
-- almost no open top edge, and in a snowstorm the pines stood green while every
-- other tree turned white.
--
-- The tiles repo's tools/build_tree_seasons.py now builds tree-1-winter-snowy.png
-- and tree-2-winter-snowy.png: the source sheet with the two lit needle colours
-- turned to snow and a drift at the trunk's foot, same 1536x256 layout of 8 sway
-- frames. So the new state is the default state with only the sheet changed, as
-- for Tree 3 / Tree 4 (LLM-849).
--
-- With a season state the pines take part in the season pick
-- (engine/sim/season_art.go): at any snow they show winter-snowy, and with no
-- snow every chain falls through to summer, which is `default`. The client stops
-- putting the top-edge shader on them, since the asset now has season art.
--
-- WHAT this does, when the pines exist (a fresh database has no catalog; then
-- this does nothing, and one pine without the other fails): Tree 1 and Tree 2
-- each get a `winter-snowy` state copied from their `default` state with the
-- sheet `tree-N-winter-snowy.png`, tagged exactly `season-winter-snowy`, with no
-- light. Then both must hold exactly, or the migration fails.
--
-- ENGINE-OWNED data (catalog), read at boot; deploy.sh runs stop -> migrate ->
-- start. Convergent: rerunning ends in the same place, and a rerun repairs a
-- hand edit of these rows.

BEGIN;

DO $$
DECLARE
    tree1 CONSTANT uuid := 'd910f138-8137-4be4-a765-c7ca3c541c99';
    tree2 CONSTANT uuid := '947edda8-5601-4b7d-b81c-be28234a48e6';
    bad integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id IN (tree1, tree2)) THEN
        RETURN;
    END IF;

    -- Each pine's summer sheet and the snowy sheet built from it, by name, so a
    -- default state on some other sheet fails here instead of pointing the
    -- snowy state at a file that was never built.
    CREATE TEMP TABLE llm1240_sheet (asset_id uuid PRIMARY KEY, summer text NOT NULL, snowy text NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1240_sheet VALUES
        (tree1, '/tilesets/tiny-swords/resources/trees/tree-1.png', '/tilesets/tiny-swords/resources/trees/tree-1-winter-snowy.png'),
        (tree2, '/tilesets/tiny-swords/resources/trees/tree-2.png', '/tilesets/tiny-swords/resources/trees/tree-2-winter-snowy.png');

    IF (SELECT count(*) FROM asset_state s
          JOIN llm1240_sheet p ON p.asset_id = s.asset_id
          JOIN asset a ON a.id = s.asset_id
         WHERE s.state = 'default' AND s.sheet = p.summer) <> 2 THEN
        RAISE EXCEPTION 'LLM-1240: Tree 1 and Tree 2 must both exist with a default state on their summer sheet';
    END IF;

    -- The exact rows the two snowy states must end with.
    CREATE TEMP TABLE llm1240_expect ON COMMIT DROP AS
    SELECT s.asset_id, 'winter-snowy'::varchar(30) AS state, p.snowy::varchar(200) AS sheet,
           s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
      FROM asset_state s
      JOIN llm1240_sheet p ON p.asset_id = s.asset_id
     WHERE s.state = 'default';

    INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
    SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate
      FROM llm1240_expect
    ON CONFLICT (asset_id, state) DO UPDATE
       SET sheet = EXCLUDED.sheet, src_x = EXCLUDED.src_x, src_y = EXCLUDED.src_y, src_w = EXCLUDED.src_w,
           src_h = EXCLUDED.src_h, frame_count = EXCLUDED.frame_count, frame_rate = EXCLUDED.frame_rate;

    -- Tags and lights, exactly: the season look, and no light (the default
    -- states have none).
    DELETE FROM asset_state_tag
     WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy');
    DELETE FROM asset_state_light
     WHERE state_id IN (SELECT id FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy');
    INSERT INTO asset_state_tag (state_id, tag)
    SELECT id, 'season-winter-snowy'
      FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy';

    -- Both states are as authored.
    SELECT count(*) INTO bad FROM (
        (SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate FROM llm1240_expect
         EXCEPT
         SELECT asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate
           FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy')
    ) diff;
    IF bad > 0 OR (SELECT count(*) FROM asset_state WHERE asset_id IN (tree1, tree2) AND state = 'winter-snowy') <> 2 THEN
        RAISE EXCEPTION 'LLM-1240: % pine snowy states differ from the authored values', bad;
    END IF;

    -- And each is tagged exactly season-winter-snowy.
    SELECT count(*) INTO bad FROM (
        SELECT s.id
          FROM asset_state s
          LEFT JOIN asset_state_tag t ON t.state_id = s.id
         WHERE s.asset_id IN (tree1, tree2) AND s.state = 'winter-snowy'
         GROUP BY s.id
        HAVING count(t.tag) <> 1 OR count(*) FILTER (WHERE t.tag = 'season-winter-snowy') <> 1
    ) wrong;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1240: % pine snowy states are not tagged exactly season-winter-snowy', bad;
    END IF;
END $$;

COMMIT;
