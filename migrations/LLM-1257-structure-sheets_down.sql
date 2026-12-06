-- LLM-1257 down: the buildings' catalog states point at client/assets/trees/
-- again. Pair it with a client that still has the sheets there.

BEGIN;

LOCK TABLE asset_state IN SHARE ROW EXCLUSIVE MODE;

UPDATE asset_state
   SET sheet = replace(sheet, 'res://assets/structures/', 'res://assets/trees/')
 WHERE sheet IN ('res://assets/structures/tavern.png',
                 'res://assets/structures/stall-wood.png',
                 'res://assets/structures/stall-tiled.png',
                 'res://assets/structures/stall-fancy.png',
                 'res://assets/structures/outhouse.png',
                 'res://assets/structures/bridge.png');

COMMIT;
