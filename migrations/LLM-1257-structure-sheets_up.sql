-- LLM-1257: our own buildings' sheets move to client/assets/structures/.
--
-- The painters of the Tavern, the market stalls, the outhouse and the bridge
-- moved from tools/tree-art (now tools/landscape-art) to tools/structure-art,
-- beside the Inn and the Workshop, and their sheets moved with them from
-- client/assets/trees/ to client/assets/structures/, where the Inn's and the
-- Workshop's already are. The art is unchanged; only the path changes.
--
-- This repoints every catalog state on those six sheets (live: the Tavern's
-- two, each Market Stall's four, the Outhouse's and the Bridge's one). The
-- stalls' trade, door and fire sheets and the stall glow are not catalog
-- sheets: the client names them itself, beside these.
--
-- The client that ships with this has the sheets only at the new paths, so
-- the two go out together. A database without these assets (a fresh one
-- before their migrations) changes nothing. The check after the update fails
-- the migration if any state names one of the 21 moved files at its old
-- path (the six above, or a trade, door, fire or glow sheet, which no
-- state should name).
--
-- ENGINE-OWNED data (the catalog), read at boot; deploy.sh runs stop ->
-- migrate -> start. Convergent: a rerun finds nothing on the old paths.

BEGIN;

LOCK TABLE asset_state IN SHARE ROW EXCLUSIVE MODE;

UPDATE asset_state
   SET sheet = replace(sheet, 'res://assets/trees/', 'res://assets/structures/')
 WHERE sheet IN ('res://assets/trees/tavern.png',
                 'res://assets/trees/stall-wood.png',
                 'res://assets/trees/stall-tiled.png',
                 'res://assets/trees/stall-fancy.png',
                 'res://assets/trees/outhouse.png',
                 'res://assets/trees/bridge.png');

DO $$
DECLARE
    bad integer;
BEGIN
    SELECT count(*) INTO bad
      FROM asset_state
     WHERE sheet IN (SELECT moved.sheet FROM (VALUES
                    ('res://assets/trees/tavern.png'),
                    ('res://assets/trees/tavern-door.png'),
                    ('res://assets/trees/outhouse.png'),
                    ('res://assets/trees/outhouse-door.png'),
                    ('res://assets/trees/bridge.png'),
                    ('res://assets/trees/stall-glow.png'),
                    ('res://assets/trees/stall-wood.png'),
                    ('res://assets/trees/stall-wood-smithy.png'),
                    ('res://assets/trees/stall-door-wood.png'),
                    ('res://assets/trees/stall-door-wood-smithy.png'),
                    ('res://assets/trees/stall-fire-wood-smithy.png'),
                    ('res://assets/trees/stall-tiled.png'),
                    ('res://assets/trees/stall-tiled-smithy.png'),
                    ('res://assets/trees/stall-door-tiled.png'),
                    ('res://assets/trees/stall-door-tiled-smithy.png'),
                    ('res://assets/trees/stall-fire-tiled-smithy.png'),
                    ('res://assets/trees/stall-fancy.png'),
                    ('res://assets/trees/stall-fancy-smithy.png'),
                    ('res://assets/trees/stall-door-fancy.png'),
                    ('res://assets/trees/stall-door-fancy-smithy.png'),
                    ('res://assets/trees/stall-fire-fancy-smithy.png')
            ) AS moved (sheet));
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1257: % catalog state(s) still on a building sheet under assets/trees/', bad;
    END IF;
END $$;

COMMIT;
