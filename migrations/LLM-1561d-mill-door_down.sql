-- LLM-1561, down: the cider mill's ground ends before its door again.

UPDATE asset SET footprint_bottom = 0
 WHERE id = '2e739404-6b32-573a-b431-b9bc4314ca06' AND door_offset_y = 1 AND footprint_bottom = 1;
