-- LLM-1561: people can go into the cider mill. Its door, the open bay, is one tile before
-- the middle of its ground, and its ground ended one tile short of that. Somebody is inside
-- a building while they stand on its ground, so whoever came to the bay never got in: the
-- walk did not end. Every other building with such a door has that row, this one now too.
-- asset is engine-owned data: stop, migrate, start. It can be rerun.

UPDATE asset SET footprint_bottom = 1
 WHERE id = '2e739404-6b32-573a-b431-b9bc4314ca06' AND door_offset_y = 1 AND footprint_bottom = 0;
