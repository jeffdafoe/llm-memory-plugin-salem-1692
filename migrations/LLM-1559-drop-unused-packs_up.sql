-- LLM-1559: drop the last three rows from the list of tileset packs.
--
-- The village draws nothing from them any more (the last Tiny Swords buildings went
-- with LLM-1528, LLM-1556, LLM-1557 and LLM-1561), and their pictures leave the
-- server: /tilesets/ is open to everybody, and the licences of Tiny Swords and Mystic
-- Woods forbid giving the pictures away. rgs-cc0 may be given away, but is not used.
--
-- A row stays if something still points at it. asset.pack_id has no foreign key,
-- so a delete would leave such an asset with a pack that does not exist. On a
-- database where LLM-1561 is still to run, the Tiny Swords row stays for good: it is
-- a name in a list and nothing more.
--
-- A new install never has the rows. Rerun-safe.

DELETE FROM tileset_pack p
 WHERE p.id IN ('tiny-swords', 'mystic-woods', 'rgs-cc0')
   AND NOT EXISTS (SELECT 1 FROM asset a WHERE a.pack_id = p.id)
   AND NOT EXISTS (SELECT 1 FROM npc_sprite s WHERE s.pack_id = p.id);
