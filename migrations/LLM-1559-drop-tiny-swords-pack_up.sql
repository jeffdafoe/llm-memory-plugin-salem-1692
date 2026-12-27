-- LLM-1559: drop the Tiny Swords row from the list of tileset packs.
--
-- The village draws nothing from that pack any more (its last buildings went with
-- LLM-1528, LLM-1556, LLM-1557 and LLM-1561), and its pictures leave the server:
-- the licence forbids giving them away, and /tilesets/ is open to everybody.
--
-- The row stays if something still points at it. asset.pack_id has no foreign key,
-- so a delete would leave such an asset with a pack that does not exist. On a
-- database where LLM-1561 is still to run, the row stays for good: it is a name in
-- a list and nothing more.
--
-- A new install never has the row. Rerun-safe.

DELETE FROM tileset_pack p
 WHERE p.id = 'tiny-swords'
   AND NOT EXISTS (SELECT 1 FROM asset a WHERE a.pack_id = p.id)
   AND NOT EXISTS (SELECT 1 FROM npc_sprite s WHERE s.pack_id = p.id);
